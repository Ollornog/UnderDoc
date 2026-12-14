// SPDX-License-Identifier: MIT

package db

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrBusy is a change of rights that waited too long for another one to finish (B-10). Nothing of it was made.
var ErrBusy = errors.New("another change of rights is under way; try again in a moment")

// rightsWait is how long a change of rights waits for the one before it, in this process and in the database together
// (B-10). Changes of rights are few and quick; one that waits this long waits for something that hangs, and is told so
// instead of holding its request, and a connection of the pool, without end.
var rightsWait = 30 * time.Second

// rightsMutex lets one change of rights of this process at a time take connections (T-15), and gives up when the
// context of the change ends or after rightsWait (B-10). Its zero value is ready.
type rightsMutex struct {
	once sync.Once
	ch   chan struct{}
}

// lock waits for the mutex. It fails with the error of the context when that ended, or with ErrBusy after rightsWait.
func (m *rightsMutex) lock(ctx context.Context) error {
	m.once.Do(func() { m.ch = make(chan struct{}, 1) })
	if err := ctx.Err(); err != nil {
		return err
	}
	wait := time.NewTimer(rightsWait)
	defer wait.Stop()
	select {
	case m.ch <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-wait.C:
		return ErrBusy
	}
}

// unlock lets the next change go.
func (m *rightsMutex) unlock() { <-m.ch }

// lockRights makes the changes of rights of a tenant (entries, inheritance, ownership) go one after the other (T-15). A
// change decides on what holds above the object and below it: what the actor holds there, what breaking the inheritance
// copies. Read while another change of an object above or below is under way, it would decide on what is about to be
// gone, and a deny given above at that moment would be lost to a copy made from before it. Changes of rights are few and
// made by hand, so one at a time costs nothing. The lock is taken first, before any lock of a row, and held to the end
// of the transaction. Within one process, the mutex rights of the DB lets only one change take connections at a time, so
// changes waiting for the lock never use up the pool that the one holding it needs for its reads. It waits rightsWait at
// most, then fails with ErrBusy (B-10); the rest of the transaction waits for its locks as before.
func lockRights(ctx context.Context, tx pgx.Tx) error {
	if _, err := tx.Exec(ctx, "SELECT set_config('lock_timeout', $1, true)", strconv.FormatInt(rightsWait.Milliseconds(), 10)); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtext('underdoc rights ' || coalesce(current_setting('underdoc.tenant', true), '')))")
	if pg := (*pgconn.PgError)(nil); errors.As(err, &pg) && pg.Code == "55P03" { // lock_not_available
		return fmt.Errorf("%w (%s)", ErrBusy, pg.Message)
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "SET LOCAL lock_timeout TO DEFAULT")
	return err
}
