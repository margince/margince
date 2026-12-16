// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// The archived answers a census of the contract cannot reach. A take queues
// behind an archive, a removal repeats after its room closed, and a company
// ends a program it never had. TestEveryWriteOnAnArchivedRecordAnswersArchivedSlice1
// and its sibling slices hold every other write on an archived record.

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"

	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/platform/testdb"
)

func archived(t *testing.T, e *apptest.AppEnv, path string) {
	t.Helper()
	if status := e.Call(t, "DELETE", path, nil, nil, nil); status < 200 || status > 299 {
		t.Fatalf("archiving %s → %d, want 2xx", path, status)
	}
}

func assertArchivedAnswer(t *testing.T, e *apptest.AppEnv, what, method, path string, body AnyMap, headers map[string]string) {
	t.Helper()
	// A nil map would go out as a JSON null body.
	var payload any
	if body != nil {
		payload = body
	}
	var problem problemBody
	if status := e.Call(t, method, path, payload, headers, &problem); status != http.StatusConflict || problem.Code != "record_archived" {
		t.Errorf("%s → %d %q, want 409 record_archived", what, status, problem.Code)
	}
}

// A take that queues behind an archive on the task's row reads that archive.
// It answers as a take of an archived task does.
func TestATakeQueuedBehindAnArchiveIsRefusedAsArchived(t *testing.T) {
	t.Parallel()
	e := archivingApp(t)
	ctx := context.Background()
	task := made(t, e, "/v1/activities", AnyMap{"kind": "task", "subject": "Raced task"})
	holder, err := e.Pool.Begin(ctx)
	if err != nil {
		t.Fatalf("opening the holding transaction: %v", err)
	}
	defer rollbackHolder(t, holder)
	var holderPID int32
	if err := holder.QueryRow(ctx, `SELECT pg_backend_pid()`).Scan(&holderPID); err != nil {
		t.Fatalf("reading the holder's backend: %v", err)
	}
	if _, err := holder.Exec(ctx, `SELECT 1 FROM activity WHERE id = $1 FOR UPDATE`, task.ID); err != nil {
		t.Fatalf("holding the task: %v", err)
	}

	archive, take := make(chan archiveAnswer, 1), make(chan takeAnswer, 1)
	returned := make(chan struct{}, 2)
	go func() {
		status, err := callArchive(e, "DELETE", "/v1/activities/"+task.ID, nil)
		archive <- archiveAnswer{status: status, err: err}
		returned <- struct{}{}
	}()
	testdb.AwaitQueuedBehind(t, e.Pool, holderPID, 1, returned, "the archive")
	go func() {
		answer := callOffTheTest(e, "POST", "/v1/activities/"+task.ID+"/take", map[string]string{"If-Match": strconv.FormatInt(task.Version, 10)})
		take <- answer
		returned <- struct{}{}
	}()
	testdb.AwaitQueuedBehind(t, e.Pool, holderPID, 2, returned, "the archive and the take")
	if err := holder.Rollback(ctx); err != nil {
		t.Fatalf("releasing the task: %v", err)
	}
	if answer := <-archive; answer.err != nil || answer.status < 200 || answer.status > 299 {
		t.Fatalf("the archive → %d %v, want 2xx", answer.status, answer.err)
	}
	if answer := <-take; answer.err != nil || answer.status != http.StatusConflict || answer.code != "record_archived" {
		t.Errorf("the take behind the archive → %d %q %v, want 409 record_archived", answer.status, answer.code, answer.err)
	}
}

type takeAnswer struct {
	status int
	code   string
	err    error
}

// callOffTheTest is one request that reports its failure instead of ending the
// test, because it runs off the test's goroutine.
func callOffTheTest(e *apptest.AppEnv, method, path string, headers map[string]string) takeAnswer {
	req, err := http.NewRequestWithContext(context.Background(), method, e.TS.URL+path, nil)
	if err != nil {
		return takeAnswer{err: err}
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	resp, err := e.Client.Do(req)
	if err != nil {
		return takeAnswer{err: err}
	}
	var problem struct {
		Code string `json:"code"`
	}
	decodeErr := json.NewDecoder(resp.Body).Decode(&problem)
	if closeErr := resp.Body.Close(); closeErr != nil {
		return takeAnswer{err: closeErr}
	}
	if decodeErr != nil && resp.StatusCode >= 400 {
		return takeAnswer{status: resp.StatusCode, err: decodeErr}
	}
	return takeAnswer{status: resp.StatusCode, code: problem.Code}
}

// A removed document stays removed when its room closes, so a repeat of the
// removal still answers the removed entry and writes nothing.
func TestARemovalRepeatedAfterTheRoomClosedAnswersTheRemovedDocument(t *testing.T) {
	t.Parallel()
	e := archivingApp(t)
	subject := archiveFixtures["removeDealRoomDocument"](t, e)
	room := subject.params["id"]
	path := "/v1" + fillPath("/deal-rooms/{id}/documents/{documentId}", subject.params)
	first := map[string]string{"If-Match": strconv.FormatInt(subject.version, 10)}
	mustCall(t, e, "DELETE", path, nil, http.StatusOK, nil)
	mustCall(t, e, "POST", "/v1/deal-rooms/"+room+"/close", AnyMap{}, http.StatusOK, nil)

	before := tracesOf(t, e, subject.record)
	var removed struct {
		ID         string  `json:"id"`
		ArchivedAt *string `json:"archived_at"`
	}
	if status := e.Call(t, "DELETE", path, nil, first, &removed); status != http.StatusOK || removed.ID != subject.record || removed.ArchivedAt == nil {
		t.Fatalf("removing again in the closed room → %d %+v, want 200 with the removed document", status, removed)
	}
	if after := tracesOf(t, e, subject.record); after != before {
		t.Errorf("the repeat in the closed room wrote audit or event rows: %d → %d", before, after)
	}
}

func TestEndingAProgramACompanyNeverHadIsNotFound(t *testing.T) {
	t.Parallel()
	e := archivingApp(t)
	never := madeCompany(t, e)
	if status := e.Call(t, "DELETE", "/v1/companies/"+never.ID+"/partner", nil, nil, nil); status != http.StatusNotFound {
		t.Errorf("ending a program a company never had → %d, want 404", status)
	}
}
