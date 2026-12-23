// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

import (
	"context"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/platform/clocktest"
	"github.com/margince/margince/backend/internal/platform/database"
)

func TestSixRecordPagesLeaveRoomForMe(t *testing.T) {
	t.Parallel()
	e := apptest.SetupApp(t)
	e.BootstrapWorkspace(t)
	contact := createdRecord(t, e, "/v1/contacts", AnyMap{"linkedin_url": apptest.ContactProfile(), "source": "manual", "full_name": "Sam Buyer"})
	company := createdRecord(t, e, "/v1/companies", AnyMap{"display_name": "Northwind", "source": "manual"})
	paths := []recordRead{
		{"/v1/contacts/" + contact + "/360", http.StatusOK},
		{"/v1/companies/" + company + "/360", http.StatusOK},
		{"/v1/activities/latest-inbound?entity_type=contact&entity_id=" + contact, http.StatusOK},
	}
	checkPageCapacity(t, e, append(paths, paths...))
}

func TestRecordSideReadsSharePageCapacity(t *testing.T) {
	t.Parallel()
	e := transcriptDoorApp(t, "page-capacity", "Page capacity", "ada@capacity.test")
	contact := createdRecord(t, e, "/v1/contacts", AnyMap{"linkedin_url": apptest.ContactProfile(), "source": "manual", "full_name": "Sam Buyer"})
	transcript := "/v1/activities/" + logTranscript(t, e, transcriptText) + "/transcript-proposals"
	var started startedRead
	mustCall(t, e, http.MethodPost, transcript, nil, http.StatusAccepted, &started)
	checkPageCapacity(t, e, []recordRead{
		{"/v1/contacts/" + contact + "/conversation-suggestions", http.StatusOK},
		{transcript + "/latest", http.StatusOK},
		{transcript + "/" + started.ReadID, http.StatusOK},
		// Admission must precede even the lookup that establishes absence.
		{"/v1/approvals/" + contact, http.StatusNotFound},
	})
}

type recordRead struct {
	path   string
	status int
}

func checkPageCapacity(t *testing.T, e *apptest.AppEnv, paths []recordRead) {
	t.Helper()
	release := make(chan struct{})
	resume := sync.OnceFunc(func() { close(release) })
	// Pause the first checkout after admission, without holding any table locks.
	app := e.RebootWith(t, func(cfg *pgxpool.Config) {
		cfg.MaxConns = 8
		cfg.PrepareConn = func(ctx context.Context, _ *pgx.Conn) (bool, error) {
			if m, ok := database.StatementMeterOf(ctx); ok && m.Cost().Admissions > 0 {
				select {
				case <-release:
				case <-ctx.Done():
					return false, ctx.Err()
				}
			}
			return true, nil
		}
	})
	defer resume()
	mustCall(t, app, http.MethodGet, "/v1/me", nil, http.StatusOK, nil)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	results := make(chan error, len(paths))
	for _, path := range paths {
		go func() { results <- fetchRecord(t.Context(), app, path) }()
	}
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for {
		stats := database.ReadAdmissionStats(app.Pool)
		if stats.Active == stats.Capacity && stats.Waiters == int64(cap(results))-stats.Capacity && int64(app.Pool.Stat().AcquiredConns()) == stats.Capacity {
			break
		}
		select {
		case err := <-results:
			t.Fatalf("record bypassed admission: %v", err)
		case <-ctx.Done():
			t.Fatalf("record reads did not saturate admission: %+v", stats)
		case <-tick.C:
		}
	}
	start := clocktest.Now(t)
	if err := fetchRecord(ctx, app, recordRead{"/v1/me", http.StatusOK}); err != nil {
		t.Fatal(err)
	}
	t.Logf("GET /me with all page slots occupied: %s", clocktest.Now(t).Sub(start))
	resume()
	for range cap(results) {
		if err := <-results; err != nil {
			t.Error(err)
		}
	}
}

func fetchRecord(ctx context.Context, app *apptest.AppEnv, read recordRead) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, app.TS.URL+read.path, nil)
	if err != nil {
		return err
	}
	resp, err := app.Client.Do(req)
	if err != nil {
		return err
	}
	if err := resp.Body.Close(); err != nil {
		return err
	}
	if resp.StatusCode != read.status {
		return fmt.Errorf("%s: %s, want %d", read.path, resp.Status, read.status)
	}
	return nil
}
