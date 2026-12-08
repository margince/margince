// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package integration

// A Deal Room copied from a room on another deal. Its wording and documents
// come along, each document as a new file in the new deal's Files. Nothing a
// buyer did in the source comes along.

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync"
	"testing"

	"github.com/margince/margince/backend/internal/compose"
	"github.com/margince/margince/backend/internal/compose/integration/apptest"
	"github.com/margince/margince/backend/internal/platform/blobstore"
)

// heldObjects is an object store that knows which keys hold bytes, and refuses
// every put after the first failAfter.
type heldObjects struct {
	blobstore.Store
	mu        sync.Mutex
	held      map[string]bool
	puts      int
	failAfter int
}

func newHeldObjects() *heldObjects {
	return &heldObjects{Store: blobstore.NewMemory(), held: map[string]bool{}, failAfter: -1}
}

func (h *heldObjects) Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error {
	h.mu.Lock()
	h.puts++
	refused := h.failAfter >= 0 && h.puts > h.failAfter
	h.mu.Unlock()
	if refused {
		return errors.New("the object store refused the put")
	}
	if err := h.Store.Put(ctx, key, r, size, contentType); err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.held[key] = true
	return nil
}

func (h *heldObjects) Delete(ctx context.Context, key string) error {
	h.mu.Lock()
	delete(h.held, key)
	h.mu.Unlock()
	return h.Store.Delete(ctx, key)
}

func (h *heldObjects) count() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.held)
}

// refuseAfter lets n more puts through and refuses every one after them.
func (h *heldObjects) refuseAfter(n int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.failAfter = h.puts + n
}

// masterRoom is deal A ("Acme rollout") with its room of the same title, two
// documents in two groups, and a buyer invited into it.
type masterRoom struct {
	room, deal, company string
	files               []string
}

func openMasterRoom(t *testing.T, e *apptest.AppEnv) masterRoom {
	t.Helper()
	source := openRoomWithABuyer(t, e)
	var deal AnyMap
	if status := e.Call(t, "GET", "/v1/deals/"+source.dealID, nil, nil, &deal); status != http.StatusOK {
		t.Fatalf("read deal A = %d", status)
	}
	company, _ := deal["company_id"].(string)
	m := masterRoom{room: source.roomID, deal: source.dealID, company: company}
	for i, doc := range []struct{ group, title, body string }{
		{"legal", "Partner agreement", "%PDF-1.4 agreement"},
		{"commercial", "Price list", "%PDF-1.4 price list"},
	} {
		status, raw := apptest.UploadAs(t, e, nil, "deal", source.dealID, []byte(doc.body))
		if status != http.StatusCreated {
			t.Fatalf("upload to deal A = %d %s", status, raw)
		}
		file := apptest.AttachmentIDOf(t, raw)
		m.files = append(m.files, file)
		if status := e.Call(t, "POST", "/v1/deal-rooms/"+source.roomID+"/documents", AnyMap{
			"attachment_id": file, "group_key": doc.group, "title": doc.title, "position": i,
		}, nil, nil); status != http.StatusCreated {
			t.Fatalf("add %q to the source room = %d", doc.title, status)
		}
	}
	return m
}

func openDealB(t *testing.T, e *apptest.AppEnv, m masterRoom) string {
	t.Helper()
	stages := apptest.DiscoverSeededPipeline(t, e)
	var deal AnyMap
	if status := e.Call(t, "POST", "/v1/deals", AnyMap{
		"name": "Globex rollout", "pipeline_id": stages.PipelineID, "stage_id": stages.Open,
		"company_id": m.company, "source": "manual",
	}, nil, &deal); status != http.StatusCreated {
		t.Fatalf("create deal B = %d %v", status, deal)
	}
	id, _ := deal["id"].(string)
	return id
}

func roomsOnDeal(t *testing.T, e *apptest.AppEnv, deal string) []any {
	t.Helper()
	var rooms AnyMap
	if status := e.Call(t, "GET", "/v1/deal-rooms?deal_id="+deal, nil, nil, &rooms); status != http.StatusOK {
		t.Fatalf("list rooms = %d", status)
	}
	list, _ := rooms["data"].([]any)
	return list
}

