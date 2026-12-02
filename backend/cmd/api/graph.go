// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"fmt"
	"io"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/platform/jobs"
	"github.com/margince/margince/backend/internal/platform/keyvault"
)

// graphOptions wires the Microsoft Graph (Outlook/M365) capture surface: the
// OAuth connect/callback transport (which rides the vault, so the caller
// appends these AFTER keyvault options, and after gmailOptions so both
// providers share one connect registry). WithGraphCapture self-gates: absent
// the client id/secret, state key, or public base URL it is a no-op and
// /connectors/graph/* keeps its declared 501.
func graphOptions(cfg apiConfig, pool *pgxpool.Pool, vault keyvault.Vault, logger *slog.Logger, stdout io.Writer) ([]compose.Option, error) {
	graphCfg := compose.GraphConfig{
		ClientID:       cfg.graphClientID,
		ClientSecret:   cfg.graphClientSecret,
		Tenant:         cfg.graphTenant,
		HistoryFolders: cfg.graphHistoryFolders,
		StateKey:       cfg.connectorStateKey,
		PublicBaseURL:  cfg.publicBaseURL,
		APIBaseURL:     cfg.apiBaseURL,
	}
	opts := []compose.Option{compose.WithGraphCapture(graphCfg), compose.WithMessengerOAuth(graphCfg, cfg.posture.IsNonProduction())}
	// The notification webhook needs only the pool and an insert-only client —
	// not the OAuth transport — so a configured token mounts it even while the
	// Entra app is incomplete (connections synced by the worker still route).
	if cfg.graphPushToken != "" {
		pushInserter, err := jobs.NewInserter(pool, logger)
		if err != nil {
			return nil, err
		}
		opts = append(opts, compose.WithGraphPush(pushInserter, compose.GraphPushConfig{Token: cfg.graphPushToken}))
		_, _ = fmt.Fprintln(stdout, "api graph push webhook enabled (/webhooks/graph)")
	}
	// Keyed on what the option itself gates on, not on the environment carrying
	// an app: an installation whose Entra app is stored through Settings mounts
	// the same transport and needs the same backfill ops.
	if graphCfg.TransportMountable() && vault != nil {
		// The backfill ops ride the shared connect registry plus an
		// insert-only client — the api enqueues the paging job, the worker
		// pages. WithCaptureBackfill is idempotent, so a deployment that
		// already mounted it for gmail keeps that wiring.
		backfillInserter, err := jobs.NewInserter(pool, logger)
		if err != nil {
			return nil, err
		}
		opts = append(opts, compose.WithCaptureBackfill(backfillInserter))
	}
	switch {
	case graphCfg.Enabled():
		_, _ = fmt.Fprintln(stdout, "api graph capture connector enabled (/connectors/graph/*, backfill ops)")
	case graphCfg.TransportMountable() && vault != nil:
		_, _ = fmt.Fprintln(stdout, "api graph capture transport mounted; no Entra app in the environment — Settings supplies one, or /connectors/graph/* answers 501")
	// Named separately from the flags case below: the settings that gate this
	// ARE set, and telling an operator to supply them would send them to change
	// values that are already right. A stored Entra app is sealed, so no vault
	// means nowhere to keep its secret — the blocker is the vault, not them.
	//
	// It says so ALONGSIDE whatever the environment app is still missing, not
	// instead of it. An operator here can have two problems at once — no vault
	// AND a half-supplied app — and a line naming one sends them to fix it and
	// boot into the same 501.
	case graphCfg.TransportMountable():
		_, _ = fmt.Fprintf(stdout, "api graph capture transport NOT mounted — no keyvault is configured, "+
			"and a Settings-supplied Entra app has nowhere to seal its client secret%s; surface stays 501\n",
			envAppShortfall(cfg))
	case cfg.graphClientID != "":
		_, _ = fmt.Fprintln(stdout, "api graph capture connector configured but INCOMPLETE — needs --connector-state-key (>=32B) or the vault root key, and --public-base-url; surface stays 501")
	}
	return opts, nil
}

// envAppShortfall names what the ENVIRONMENT's Entra app is still missing, as a
// clause to append, or nothing when the environment supplies none at all.
//
// Nothing in that last case, because an installation configuring its app
// through Settings has not omitted those flags — it declined them, and listing
// them would read as a fault. HALF-supplied is the opposite situation and the
// one worth naming: either flag alone is somebody part-way through, and which
// half is missing is the whole content of the message.
func envAppShortfall(cfg apiConfig) string {
	switch {
	case cfg.graphClientID == "" && cfg.graphClientSecret == "":
		return ""
	case cfg.graphClientSecret == "":
		return ", and the environment app is missing --graph-client-secret"
	case cfg.graphClientID == "":
		return ", and the environment app is missing --graph-client-id"
	default:
		return ""
	}
}
