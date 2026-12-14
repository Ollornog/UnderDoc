// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// HistorySetting is the setting of the tenant for later readers (T-67, decided by the maintainer on 2026-12-14):
// whether an account that begins to read through an entry for the whole tenant or through a link, with nobody asked at
// that moment (a new account, an unlock, a service account turned into a person, a link taken), gets the old versions.
// A choice kept on the entry or the link holds instead. It is a deliberate exception: an administrator decides for
// objects they may not manage (docs/rights.md).
type HistorySetting struct {
	LaterReaders bool
	// Changed and By tell when and by whom it was set last; zero and empty for never.
	Changed time.Time
	By      string
}

// HistorySettingOf returns the setting of the tenant; without one, later readers get no history.
func (db *DB) HistorySettingOf(ctx context.Context) (HistorySetting, error) {
	var s HistorySetting
	err := db.pool.QueryRow(ctx, `SELECT s.later_readers, s.changed, coalesce(a.name, s.changed_by)
		FROM history_settings s LEFT JOIN accounts a ON a.id = s.changed_by`).Scan(&s.LaterReaders, &s.Changed, &s.By)
	if errors.Is(err, pgx.ErrNoRows) {
		return HistorySetting{}, nil
	}
	if s.By == "" {
		s.Changed = time.Time{}
	}
	return s, err
}

// SetHistorySetting sets whether later readers get the history (T-67): an administrator, in the browser. A change goes
// into the log in the same transaction, with what it was before; setting what holds already changes nothing. It gives
// nothing back to accounts that began to read before: what they were given is written in read_since.
func (db *DB) SetHistorySetting(ctx context.Context, actor Actor, laterReaders bool) error {
	if err := browserSession(ctx, actor.ID); err != nil {
		return err
	}
	if !actor.Admin {
		return ErrNotAllowed
	}
	return pgx.BeginFunc(ctx, db.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "INSERT INTO history_settings (later_readers) VALUES (false) ON CONFLICT DO NOTHING"); err != nil {
			return err
		}
		var before bool
		if err := tx.QueryRow(ctx, "SELECT later_readers FROM history_settings FOR UPDATE").Scan(&before); err != nil {
			return err
		}
		if before == laterReaders {
			return nil
		}
		if _, err := tx.Exec(ctx, "UPDATE history_settings SET later_readers = $1, changed = now(), changed_by = $2", laterReaders, actor.ID); err != nil {
			return err
		}
		word := map[bool]string{false: "without the history", true: "with the history"}
		_, err := tx.Exec(ctx, "INSERT INTO audit_log (actor, action, detail) VALUES ($1, $2, $3)",
			actor.ID, LogHistorySetting, word[before]+" → "+word[laterReaders])
		return err
	})
}
