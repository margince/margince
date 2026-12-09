// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What the api role builds over its one raw-Redis handle.

package main

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/modules/ai"
	"github.com/margince/margince/backend/internal/platform/agentvolume"
	"github.com/margince/margince/backend/internal/platform/events"
	"github.com/margince/margince/backend/internal/platform/providerhealthstore"
	"github.com/margince/margince/backend/internal/platform/ratelimit"
)

// sharedRedisClient opens the one raw-Redis handle of this role, which the
// agent volume meter and the non-production reset share. The client is lazy, so
// a split deployment that cannot reach Redis still boots, and /readyz reports it.
func sharedRedisClient(cfg apiConfig, logger *slog.Logger) (*redis.Client, func()) {
	// The bus's own parser reads a `host:port/N` database as the relay does. A
	// malformed suffix only warns here, because the relay refuses it.
	redisOpts, err := events.ClientOptions(cfg.redisAddr, cfg.redisPassword)
	if err != nil {
		logger.Warn("the redis address names no usable logical database; using its host as given",
			"addr", cfg.redisAddr, "err", err)
		redisOpts = &redis.Options{Addr: cfg.redisAddr, Password: cfg.redisPassword}
	}
	rdb := redis.NewClient(redisOpts)
	return rdb, func() {
		if err := rdb.Close(); err != nil {
			logger.Warn("closing the shared redis client", "err", err)
		}
	}
}

// newVolumeMeter is the meter judged by the allowances an admin saved, counted
// in rdb. A role whose rdb is nil gets the fail-closed meter New builds.
func newVolumeMeter(rdb *redis.Client, pool *pgxpool.Pool) *agentvolume.Meter {
	return agentvolume.New(rdb, agentvolume.Limits{}, agentvolume.DefaultWindow).
		WithPolicySource(compose.NewAgentAllowanceSource(pool)).WithCompany(compose.AgentVolumeCompany(pool))
}

// agentVolumeOptions binds the meter the model path also charges, so one agent's
// spend is counted in one window.
func agentVolumeOptions(volumeMeter *agentvolume.Meter) []compose.Option {
	return []compose.Option{compose.WithAgentVolume(volumeMeter)}
}

// shareThroughRedis hands the Redis client to the two process-wide registries
// that coordinate this process with the others: rate limits and provider health.
func shareThroughRedis(ctx context.Context, rdb *redis.Client) {
	ratelimit.ShareProcess(rdb)
	ai.ShareProviderHealth(ctx, providerhealthstore.New(rdb))
}
