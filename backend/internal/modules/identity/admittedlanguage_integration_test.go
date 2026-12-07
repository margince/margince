// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package identity

import (
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/database"
	"github.com/margince/margince/backend/internal/platform/settings"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The admission reads the installation's base language with the session, so a
// request answered in it opens no transaction of its own. A change to the
// setting applies from the next request.
func TestTheAdmissionCarriesTheCurrentBaseLanguage(t *testing.T) {
	t.Parallel()
	e := setupRevocationEnv(t, "admitted-language")
	token := e.signIn(t, "device")
	cfg := unlockedConfig(t, e.pool)
	e.svc.WithConfig(cfg)
	e.svc.WithAdmissionSettings(NewInstallationSettings(e.svc.db, settings.New(e.pool, settings.NewRegistry(append(Definitions(), cfg.StoredDefinitions()...)...)), cfg).AdmissionSettings)
	for _, lang := range []string{"de", "vi"} {
		if err := database.WithTx(t.Context(), e.pool, func(tx pgx.Tx) error {
			if _, err := tx.Exec(t.Context(), `DELETE FROM setting WHERE key = $1`, BaseLanguage.Key()); err != nil {
				return err
			}
			_, err := config.SeedTx(t.Context(), tx, nil, BaseLanguage, lang)
			return err
		}); err != nil {
			t.Fatalf("setting the base language to %s: %v", lang, err)
		}
		id, err := e.svc.Authenticate(e.wsOnlyCtx(), token)
		if err != nil {
			t.Fatal(err)
		}
		if id.BaseLanguage != lang {
			t.Fatalf("the admission read base language %q after it was set to %q", id.BaseLanguage, lang)
		}
		admitted := withHumanPrincipal(e.wsOnlyCtx(), id)
		reader, _ := principal.Actor(admitted)
		reader.Permissions.Objects = map[string]principal.ObjectGrant{BaseLanguage.Object(): {Read: true}}
		// No pool: an answer other than the admitted one would have to read it.
		if got := BaseLanguageForPrompt(principal.WithActor(admitted, reader), nil); got != lang {
			t.Errorf("the admitted request was answered in %q, want %q without a read", got, lang)
		}
	}
}
