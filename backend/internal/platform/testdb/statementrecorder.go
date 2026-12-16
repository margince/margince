// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package testdb

import (
	"context"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RecordStatements puts a recorder in front of the tracer cfg has.
func RecordStatements(cfg *pgxpool.Config) *StatementRecorder {
	rec := &StatementRecorder{inner: cfg.ConnConfig.Tracer}
	cfg.ConnConfig.Tracer = rec
	return rec
}

// StatementRecorder is a pgx tracer that notes each statement's text and start
// while on. It passes every call to the tracer the pool had, so the statement
// counter keeps counting.
type StatementRecorder struct {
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
func (r *StatementRecorder) note(sql string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.on {
		return -1
	}
	r.sqls = append(r.sqls, sql)
	r.at = append(r.at, time.Now())
	return len(r.sqls) - 1
}

// Start begins a new recording.
func (r *StatementRecorder) Start() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.on, r.sqls, r.at, r.end = true, nil, nil, map[int]time.Time{}
}

// Recorded stops the recording. It answers the statements and the time of each
// from its start to the close of its rows (zero for a batched statement). It
// also answers the time from each start to the start of the next one. The last
// one runs to now.
func (r *StatementRecorder) Recorded() ([]string, []time.Duration, []time.Duration) {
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

func (r *StatementRecorder) noted(ctx context.Context) {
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

func (r *StatementRecorder) TraceQueryStart(ctx context.Context, c *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	if i := r.note(d.SQL); i >= 0 {
		ctx = context.WithValue(ctx, recorderIndex{}, i)
	}
	return r.inner.(pgx.QueryTracer).TraceQueryStart(ctx, c, d)
}

func (r *StatementRecorder) TraceQueryEnd(ctx context.Context, c *pgx.Conn, d pgx.TraceQueryEndData) {
	r.noted(ctx)
	r.inner.(pgx.QueryTracer).TraceQueryEnd(ctx, c, d)
}

func (r *StatementRecorder) TraceBatchStart(ctx context.Context, c *pgx.Conn, d pgx.TraceBatchStartData) context.Context {
	return r.inner.(pgx.BatchTracer).TraceBatchStart(ctx, c, d)
}

func (r *StatementRecorder) TraceBatchQuery(ctx context.Context, c *pgx.Conn, d pgx.TraceBatchQueryData) {
	r.note(d.SQL)
	r.inner.(pgx.BatchTracer).TraceBatchQuery(ctx, c, d)
}

func (r *StatementRecorder) TraceBatchEnd(ctx context.Context, c *pgx.Conn, d pgx.TraceBatchEndData) {
	r.inner.(pgx.BatchTracer).TraceBatchEnd(ctx, c, d)
}

func (r *StatementRecorder) TracePrepareStart(ctx context.Context, c *pgx.Conn, d pgx.TracePrepareStartData) context.Context {
	return r.inner.(pgx.PrepareTracer).TracePrepareStart(ctx, c, d)
}

func (r *StatementRecorder) TracePrepareEnd(ctx context.Context, c *pgx.Conn, d pgx.TracePrepareEndData) {
	r.inner.(pgx.PrepareTracer).TracePrepareEnd(ctx, c, d)
}

func (r *StatementRecorder) TraceCopyFromStart(ctx context.Context, c *pgx.Conn, d pgx.TraceCopyFromStartData) context.Context {
	return r.inner.(pgx.CopyFromTracer).TraceCopyFromStart(ctx, c, d)
}

func (r *StatementRecorder) TraceCopyFromEnd(ctx context.Context, c *pgx.Conn, d pgx.TraceCopyFromEndData) {
	r.inner.(pgx.CopyFromTracer).TraceCopyFromEnd(ctx, c, d)
}

func (r *StatementRecorder) TraceAcquireStart(ctx context.Context, p *pgxpool.Pool, d pgxpool.TraceAcquireStartData) context.Context {
	return r.inner.(pgxpool.AcquireTracer).TraceAcquireStart(ctx, p, d)
}

func (r *StatementRecorder) TraceAcquireEnd(ctx context.Context, p *pgxpool.Pool, d pgxpool.TraceAcquireEndData) {
	r.inner.(pgxpool.AcquireTracer).TraceAcquireEnd(ctx, p, d)
}

var (
	_ pgx.QueryTracer       = (*StatementRecorder)(nil)
	_ pgx.BatchTracer       = (*StatementRecorder)(nil)
	_ pgx.PrepareTracer     = (*StatementRecorder)(nil)
	_ pgx.CopyFromTracer    = (*StatementRecorder)(nil)
	_ pgxpool.AcquireTracer = (*StatementRecorder)(nil)
)

// largeStatement is the size in bytes above which a statement counts as large.
const largeStatement = 8 << 10

// DistinctSQL is the bytes of the distinct texts in sent, which a new
// connection parses and plans, and how many of them are over 8 KB.
func DistinctSQL(sent []string) (size, large int) {
	seen := map[string]bool{}
	for _, text := range sent {
		if seen[text] {
			continue
		}
		seen[text] = true
		size += len(text)
		if len(text) > largeStatement {
			large++
		}
	}
	return size, large
}
