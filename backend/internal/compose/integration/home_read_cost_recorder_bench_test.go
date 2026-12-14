// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration && bench

package integration

import (
	"context"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// sqlRecorder is a pgx tracer that notes each statement's text and start while
// on. It passes every call to the tracer the pool had, so the statement
// counter keeps counting.
type sqlRecorder struct {
	inner any
	mu    sync.Mutex
	on    bool
	sqls  []string
	at    []time.Time
	end   map[int]time.Time
}

type recorderIndex struct{}

// note records a statement's text and start, and answers its place in the
// recording, or -1 when the recording is off.
func (r *sqlRecorder) note(sql string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.on {
		return -1
	}
	r.sqls = append(r.sqls, sql)
	r.at = append(r.at, time.Now())
	return len(r.sqls) - 1
}

func (r *sqlRecorder) start() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.on, r.sqls, r.at, r.end = true, nil, nil, map[int]time.Time{}
}

// recorded stops the recording. It answers the statements and the time of each
// from its start to the close of its rows (zero for a batched statement). It
// also answers the time from each start to the start of the next one. The last
// one runs to now.
func (r *sqlRecorder) recorded() ([]string, []time.Duration, []time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.on = false
	own := make([]time.Duration, len(r.at))
	gaps := make([]time.Duration, len(r.at))
	for i := range r.at {
		next := time.Now()
		if i+1 < len(r.at) {
			next = r.at[i+1]
		}
		gaps[i] = next.Sub(r.at[i])
		if end, ok := r.end[i]; ok {
			own[i] = end.Sub(r.at[i])
		}
	}
	return r.sqls, own, gaps
}

func (r *sqlRecorder) noted(ctx context.Context) {
	i, ok := ctx.Value(recorderIndex{}).(int)
	if !ok {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.on && r.end != nil {
		r.end[i] = time.Now()
	}
}

func (r *sqlRecorder) TraceQueryStart(ctx context.Context, c *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	if i := r.note(d.SQL); i >= 0 {
		ctx = context.WithValue(ctx, recorderIndex{}, i)
	}
	return r.inner.(pgx.QueryTracer).TraceQueryStart(ctx, c, d)
}

func (r *sqlRecorder) TraceQueryEnd(ctx context.Context, c *pgx.Conn, d pgx.TraceQueryEndData) {
	r.noted(ctx)
	r.inner.(pgx.QueryTracer).TraceQueryEnd(ctx, c, d)
}

func (r *sqlRecorder) TraceBatchStart(ctx context.Context, c *pgx.Conn, d pgx.TraceBatchStartData) context.Context {
	return r.inner.(pgx.BatchTracer).TraceBatchStart(ctx, c, d)
}

func (r *sqlRecorder) TraceBatchQuery(ctx context.Context, c *pgx.Conn, d pgx.TraceBatchQueryData) {
	r.note(d.SQL)
	r.inner.(pgx.BatchTracer).TraceBatchQuery(ctx, c, d)
}

func (r *sqlRecorder) TraceBatchEnd(ctx context.Context, c *pgx.Conn, d pgx.TraceBatchEndData) {
	r.inner.(pgx.BatchTracer).TraceBatchEnd(ctx, c, d)
}

func (r *sqlRecorder) TracePrepareStart(ctx context.Context, c *pgx.Conn, d pgx.TracePrepareStartData) context.Context {
	return r.inner.(pgx.PrepareTracer).TracePrepareStart(ctx, c, d)
}

func (r *sqlRecorder) TracePrepareEnd(ctx context.Context, c *pgx.Conn, d pgx.TracePrepareEndData) {
	r.inner.(pgx.PrepareTracer).TracePrepareEnd(ctx, c, d)
}

func (r *sqlRecorder) TraceCopyFromStart(ctx context.Context, c *pgx.Conn, d pgx.TraceCopyFromStartData) context.Context {
	return r.inner.(pgx.CopyFromTracer).TraceCopyFromStart(ctx, c, d)
}

func (r *sqlRecorder) TraceCopyFromEnd(ctx context.Context, c *pgx.Conn, d pgx.TraceCopyFromEndData) {
	r.inner.(pgx.CopyFromTracer).TraceCopyFromEnd(ctx, c, d)
}

func (r *sqlRecorder) TraceAcquireStart(ctx context.Context, p *pgxpool.Pool, d pgxpool.TraceAcquireStartData) context.Context {
	return r.inner.(pgxpool.AcquireTracer).TraceAcquireStart(ctx, p, d)
}

func (r *sqlRecorder) TraceAcquireEnd(ctx context.Context, p *pgxpool.Pool, d pgxpool.TraceAcquireEndData) {
	r.inner.(pgxpool.AcquireTracer).TraceAcquireEnd(ctx, p, d)
}

var (
	_ pgx.QueryTracer       = (*sqlRecorder)(nil)
	_ pgx.BatchTracer       = (*sqlRecorder)(nil)
	_ pgx.PrepareTracer     = (*sqlRecorder)(nil)
	_ pgx.CopyFromTracer    = (*sqlRecorder)(nil)
	_ pgxpool.AcquireTracer = (*sqlRecorder)(nil)
)
