// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package events

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A pipeline or MULTI keeps executing after a command error. Stop at the
// first refusal so the next pass cannot put that event behind a later one.
const appendPrefix = `
for i, stream in ipairs(KEYS) do
  local reply = redis.pcall('XADD', stream, 'MAXLEN', '~', ARGV[1], '*', ARGV[2], ARGV[i + 2])
  if reply.err then return {i - 1, reply.err} end
end
return {#KEYS, ''}
`

// Limit time on the Redis thread and the unconfirmed prefix on a lost reply.
const relayChunk = 64

func (r *Relay) sendBatch(ctx context.Context, batch []outboxRow) ([]ids.UUID, error) {
	send, cancel := context.WithTimeout(ctx, r.sendBudget)
	defer cancel()
	start, claimed := time.Now(), len(batch)
	shipped := make([]ids.UUID, 0, len(batch))
	defer func() {
		r.log.InfoContext(ctx, "bus: relay batch", "redis_ms", time.Since(start).Milliseconds(),
			"claimed", claimed, "confirmed", len(shipped))
	}()
	for len(batch) > 0 {
		if err := send.Err(); err != nil {
			return shipped, err
		}
		chunk := batch[:min(len(batch), relayChunk)]
		n, err := r.appendChunk(send, chunk)
		for _, row := range chunk[:n] {
			shipped = append(shipped, row.id)
		}
		if err != nil {
			return shipped, err
		}
		batch = batch[n:]
	}
	return shipped, nil
}

func (r *Relay) appendChunk(ctx context.Context, chunk []outboxRow) (int, error) {
	keys := make([]string, len(chunk))
	args := make([]any, 2, len(chunk)+2)
	args[0], args[1] = r.maxLen, envelopeField
	for i, row := range chunk {
		keys[i] = row.stream
		args = append(args, row.envelope)
	}
	reply, err := r.rdb.Eval(ctx, appendPrefix, keys, args...).Slice()
	if err != nil {
		return 0, fmt.Errorf("bus: append outbox chunk: %w", err)
	}
	if len(reply) != 2 {
		return 0, fmt.Errorf("bus: unexpected append response length %d", len(reply))
	}
	count, ok := reply[0].(int64)
	if !ok || count < 0 || count > int64(len(chunk)) {
		return 0, errors.New("bus: invalid append count")
	}
	if count < int64(len(chunk)) {
		return int(count), fmt.Errorf("bus: XADD %s: %v", chunk[count].stream, reply[1])
	}
	return len(chunk), nil
}
