// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package graph

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/ports/connector"
)

// sharedMailboxWithArchive lists one inbox message and one Archive message
// under the shared mailbox's user root and serves their MIME through the
// folder that holds each.
type sharedMailboxWithArchive struct {
	mu      sync.Mutex
	fetched []string
	counted map[string]string // folder -> ConsistencyLevel sent with its $count
}

// folderCounts gives each folder its own count so a total proves each was read.
var folderCounts = map[string]int{"sentitems": 3, "inbox": 5, "archive": 7}

func (m *sharedMailboxWithArchive) serve(t *testing.T) *httptest.Server {
	t.Helper()
	root := "/users/" + sharedAddress + "/"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		switch {
		case strings.HasSuffix(path, "/token"):
			writeJSON(w, map[string]any{"access_token": "app-tok", "expires_in": 3599})
		case !strings.HasPrefix(path, root):
			t.Errorf("request %s left the shared mailbox's user root", path)
			w.WriteHeader(http.StatusNotFound)
		case strings.HasSuffix(path, "/$value"):
			m.mu.Lock()
			m.fetched = append(m.fetched, strings.TrimPrefix(path, root))
			m.mu.Unlock()
			from := "alice@acme.example"
			if strings.Contains(path, "/f-archive/") {
				from = sharedAddress
			}
			_, err := w.Write(rawMsg(strings.Split(path, "/")[len(strings.Split(path, "/"))-2]+"@mail.example", from))
			if err != nil {
				t.Errorf("writing the message: %v", err)
			}
		case r.URL.Query().Get("$count") == "true":
			// The count addresses the folder by the id the lookup returned ("f-" + name).
			folder := strings.TrimPrefix(strings.Split(strings.TrimPrefix(path, root), "/")[1], "f-")
			m.mu.Lock()
			if m.counted == nil {
				m.counted = map[string]string{}
			}
			m.counted[folder] = r.Header.Get("ConsistencyLevel")
			m.mu.Unlock()
			writeJSON(w, map[string]any{"@odata.count": folderCounts[folder], "value": []any{}})
		case strings.Contains(path, "/mailFolders/"):
			writeJSON(w, map[string]any{"id": "f-" + path[strings.LastIndex(path, "/")+1:]})
		default:
			received := "2026-06-04T08:00:00Z"
			writeJSON(w, map[string]any{"value": []map[string]any{
				{"id": "m-in", "parentFolderId": "f-inbox", "receivedDateTime": received},
				{"id": "m-arch", "parentFolderId": "f-archive", "receivedDateTime": received},
			}})
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

// openSharedWithArchive opens the shared mailbox as the composed connector
// does: history folders first, then the shared reader, which must keep them.
func openSharedWithArchive(t *testing.T, srv *httptest.Server) (*Connector, connector.Auth) {
	t.Helper()
	shared := New(nil, nil).WithHistoryFolders([]string{FolderArchive}).WithSharedMailboxes(SharedMailboxConfig{
		Auth:       SharedAuthConfig{TokenURLFormat: srv.URL + "/%s/token", HTTPClient: srv.Client()},
		HTTPClient: srv.Client(), APIBase: srv.URL,
	})
	opened, state, err := shared.OpenShared(sharedBundle(t, "contoso.example"))
	if err != nil {
		t.Fatal(err)
	}
	return opened.(*Connector), state
}

func TestASharedMailboxEstimateCountsItsOwnInboxSentAndArchive(t *testing.T) {
	mailbox := &sharedMailboxWithArchive{}
	srv := mailbox.serve(t)
	opened, state := openSharedWithArchive(t, srv)

	got, err := opened.EstimateBackfill(context.Background(), state, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("EstimateBackfill: %v", err)
	}
	if got.Messages != 15 {
		t.Errorf("counted %d messages, want 15: 3 Sent Items, 5 Inbox and 7 Archive", got.Messages)
	}
	if len(mailbox.counted) != len(folderCounts) {
		t.Errorf("counted folders %v, want each of %v", mailbox.counted, folderCounts)
	}
	for folder, level := range mailbox.counted {
		if level != "eventual" {
			t.Errorf("%s: $count sent ConsistencyLevel %q, want eventual", folder, level)
		}
	}
}

func TestASharedMailboxHistoryImportReadsArchiveWhenTheInstallationAddsIt(t *testing.T) {
	mailbox := &sharedMailboxWithArchive{}
	srv := mailbox.serve(t)
	opened, state := openSharedWithArchive(t, srv)
	sink := &recordingSink{}
	after := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	res, err := opened.BackfillPage(context.Background(), state, after, "", sink)
	if err != nil {
		t.Fatalf("BackfillPage: %v", err)
	}
	if res.Scanned != 2 || len(sink.recs) != 2 {
		t.Fatalf("scanned %d, stored %d; want the inbox and the Archive message", res.Scanned, len(sink.recs))
	}
	slices.Sort(mailbox.fetched)
	want := []string{"mailFolders/f-archive/messages/m-arch/$value", "mailFolders/f-inbox/messages/m-in/$value"}
	if !slices.Equal(mailbox.fetched, want) {
		t.Errorf("fetched %v, want each message through its own folder %v", mailbox.fetched, want)
	}
	for _, rec := range sink.recs {
		if rec.Counterparty.SentByOwner() {
			t.Errorf("%s: mail read from Archive must not attest the owner sent it", rec.NaturalKey.SourceID)
		}
	}
}
