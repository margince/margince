// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package events

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

type relayProbe struct {
	calls   int
	stall   int
	compete func(context.Context) error
}

func (p *relayProbe) DialHook(next redis.DialHook) redis.DialHook { return next }
func (p *relayProbe) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}

func (p *relayProbe) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		if cmd.Name() != "eval" {
			return next(ctx, cmd)
		}
		p.calls++
		if p.calls == 1 && p.compete != nil {
			if err := p.compete(ctx); err != nil {
				return err
			}
		}
		if p.calls == p.stall {
			if _, bounded := ctx.Deadline(); !bounded {
				return errors.New("unbounded relay")
			}
			<-ctx.Done()
			return ctx.Err()
		}
		return next(ctx, cmd)
	}
}

func TestRelayBoundsRedisAndCommitsOnlyConfirmedChunks(t *testing.T) {
	t.Parallel()
	for name, stall := range map[string]int{"healthy": 0, "slow": 2} {
		t.Run(name, func(t *testing.T) {
			e := setup(t)
			r := e.relay(t)
			if r.sendBudget <= 0 || r.sendBudget >= database.IdleTransactionCeiling {
				t.Fatalf("unsafe Redis budget %s", r.sendBudget)
			}
			probe := &relayProbe{stall: stall}
			e.rdb.AddHook(probe)
			var want []string
			for range r.batchSize {
				want = append(want, e.stage(t, "contact.created", ids.NewV7()).EventID.String())
			}
			if stall != 0 {
				r.sendBudget = time.Second
			}
			n, err := r.relayBatch(t.Context())
			if stall == 0 {
				if err != nil || n != len(want) || probe.calls != 4 {
					t.Fatalf("published %d in %d calls: %v", n, probe.calls, err)
				}
			} else {
				if !errors.Is(err, context.DeadlineExceeded) || n != relayChunk {
					t.Fatalf("published %d before deadline: %v", n, err)
				}
				if rest, err := r.relayBatch(t.Context()); err != nil || rest != len(want)-n {
					t.Fatalf("retry published %d: %v", rest, err)
				}
			}
			if got := e.streamEventIDs(t, "gw:events:crm:contact"); !slices.Equal(got, want) {
				t.Fatalf("lost, repeated or reordered events: got %d, want %d", len(got), len(want))
			}
		})
	}
}

func TestRelayDoesNotAppendPastARefusedStream(t *testing.T) {
	t.Parallel()
	e := setup(t)
	ctx := t.Context()
	entity := ids.NewV7()
	first := e.stage(t, "contact.created", entity)
	e.stage(t, "deal.created", ids.NewV7())
	last := e.stage(t, "contact.updated", entity)
	const bad = "gw:events:crm:deal"
	if err := e.rdb.Set(ctx, bad, "wrong type", 0).Err(); err != nil {
		t.Fatal(err)
	}
	r := e.relay(t)
	if n, err := r.relayBatch(ctx); err == nil || n != 1 {
		t.Fatalf("sent %d before refusal: %v", n, err)
	}
	if err := e.rdb.Del(ctx, bad).Err(); err != nil {
		t.Fatal(err)
	}
	if n, err := r.relayBatch(ctx); err != nil || n != 2 {
		t.Fatalf("retry sent %d: %v", n, err)
	}
	if got := e.streamEventIDs(t, "gw:events:crm:contact"); !slices.Equal(got, []string{first.EventID.String(), last.EventID.String()}) {
		t.Fatalf("out of order: %v", got)
	}
}

func TestRelayReplicaCannotOvertakeUnconfirmedRows(t *testing.T) {
	t.Parallel()
	e := setup(t)
	first, second := e.relay(t), e.relay(t)
	first.batchSize = 1
	entity := ids.NewV7()
	before := e.stage(t, "contact.created", entity)
	after := e.stage(t, "contact.updated", entity)
	probe := &relayProbe{compete: func(ctx context.Context) error {
		n, err := second.relayBatch(ctx)
		if err != nil {
			return err
		}
		if n != 0 {
			return errors.New("second relay passed the first")
		}
		return nil
	}}
	e.rdb.AddHook(probe)
	for _, relay := range []*Relay{first, second} {
		if n, err := relay.relayBatch(t.Context()); err != nil || n != 1 {
			t.Fatalf("published %d: %v", n, err)
		}
	}
	if got := e.streamEventIDs(t, "gw:events:crm:contact"); probe.calls != 2 || !slices.Equal(got, []string{before.EventID.String(), after.EventID.String()}) {
		t.Fatalf("out of order: %v", got)
	}
}
