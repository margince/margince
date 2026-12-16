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

// poolTracer is every call the tracer of a test pool answers.
type poolTracer interface {
	pgx.QueryTracer
	pgx.BatchTracer
	pgx.PrepareTracer
	pgx.CopyFromTracer
	pgxpool.AcquireTracer
}

// RecordStatements puts a recorder in front of the tracer cfg has.
func RecordStatements(cfg *pgxpool.Config) *StatementRecorder {
	inner, ok := cfg.ConnConfig.Tracer.(poolTracer)
	if !ok {
		panic("testdb: RecordStatements needs the config of a pool this package opened, whose tracer counts statements")
	}
	rec := &StatementRecorder{poolTracer: inner}
	cfg.ConnConfig.Tracer = rec
	return rec
}

// StatementRecorder is a pgx tracer that notes each statement's text and start
// while on. It passes every call to the tracer the pool had, so the statement
// counter keeps counting.
type StatementRecorder struct {
	poolTracer
	mu   sync.Mutex
	on   bool
	sqls []string
	at   []time.Time
	end  map[int]time.Time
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

// TraceQueryStart notes the statement and passes the call on.
func (r *StatementRecorder) TraceQueryStart(ctx context.Context, c *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	if i := r.note(d.SQL); i >= 0 {
		ctx = context.WithValue(ctx, recorderIndex{}, i)
	}
	return r.poolTracer.TraceQueryStart(ctx, c, d)
}

// TraceQueryEnd notes when the statement's rows closed and passes the call on.
func (r *StatementRecorder) TraceQueryEnd(ctx context.Context, c *pgx.Conn, d pgx.TraceQueryEndData) {
	r.noted(ctx)
	r.poolTracer.TraceQueryEnd(ctx, c, d)
}

// TraceBatchQuery notes a batched statement and passes the call on.
func (r *StatementRecorder) TraceBatchQuery(ctx context.Context, c *pgx.Conn, d pgx.TraceBatchQueryData) {
	r.note(d.SQL)
	r.poolTracer.TraceBatchQuery(ctx, c, d)
}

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