func filesOnDeal(t *testing.T, e *apptest.AppEnv, deal string) int {
	t.Helper()
	var n int
	if err := e.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM attachment WHERE entity_type = 'deal' AND entity_id = $1`, deal).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestARoomCopiedFromAnotherDealTakesItsWordingAndDocumentsAsNewFiles(t *testing.T) {
	t.Parallel()
	blob := newHeldObjects()
	e := apptest.SetupAppWithOptions(t, compose.WithBlobstore(blob))
	e.BootstrapWorkspace(t)
	m := openMasterRoom(t, e)
	dealB := openDealB(t, e, m)

	var room AnyMap
	if status := e.Call(t, "POST", "/v1/deal-rooms", AnyMap{
		"deal_id": dealB, "source_room_id": m.room,
	}, nil, &room); status != http.StatusCreated {
		t.Fatalf("copy the room = %d %v", status, room)
	}
	roomID, _ := room["id"].(string)
	if room["title"] != "Globex rollout" {
		t.Errorf("title = %v, want the source's with deal B's name", room["title"])
	}
	if room["welcome_message"] != "Welcome, Laura." {
		t.Errorf("welcome = %v, want the source's", room["welcome_message"])
	}

	var docs struct {
		Data []struct {
			AttachmentID string `json:"attachment_id"`
			GroupKey     string `json:"group_key"`
			Title        string `json:"title"`
		} `json:"data"`
	}
	if status := e.Call(t, "GET", "/v1/deal-rooms/"+roomID+"/documents", nil, nil, &docs); status != http.StatusOK {
		t.Fatalf("copied documents = %d", status)
	}
	if len(docs.Data) != 2 || docs.Data[0].GroupKey != "commercial" || docs.Data[0].Title != "Price list" ||
		docs.Data[1].GroupKey != "legal" || docs.Data[1].Title != "Partner agreement" {
		t.Fatalf("copied documents = %+v, want the source's two in their groups", docs.Data)
	}
	for _, doc := range docs.Data {
		var owner, key, sourceKey string
		if err := e.Pool.QueryRow(context.Background(), `SELECT c.entity_id::text, c.storage_key,
			(SELECT s.storage_key FROM attachment s WHERE s.entity_id = $2 AND s.checksum = c.checksum)
			FROM attachment c WHERE c.id = $1`, doc.AttachmentID, m.deal).Scan(&owner, &key, &sourceKey); err != nil {
			t.Fatalf("read the copied file: %v", err)
		}
		if owner != dealB || key == sourceKey {
			t.Errorf("document %q is filed on %s under key %s (source key %s), want its own file on deal B",
				doc.Title, owner, key, sourceKey)
		}
	}
	if participants := roomParticipants(t, e, roomID); participants != 0 {
		t.Errorf("the copy has %d participants, want none", participants)
	}

	// Archiving a copy on deal B leaves deal A's file and room alone.
	if status := e.Call(t, "DELETE", "/v1/attachments/"+docs.Data[0].AttachmentID, nil, nil, nil); status != http.StatusNoContent {
		t.Fatalf("archive the copy = %d", status)
	}
	for _, file := range m.files {
		if status := e.Call(t, "GET", "/v1/attachments/"+file, nil, nil, nil); status != http.StatusOK {
			t.Errorf("deal A's file %s after its copy was archived = %d, want 200", file, status)
		}
	}
	if status := e.Call(t, "GET", "/v1/deal-rooms/"+m.room, nil, nil, nil); status != http.StatusOK {
		t.Errorf("deal A's room after its copy's file was archived = %d, want 200", status)
	}
}

// A welcome message sent as null leaves the copy with none, and a blank title
// takes the source's.
func TestACopyWithANullWelcomeTakesNone(t *testing.T) {
	t.Parallel()
	blob := newHeldObjects()
	e := apptest.SetupAppWithOptions(t, compose.WithBlobstore(blob))
	e.BootstrapWorkspace(t)
	m := openMasterRoom(t, e)
	dealB := openDealB(t, e, m)

	var room AnyMap
	if status := e.Call(t, "POST", "/v1/deal-rooms", AnyMap{
		"deal_id": dealB, "source_room_id": m.room, "welcome_message": nil, "title": "  ",
	}, nil, &room); status != http.StatusCreated {
		t.Fatalf("copy the room = %d %v", status, room)
	}
	if welcome, set := room["welcome_message"]; set && welcome != nil {
		t.Errorf("welcome = %v, want none", welcome)
	}
	if room["title"] != "Globex rollout" {
		t.Errorf("title = %v, want the source's with deal B's name", room["title"])
	}
}

// A copy onto an archived deal is refused before any file is copied.
func TestACopyOntoAnArchivedDealCopiesNoFile(t *testing.T) {
	t.Parallel()
	blob := newHeldObjects()
	e := apptest.SetupAppWithOptions(t, compose.WithBlobstore(blob))
	e.BootstrapWorkspace(t)
	m := openMasterRoom(t, e)
	dealB := openDealB(t, e, m)
	if status := e.Call(t, "DELETE", "/v1/deals/"+dealB, nil, nil, nil); status != http.StatusOK {
		t.Fatalf("archive deal B = %d", status)
	}
	blob.mu.Lock()
	puts := blob.puts
	blob.mu.Unlock()

	if status := e.Call(t, "POST", "/v1/deal-rooms", AnyMap{
		"deal_id": dealB, "source_room_id": m.room,
	}, nil, nil); status < http.StatusBadRequest || status >= http.StatusInternalServerError {
		t.Fatalf("copy onto an archived deal = %d, want a refusal", status)
	}
	blob.mu.Lock()
	defer blob.mu.Unlock()
	if blob.puts != puts {
		t.Errorf("a copy onto an archived deal stored %d files before it was refused", blob.puts-puts)
	}
}

func roomParticipants(t *testing.T, e *apptest.AppEnv, room string) int {
	t.Helper()
	var n int
	if err := e.Pool.QueryRow(context.Background(),
		`SELECT count(*) FROM deal_room_participant WHERE room_id = $1`, room).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A source room the caller cannot read answers 404, and nothing is copied.
func TestCopyingAnUnknownRoomAnswersNotFound(t *testing.T) {
	t.Parallel()
	blob := newHeldObjects()
	e := apptest.SetupAppWithOptions(t, compose.WithBlobstore(blob))
	e.BootstrapWorkspace(t)
	m := openMasterRoom(t, e)
	dealB := openDealB(t, e, m)
	stored := blob.count()

	if status := e.Call(t, "POST", "/v1/deal-rooms", AnyMap{
		"deal_id": dealB, "source_room_id": "0193a2f4-0000-7000-8000-000000000001",
	}, nil, nil); status != http.StatusNotFound {
		t.Fatalf("copy of an unknown room = %d, want 404", status)
	}
	if rooms := roomsOnDeal(t, e, dealB); len(rooms) != 0 || blob.count() != stored {
		t.Errorf("a refused copy left %d rooms and %d new objects", len(rooms), blob.count()-stored)
	}
}

// One file that fails to copy leaves no room, no file and no stored object.
func TestAFailedFileCopyLeavesNoRoomAndNoFile(t *testing.T) {
	t.Parallel()
	blob := newHeldObjects()
	e := apptest.SetupAppWithOptions(t, compose.WithBlobstore(blob))
	e.BootstrapWorkspace(t)
	m := openMasterRoom(t, e)
	dealB := openDealB(t, e, m)
	stored := blob.count()
	blob.refuseAfter(1)

	if status := e.Call(t, "POST", "/v1/deal-rooms", AnyMap{
		"deal_id": dealB, "source_room_id": m.room,
	}, nil, nil); status < http.StatusInternalServerError {
		t.Fatalf("copy with a failing object store = %d, want a server error", status)
	}
	if rooms := roomsOnDeal(t, e, dealB); len(rooms) != 0 {
		t.Errorf("a failed copy left a room: %v", rooms)
	}
	if n := filesOnDeal(t, e, dealB); n != 0 {
		t.Errorf("a failed copy left %d files on deal B", n)
	}
	if blob.count() != stored {
		t.Errorf("a failed copy left %d stored objects", blob.count()-stored)
	}
}
