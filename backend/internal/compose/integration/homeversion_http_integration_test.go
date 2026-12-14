// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
)

// homeRead is GET /v1/home/deals over the wire for the seat, with the tag it
// holds if any. It answers the status, the tag and the body.
func homeRead(t *testing.T, seat *apptest.AppEnv, held string) (int, string, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, seat.TS.URL+"/v1/home/deals", nil)
	if err != nil {
		t.Fatal(err)
	}
	if held != "" {
		req.Header.Set("If-None-Match", held)
	}
	res, err := seat.Client.Do(req) //nolint:bodyclose // closed by apptest.CloseBody below
	if err != nil {
		t.Fatalf("GET /v1/home/deals: %v", err)
	}
	defer apptest.CloseBody(t, res)
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, res.Header.Get("ETag"), string(body)
}

// homeSeat is a member on a copy of the rep role, signed in beside the admin,
// and the key of that role.
func homeSeat(t *testing.T) (admin, seat *apptest.AppEnv, roleKey string) {
	t.Helper()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	e.DescribeCompany(t)
	var role struct {
		Key string `json:"key"`
	}
	mustCall(t, e, "POST", "/v1/roles", AnyMap{"copy_from": "rep", "name": "Home tag"}, http.StatusCreated, &role)
	const email, password = "rep@home-tag.test", "home-tag-rep-password"
	rep := createdRecord(t, e, "/v1/users", AnyMap{"email": email, "display_name": "Hana Tag", "role": role.Key})
	apptest.SetPasswordByLink(t, e, rep, password)
	seat = e.AsSecondSeat(t, email, password)
	return e, seat, role.Key
}

// A held tag must not answer 304 once the reader's role has narrowed, or a
// browser keeps showing rows the reader may no longer see.
func TestAHeldHomeTagStopsAnswering304WhenTheReadersRoleNarrows(t *testing.T) {
	t.Parallel()
	admin, seat, role := homeSeat(t)
	status, tag, _ := homeRead(t, seat, "")
	if status != http.StatusOK || tag == "" {
		t.Fatalf("the first read answered %d with the tag %q", status, tag)
	}
	if again, _, _ := homeRead(t, seat, tag); again != http.StatusNotModified {
		t.Fatalf("an idle read with the held tag answered %d, want 304", again)
	}
	narrow := []struct {
		what string
		path string
		body AnyMap
	}{
		{"the role widens to all records", "/v1/roles/" + role, AnyMap{"row_scope": "all"}},
		{"the role drops activity read", "/v1/roles/" + role + "/objects/activity", AnyMap{"create": false, "read": false, "update": false, "delete": false}},
		{"the role narrows to own records", "/v1/roles/" + role, AnyMap{"row_scope": "own"}},
	}
	for _, step := range narrow {
		mustCall(t, admin, "PATCH", step.path, step.body, http.StatusOK, nil)
		got, next, body := homeRead(t, seat, tag)
		if got != http.StatusOK || next == tag || next == "" {
			t.Fatalf("after %s the held tag answered %d with the tag %q, want 200 and a new tag", step.what, got, next)
		}
		if body == "" {
			t.Fatalf("after %s the answer has no body", step.what)
		}
		tag = next
	}
}

// A grant that runs out writes nothing, so the tag carries the reader's next
// expiry. A held tag from before the expiry must not answer 304 after it.
func TestAHeldHomeTagStopsAnswering304WhenAGrantExpires(t *testing.T) {
	t.Parallel()
	admin, seat, _ := homeSeat(t)
	var company AnyMap
	mustCall(t, admin, "POST", "/v1/companies", AnyMap{"display_name": "Shared account", "source": "manual"}, http.StatusCreated, &company)
	companyID, _ := company["id"].(string)
	var member struct {
		User struct {
			ID string `json:"id"`
		} `json:"user"`
	}
	mustCall(t, seat, "GET", "/v1/me", nil, http.StatusOK, &member)
	// A cold first Home read takes seconds on a busy runner. Warm it before the
	// grant's real-clock life starts, and leave that life room for two more reads.
	if status, _, _ := homeRead(t, seat, ""); status != http.StatusOK {
		t.Fatalf("the warm-up read answered %d", status)
	}
	expires := time.Now().Add(10 * time.Second)
	if _, err := admin.Owner.Exec(t.Context(), `INSERT INTO record_grant (record_type, record_id, subject_type, subject_id, access, granted_by, expires_at)
		VALUES ('company', $1, 'user', $2, 'read', $2, $3)`, companyID, member.User.ID, expires); err != nil {
		t.Fatalf("granting the account to the member: %v", err)
	}
	status, tag, _ := homeRead(t, seat, "")
	if status != http.StatusOK || tag == "" {
		t.Fatalf("the first read answered %d with the tag %q", status, tag)
	}
	if again, _, _ := homeRead(t, seat, tag); again != http.StatusNotModified {
		t.Fatalf("an idle read before the expiry answered %d, want 304", again)
	}
	<-time.After(time.Until(expires.Add(time.Second)))
	got, next, _ := homeRead(t, seat, tag)
	if got != http.StatusOK || next == tag {
		t.Fatalf("after the grant ran out the held tag answered %d with the tag %q, want 200 and a new tag", got, next)
	}
	if strings.TrimSpace(next) == "" {
		t.Fatal("the new tag is empty")
	}
}
