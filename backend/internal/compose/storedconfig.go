// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// A stored setting a boot source sets is locked: it reads as that value and
// refuses a change. A composition holds the configuration its program loaded,
// builds its stores over it and puts it on every context it serves. Work that
// starts from a bare context reads the one the program bound for the process.

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/keyvault"
	"github.com/margince/margince/backend/internal/platform/settings"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// UseConfig binds the configuration this program loaded for the process. A
// program that reads stored settings calls it once, after Load and before it
// composes. The keys derived from its root key are bound with it.
func UseConfig(c *config.Config) {
	config.Bind(c)
	storekit.UseSuppressionKey(keyvault.DerivedKey(c, storekit.SuppressionKeyLabel))
}

// ConfigContext is ctx serving the program that loaded c, with the keys its
// root key derives.
func ConfigContext(ctx context.Context, c *config.Config) context.Context {
	ctx = config.WithBound(ctx, c)
	return storekit.WithSuppressionKey(ctx, keyvault.DerivedKey(c, storekit.SuppressionKeyLabel))
}

// composedConfig is the configuration of the program a composition serves.
type composedConfig struct{ config *config.Config }

// WithConfig hands the composition the configuration its program loaded. Every
// request it serves reads its locks from that one.
func WithConfig(c *config.Config) Option {
	return func(s *Server, _ *pgxpool.Pool) { s.config = c }
}

// servingConfig puts c on the context of every request next serves.
func servingConfig(c *config.Config, next http.Handler) http.Handler {
	if c == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(ConfigContext(r.Context(), c)))
	})
}

// loadedConfig is the configuration of the program ctx serves. A process that
// loaded none, such as a test composing stores, reads one where no boot source
// sets anything.
func loadedConfig(ctx context.Context) *config.Config {
	if c := config.Bound(ctx); c != nil {
		return c
	}
	return unsetConfig()
}

// StoredConfig reads and saves stored settings through pool. A call takes its
// locks from the program its context serves, else from the one the process
// bound.
func StoredConfig(pool *pgxpool.Pool) *config.Config {
	c := config.ProcessBound()
	if c == nil {
		c = unsetConfig()
	}
	return c.WithDatabase(NewSettingsStore(pool))
}

// WithVault is cfg sealing its secret settings in vault, under the installation's
// company. A role with no vault keeps cfg, which then refuses to
// seal or open one.
func WithVault(cfg *config.Config, vault keyvault.Vault, log *slog.Logger) *config.Config {
	if vault == nil {
		return cfg
	}
	return cfg.WithSealer(vaultSealer(vault, log))
}

// sealedSettingReplaced names a replaced sealed setting in the credential queue and its log lines.
const sealedSettingReplaced = "sealed setting replaced"

func vaultSealer(vault keyvault.Vault, log *slog.Logger) config.Sealer {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return config.Sealer{
		Seal: func(ctx context.Context, company ids.WorkspaceID, plaintext string) (string, error) {
			ref, err := vault.Put(ctx, company, []byte(plaintext))
			return string(ref), err
		},
		Resolve: func(ctx context.Context, company ids.WorkspaceID, ref string) (string, error) {
			secret, err := vault.Get(ctx, company, keyvault.Ref(ref))
			return string(secret), err
		},
		Queue: func(ctx context.Context, tx pgx.Tx, ref string) error {
			return keyvault.Retire(ctx, tx, keyvault.Ref(ref), sealedSettingReplaced)
		},
		Retire: func(ctx context.Context, company ids.WorkspaceID, ref string) {
			keyvault.DeleteDetached(ctx, vault, log, company.UUID, keyvault.Ref(ref), sealedSettingReplaced)
		},
	}
}

// unsetConfig holds every stored setting with no boot source. It is also where
// the settings catalog finds their rows, which every program registers alike.
var unsetConfig = sync.OnceValue(func() *config.Config {
	reg, err := config.NewRegistry(StoredSettings())
	if err != nil {
		panic(err)
	}
	cfg, err := config.Load(reg, config.Sources{ReadFile: func(string) ([]byte, error) { return nil, fs.ErrNotExist }})
	if err != nil {
		panic(err)
	}
	return cfg
})

// StoredSettings are the settings an administrator may also change at run
// time, for a program lane whose registry must lock them as the worker's does.
func StoredSettings() []config.Any {
	var stored []config.Any
	for _, s := range allSettings() {
		if s.Stored() {
			stored = append(stored, s)
		}
	}
	return stored
}

// storedDefinitions are the rows of the stored settings, for the settings catalog.
func storedDefinitions() []settings.Definition { return unsetConfig().StoredDefinitions() }

// metricsGate is who may read /metrics. The token comes from --metrics-token.
// With no token every scrape is refused unless open is set, because the
// exposition names routes and job telemetry. The token is checked over plain
// HTTP, so it holds only across a trusted hop (gateMetrics). open is set by
// WithOpenMetrics from --metrics-access=open.
type metricsGate struct {
	metricsToken string
	metricsOpen  bool
}
