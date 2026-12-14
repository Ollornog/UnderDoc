// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Ollornog/UnderDoc/internal/connector"
)

// Sources of outside systems (T-31, docs/connectors.md): set up by administrators, used through connector.Service.

// LogSource is the action of the log for a call to a source and for a change of a source (ADR-34: every read of an
// outside source is logged).
const LogSource = "source"

const connectorColumns = `name, kind, title, settings, timeout_ms, credential, everyone, persons, groups, no_agents`

func scanConnector(row pgx.Row) (connector.Source, error) {
	var s connector.Source
	var settings []byte
	var ms int
	if err := row.Scan(&s.Name, &s.Kind, &s.Title, &settings, &ms, &s.Credential, &s.Everyone, &s.Persons, &s.Groups, &s.NoAgents); err != nil {
		return connector.Source{}, err
	}
	if err := json.Unmarshal(settings, &s.Settings); err != nil {
		return connector.Source{}, err
	}
	s.Timeout = time.Duration(ms) * time.Millisecond
	return s, nil
}

// Sources returns the sources of the tenant, by name.
func (db *DB) Sources(ctx context.Context) ([]connector.Source, error) {
	rows, err := db.pool.Query(ctx, "SELECT "+connectorColumns+" FROM connectors ORDER BY name")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (connector.Source, error) { return scanConnector(row) })
}

// PutSource sets up a source or changes it: administrators only (ADR-34). It is checked against its kind first.
func (db *DB) PutSource(ctx context.Context, actor Actor, s connector.Source) error {
	if !actor.Admin {
		return ErrNotAllowed
	}
	if err := s.Validate(); err != nil {
		return err
	}
	settings, err := json.Marshal(nonNilMap(s.Settings))
	if err != nil {
		return err
	}
	_, err = db.pool.Exec(ctx, `INSERT INTO connectors (`+connectorColumns+`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
		ON CONFLICT (tenant, name) DO UPDATE SET kind = EXCLUDED.kind, title = EXCLUDED.title, settings = EXCLUDED.settings,
			timeout_ms = EXCLUDED.timeout_ms, credential = EXCLUDED.credential, everyone = EXCLUDED.everyone,
			persons = EXCLUDED.persons, groups = EXCLUDED.groups, no_agents = EXCLUDED.no_agents, changed = now()`,
		s.Name, s.Kind, s.Title, settings, int(s.Timeout/time.Millisecond), s.Credential, s.Everyone, nonNil(s.Persons), nonNil(s.Groups), s.NoAgents)
	return err
}

// DeleteSource removes a source with every credential of it, shared and per person: administrators only.
func (db *DB) DeleteSource(ctx context.Context, actor Actor, name string) error {
	if !actor.Admin {
		return ErrNotAllowed
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, "DELETE FROM connectors WHERE name = $1", name)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		_, err = tx.Exec(ctx, "DELETE FROM secrets WHERE name = $1 OR starts_with(name, $1 || ':')", connector.SharedSecret(name))
		return err
	})
}

// IsSourceError tells an error of the setup of a source, which its administrator can act on.
func IsSourceError(err error) bool { return errors.Is(err, connector.ErrSource) }

func nonNilMap(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}
