// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package jobfanout

import (
	"net/http"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration"
)

func TestHomeReviewRefreshesOnlyTheCursorAfterUnrelatedWork(t *testing.T) {
	t.Parallel()
	re := setupRunner(t)
	setReviewHours(t, re)
	re.svc = re.newService(re.scriptedPath, compose.WithHomeReviewer(re.scriptedPath.HomeReview))
	if status := re.Call(t, http.MethodPut, homeGrantPath, integration.AnyMap{"granted": true}, nil, nil); status != http.StatusOK {
		t.Fatalf("grant review: %d", status)
	}
	now := time.Date(2026, 1, 4, 18, 30, 0, 0, time.UTC)
	tick := func() string {
		t.Helper()
		if err := re.svc.Tick(re.wsCtx, now); err != nil {
			t.Fatal(err)
		}
		var cursor string
		if err := re.Owner.QueryRow(re.wsCtx, `SELECT encode(cursor_hash,'hex') FROM home_review WHERE proof=home_review_proof(result)`).Scan(&cursor); err != nil {
			t.Fatal(err)
		}
		return cursor
	}
	prior := tick()
	if _, err := re.Owner.Exec(re.wsCtx, `
ALTER TABLE home_review DISABLE TRIGGER home_review_stamp;
UPDATE home_review SET proof=NULL;
ALTER TABLE home_review ENABLE TRIGGER home_review_stamp;
CREATE FUNCTION reject_home_rewrite() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'Unrelated work rewrote the published review'; END $$;
CREATE TRIGGER reject_home_rewrite BEFORE UPDATE OF result, reviewed_at, next_at, revision
 ON home_review FOR EACH ROW EXECUTE FUNCTION reject_home_rewrite();
SELECT bump_home_day_version_all()`); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	fresh := tick()
	if fresh == prior {
		t.Fatal("the verified review still has the stale cursor")
	}
	if got := tick(); got != fresh {
		t.Fatal("the confirmed cursor changed without new evidence")
	}
}
