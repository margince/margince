// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"regexp"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

// The cap bounds the messages before any link is joined. A busy mailbox's scan
// then stops at WaitingScanCap instead of judging every message in the horizon.
// Every rule, the live-contact one included, sits inside that bound.
func TestTheWaitingScanCapsTheMessagesBeforeJoiningTheirLinks(t *testing.T) {
	sql := waitingRepliesSQL
	candidates := strings.Index(sql, "a.id = ANY (ARRAY(WITH eligible AS NOT MATERIALIZED (")
	limit := strings.Index(sql, "LIMIT %[4]s))")
	group := strings.Index(sql, "GROUP BY a.id")
	if candidates < 0 || limit < candidates || group < limit {
		t.Fatalf("the cap is not taken over the messages ahead of the grouping: candidates at %d, cap at %d, grouping at %d",
			candidates, limit, group)
	}
	if !strings.Contains(sql[candidates:limit], filedUnderALiveContactSQL) {
		t.Error("the live-contact rule is applied after the cap, so a page can come back short of WaitingScanCap while eligible messages remain")
	}
	if strings.Contains(sql, "HAVING") {
		t.Error("a HAVING over grouped links runs after every message in the horizon is joined, which is the scan the cap exists to stop")
	}
}

// Outside a generic-plan snapshot, a waiting scan keeps its bound values
// visible so the plan can stop at the cap.
func TestTheWaitingScanOutsideAReusedSnapshotPlansAtEveryRun(t *testing.T) {
	args := planEachBind(context.Background(), []any{"asOf"})
	if len(args) != 2 || args[0] != pgx.QueryExecModeDescribeExec || args[1] != "asOf" {
		t.Fatalf("planEachBind(asOf) = %v, want the unnamed exec mode ahead of the arguments", args)
	}
	if plain := waitingListArgs(context.Background(), ListActivitiesInput{}, []any{"x"}); len(plain) != 1 {
		t.Errorf("a list without the waiting filter is planned specially: %v", plain)
	}
}

// Whether a plan walks every contact for each message turns on how many pages
// dead rows spread contacts over. The plan test can miss that; the statement's
// shape cannot. It reads the message's own links first, then each contact by its key.
func TestTheLiveContactTestReadsEachLinkedContactByItsKey(t *testing.T) {
	keyed := regexp.MustCompile(`(?s)FROM activity_link wl\s+WHERE wl\.activity_id = a\.id.*?OFFSET 0\) wl\s+` +
		`CROSS JOIN LATERAL \(SELECT [^)]*FROM contact liveContact\s+WHERE liveContact\.id = wl\.contact_id OFFSET 0\)`)
	if !keyed.MatchString(filedUnderALiveContactSQL) {
		t.Errorf("the live-contact test does not read the message's own links first and each contact by its key:\n%s",
			filedUnderALiveContactSQL)
	}
}
