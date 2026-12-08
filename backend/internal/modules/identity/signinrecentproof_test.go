// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package identity

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/config"
	"github.com/margince/margince/backend/internal/platform/settings"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// A change to who may sign in, or how, asks a stale session for a new proof.
// The installation's other settings, saved through the same route, do not.
func TestChangingWhoMaySignInNeedsARecentSignIn(t *testing.T) {
	reg, err := config.NewRegistry(Settings())
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(reg, config.Sources{ReadFile: func(string) ([]byte, error) { return nil, fs.ErrNotExist }})
	if err != nil {
		t.Fatal(err)
	}
	stored := map[string]settings.Definition{}
	for _, def := range cfg.StoredDefinitions() {
		stored[def.Key()] = def
	}
	member := principal.WithActor(t.Context(), principal.Principal{Type: principal.PrincipalHuman, ID: "human:stale"})
	stale := auth.WithSessionProof(member, false)

	signInRules := []string{
		EnabledOidcProviders.Key(), RequireSSO.Key(), RequireMFA.Key(), OidcGroupRoleMap.Key(),
		GoogleDirectoryCredential.Key(), OAuthAccessTokenTTLMinutes.Key(),
		DynamicClientRegistration.Key(), MetadataDocumentClients.Key(),
	}
	for _, key := range signInRules {
		if err := settings.RequireRecentSignInFor(stale, stored[key]); !errors.As(err, new(auth.RecentSignInRequiredError)) {
			t.Errorf("changing %s on a stale session = %v, want a recent sign-in refusal", key, err)
		}
	}
	for _, key := range []string{Name.Key(), McpClientCheck.Key(), DeadWorkBannerHours.Key(), CallWhatsApp.Key()} {
		if err := settings.RequireRecentSignInFor(stale, stored[key]); err != nil {
			t.Errorf("changing %s on a stale session = %v, want allowed", key, err)
		}
	}
}
