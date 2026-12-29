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

	"github.com/Ollornog/UnderDoc/internal/tenant"
)

// ErrBusy is a change of rights that waited too long for another one to finish (B-10). Nothing of it was made.
var ErrBusy = errors.New("another change of rights is under way; try again in a moment")

// rightsWait is how long a change of rights waits for the one before it, in this process and in the database together
// (B-10). Changes of rights are few and quick; one that waits this long waits for something that hangs, and is told so
// instead of holding its request, and a connection of the pool, without end.
var rightsWait = 30 * time.Second

// rightsMutex lets one change of rights of each tenant of this process at a time take connections (T-15, T-126), and
// gives up when the context of the change ends or after rightsWait (B-10). Tenants do not wait for each other: a long
// change of rights in one does not hold back taking a link in another. Since a change that holds the lock reads through
// the pool as well, at most room changes of all tenants hold connections at once, so changes of many tenants never use
// up the pool that each of them needs for its reads. Its zero value is ready, with a room of one.
type rightsMutex struct {
	mu      sync.Mutex
	tenants map[string]chan struct{}
	holders chan struct{}
	// room is how many changes of rights of all tenants hold connections at once; set once in Open.
	room int
}

// lock waits for the turn of the tenant of the context, then for a place among the holders, both within one rightsWait.
// It fails with the error of the context when that ended, or with ErrBusy after rightsWait; else it returns the unlock.
func (m *rightsMutex) lock(ctx context.Context) (func(), error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	key, _ := tenant.From(ctx)
	m.mu.Lock()
	if m.tenants == nil {
		m.tenants = map[string]chan struct{}{}
		m.holders = make(chan struct{}, max(1, m.room))
	}
	turn := m.tenants[key]
	if turn == nil {
		turn = make(chan struct{}, 1)
		m.tenants[key] = turn
	}
	holders := m.holders
	m.mu.Unlock()
	wait := time.NewTimer(rightsWait)
	defer wait.Stop()
	take := func(c chan struct{}) error {
		select {
		case c <- struct{}{}:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		case <-wait.C:
			return ErrBusy
		}
	}
	if err := take(turn); err != nil {
		return nil, err
	}
	if err := take(holders); err != nil {
		<-turn
		return nil, err
	}
	return func() { <-holders; <-turn }, nil
}

// lockRights makes the changes of rights of a tenant (entries, inheritance, ownership) go one after the other (T-15). A
// change decides on what holds above the object and below it: what the actor holds there, what breaking the inheritance
// copies. Read while another change of an object above or below is under way, it would decide on what is about to be
// gone, and a deny given above at that moment would be lost to a copy made from before it. Changes of rights are few and
// made by hand, so one at a time costs nothing. The lock is taken first, before any lock of a row, and held to the end
// of the transaction; its key names the tenant, so tenants do not wait for each other (T-126). Within one process, the
// mutex rights of the DB lets only one change of a tenant take connections at a time, so changes waiting for the lock
// never use up the pool that the one holding it needs for its reads. It waits rightsWait at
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
