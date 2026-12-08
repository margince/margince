// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package agentaccess

import (
	"net/http"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration"
)

// A passport made by POST /v1/passports answers to no OAuth grant. A tool that
// hands it back at /oauth/revoke ends it, recorded as its human's own
// revocation, and the connected client beside it keeps working.
func TestRevokingALocalPassportEndsIt(t *testing.T) {
	t.Parallel()
	c := setupConnectedClient(t)
	var minted struct {
		Token string `json:"token"`
	}
	if status := c.Call(t, "POST", "/v1/passports", integration.AnyMap{
		"label": "local agent", "scopes": []string{"read"},
	}, nil, &minted); status != http.StatusCreated {
		t.Fatalf("issue a local passport -> %d", status)
	}
	if code := listTools(t, c.AppEnv, minted.Token).StatusCode; code != http.StatusOK {
		t.Fatalf("precondition: the local passport on /mcp -> %d", code)
	}

	if status := c.revoke(t, minted.Token, ""); status != http.StatusOK {
		t.Fatalf("revoke -> %d, want 200", status)
	}

	if code := listTools(t, c.AppEnv, minted.Token).StatusCode; code != http.StatusUnauthorized {
		t.Fatalf("after /oauth/revoke the local passport on /mcp -> %d, want 401", code)
	}
	assertOwnerCount(t, c.oauthEnv, 1, `SELECT count(*) FROM passport WHERE token_hash = $1 AND revoked_at IS NOT NULL`,
		sha256Hex(minted.Token))
	assertOwnerCount(t, c.oauthEnv, 1,
		`SELECT count(*) FROM audit_log WHERE entity_type = 'passport' AND action = 'archive'`)
	assertOwnerCount(t, c.oauthEnv, 1,
		`SELECT count(*) FROM event_outbox WHERE envelope->>'type' = 'passport.revoked'`)
	if status := c.revoke(t, minted.Token, "access_token"); status != http.StatusOK {
		t.Fatalf("a second revoke -> %d, want 200", status)
	}
	assertOwnerCount(t, c.oauthEnv, 1,
		`SELECT count(*) FROM audit_log WHERE entity_type = 'passport' AND action = 'archive'`)
	if code := c.callMCP(t); code != http.StatusOK {
		t.Fatalf("the OAuth connection beside it -> %d, want 200", code)
	}
}
