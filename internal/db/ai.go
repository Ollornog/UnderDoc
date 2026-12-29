// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/ai"
)

// The model of a tenant and its uses (T-112, ADR-39, docs/ai.md). The gateway of package ai reads the model through
// AIModel and writes every use through ReserveAI and FinishAI; the key of the model is sealed in secrets as ai:key.

// Actions of the log for a use of a model, both of the class ai: the use before the call, its outcome after it.
const (
	LogAI       = "ai"
	LogAIResult = "ai result"
)

// AIModel returns the model the tenant of ctx set up, ai.ErrNotSetUp where it set none.
func (db *DB) AIModel(ctx context.Context) (ai.Model, error) {
	var m ai.Model
	var timeout int
	err := db.pool.QueryRow(ctx, "SELECT url, model, timeout_s, max_tokens, per_person_hour, per_tenant_day FROM ai_settings").
		Scan(&m.URL, &m.Name, &timeout, &m.MaxTokens, &m.PerPersonHour, &m.PerTenantDay)
	if errors.Is(err, pgx.ErrNoRows) {
		return ai.Model{}, ai.ErrNotSetUp
	}
	m.Timeout = time.Duration(timeout) * time.Second
	return m, err
}

// PutAIModel sets up the model of the tenant or changes it: an administrator, as a person in the browser (never an
// agent, a key or an app password, ADR-39). The model is checked first, its address against the targets of the operator.
func (db *DB) PutAIModel(ctx context.Context, actor Actor, m ai.Model) error {
	if !actor.Admin {
		return ErrNotAllowed
	}
	if err := browserSession(ctx, actor.ID); err != nil {
		return err
	}
	m.Name = strings.TrimSpace(m.Name)
	if err := m.Validate(); err != nil {
		return err
	}
	_, err := db.pool.Exec(ctx, `INSERT INTO ai_settings (url, model, timeout_s, max_tokens, per_person_hour, per_tenant_day)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (tenant) DO UPDATE SET url = EXCLUDED.url, model = EXCLUDED.model, timeout_s = EXCLUDED.timeout_s,
			max_tokens = EXCLUDED.max_tokens, per_person_hour = EXCLUDED.per_person_hour, per_tenant_day = EXCLUDED.per_tenant_day,
			changed = now()`,
		m.URL, m.Name, int(m.Timeout/time.Second), m.MaxTokens, m.PerPersonHour, m.PerTenantDay)
	return err
}

// DeleteAIModel removes the model of the tenant with its key: nothing is sent anywhere after it. An administrator in
// the browser only.
func (db *DB) DeleteAIModel(ctx context.Context, actor Actor) error {
	if !actor.Admin {
		return ErrNotAllowed
	}
	if err := browserSession(ctx, actor.ID); err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "DELETE FROM ai_settings"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DELETE FROM secrets WHERE name = $1", ai.KeyName)
		return err
	})
}

// MaySetAIKey refuses anyone but an administrator, as a person in the browser, who sets or removes the key of the model.
func (db *DB) MaySetAIKey(ctx context.Context, actor Actor) error {
	if !actor.Admin {
		return ErrNotAllowed
	}
	return browserSession(ctx, actor.ID)
}

// ReserveAI writes the entry of a use of the model by the account of ctx before the call, if the limits of the model
// still allow it: uses of the account in the last hour and of the tenant in the last day, counted from the log, in the
// transaction that writes the entry, under a lock of the tenant, so instances behind one address share the count and a
// start does not reset it (ADR-39). Over a limit it is ai.ErrQuota, and no entry is written. An agent's use is marked
// as an agent's. The detail names no word of what is sent.
func (db *DB) ReserveAI(ctx context.Context, actorID string, m ai.Model, detail string) error {
	via := ""
	if requestAgent(ctx) {
		via = "agent"
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('underdoc ai ' || current_setting('underdoc.tenant', true), 0))"); err != nil {
			return err
		}
		var person, tenant int
		if err := tx.QueryRow(ctx, `SELECT count(*) FILTER (WHERE actor = $1 AND at > now() - interval '1 hour'), count(*)
			FROM audit_log WHERE action = $2 AND at > now() - interval '1 day'`, actorID, LogAI).Scan(&person, &tenant); err != nil {
			return err
		}
		if person >= m.PerPersonHour || tenant >= m.PerTenantDay {
			return ai.ErrQuota
		}
		_, err := tx.Exec(ctx, `INSERT INTO audit_log (actor, action, object, detail, via) VALUES ($1, $2, '', $3, $4)`,
			actorID, LogAI, aiDetail(detail), via)
		return err
	})
}

// FinishAI writes how a use of the model by the account of ctx ended.
func (db *DB) FinishAI(ctx context.Context, actorID, detail string) error {
	via := ""
	if requestAgent(ctx) {
		via = "agent"
	}
	_, err := db.pool.Exec(ctx, `INSERT INTO audit_log (actor, action, object, detail, via) VALUES ($1, $2, '', $3, $4)`,
		actorID, LogAIResult, aiDetail(detail), via)
	return err
}

func aiDetail(detail string) string {
	if r := []rune(detail); len(r) > 1000 {
		return string(r[:1000])
	}
	return detail
}

// AIBlock is a block of a page as the model may read it.
type AIBlock struct {
	ID, Body string
}

// AIPage is a page as the model may read it: its title and its blocks in their order.
type AIPage struct {
	ID, Title string
	Blocks    []AIBlock
}

// AIPages returns of the pages and boards of notes named those that the model may read for the viewer, in the order
// named, with their stored blocks (ADR-39): the viewer reads them, and so would their agent, so the ceiling of Agents,
// a space with no agents and the limits the person set for their agents keep text from the model too. One query for the
// whole set (B-14); nothing of the trash; an object of another tenant is not there.
func (db *DB) AIPages(ctx context.Context, objectIDs []string, viewer string) ([]AIPage, error) {
	objectIDs = slices.Compact(slices.Clone(objectIDs))
	if len(objectIDs) == 0 {
		return nil, nil
	}
	rows, err := db.pool.Query(ctx, `SELECT o.id, o.title, coalesce(array_agg(b.id ORDER BY b.position) FILTER (WHERE b.id IS NOT NULL), '{}'),
			coalesce(array_agg(b.body ORDER BY b.position) FILTER (WHERE b.id IS NOT NULL), '{}')
		FROM unnest($1::text[]) WITH ORDINALITY AS x(id, n)
		JOIN objects o ON o.id = x.id
		LEFT JOIN blocks b ON b.page = o.id
		WHERE o.kind IN ('page', 'notes') AND `+alive+` AND (object_decide(o.id, $2, 'read', true, true)).allowed
		GROUP BY o.id, o.title, x.n
		ORDER BY x.n`, objectIDs, viewer)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (AIPage, error) {
		var p AIPage
		var ids, bodies []string
		if err := row.Scan(&p.ID, &p.Title, &ids, &bodies); err != nil {
			return AIPage{}, err
		}
		for i := range ids {
			p.Blocks = append(p.Blocks, AIBlock{ID: ids[i], Body: bodies[i]})
		}
		return p, nil
	})
}
