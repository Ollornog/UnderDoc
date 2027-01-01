// SPDX-License-Identifier: MIT

package db

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// A query hook sees every statement a request sends to the database, for the tests that bound how many a view costs
// (B-44) and that stop a request in the middle (B-45). Without a hook in the context the tracer does nothing.

type hookKey struct{}

type quietKey struct{}

// QueryHook is called with the context and the text of a statement, before it is sent.
type QueryHook func(ctx context.Context, sql string)

// WithQueryHook returns ctx with a hook that sees every statement sent under it. Setting the tenant on a connection
// taken from the pool and the ping of an idle one are not statements of the caller and are not shown.
func WithQueryHook(ctx context.Context, hook QueryHook) context.Context {
	return context.WithValue(ctx, hookKey{}, hook)
}

// quiet marks a statement of the pool's own, which no hook sees.
func quiet(ctx context.Context) context.Context { return context.WithValue(ctx, quietKey{}, true) }

// hookTracer calls the hook of the context of a statement (pgx.QueryTracer).
type hookTracer struct{}

func (hookTracer) TraceQueryStart(ctx context.Context, _ *pgx.Conn, data pgx.TraceQueryStartData) context.Context {
	if hook, ok := ctx.Value(hookKey{}).(QueryHook); ok && hook != nil && ctx.Value(quietKey{}) == nil && data.SQL != "-- ping" {
		hook(ctx, data.SQL)
	}
	return ctx
}

func (hookTracer) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}
