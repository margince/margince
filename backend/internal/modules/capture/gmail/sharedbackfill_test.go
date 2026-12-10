// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package gmail

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"
)

// A shared mailbox lists history with a date query and no label filter, so
// mail filed under any label is read. Only spam and trash stay out, and the
// fake honours includeSpamTrash the way Gmail does.
func TestASharedGmailHistoryImportReadsLabelsBeyondInbox(t *testing.T) {
	labels := map[string][]string{
		"inbox@mail.gmail.com":  {"INBOX"},
		"filed@mail.gmail.com":  {"Label_7"},
		"update@mail.gmail.com": {"CATEGORY_UPDATES"},
		"spam@mail.gmail.com":   {"SPAM"},
		"trash@mail.gmail.com":  {"TRASH"},
	}
	var listed []url.Values
	mux := http.NewServeMux()
	mux.HandleFunc("/messages", func(w http.ResponseWriter, r *http.Request) {
		listed = append(listed, r.URL.Query())
		var msgs []map[string]string
		for id, ls := range labels {
			if r.URL.Query().Get("includeSpamTrash") == "false" && (slices.Contains(ls, "SPAM") || slices.Contains(ls, "TRASH")) {
				continue
			}
			msgs = append(msgs, map[string]string{"id": id})
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"messages": msgs}); err != nil {
			t.Errorf("encode: %v", err)
		}
	})
	mux.HandleFunc("/messages/", func(w http.ResponseWriter, r *http.Request) {
		id := strings.TrimPrefix(r.URL.Path, "/messages/")
		raw := rawMsg(id, "alice@acme.com")
		if err := json.NewEncoder(w).Encode(map[string]any{
			"raw": base64.RawURLEncoding.EncodeToString(raw), "labelIds": labels[id], "internalDate": "1780560000000",
		}); err != nil {
			t.Errorf("encode: %v", err)
		}
	})
	mailbox := httptest.NewServer(mux)
	t.Cleanup(mailbox.Close)
	var forms []url.Values
	token := googleTokenEndpoint(t, http.StatusOK, `{"access_token":"mbx-tok","expires_in":3599}`, &forms)
	opened, state, err := sharedGmail(token, mailbox).OpenShared(sharedAuth(t, serviceAccountKey(t), sharedMailbox))
	if err != nil {
		t.Fatal(err)
	}
	sink := &recordingSink{}

	res, err := opened.(*Connector).BackfillPage(context.Background(), state, time.Unix(1767571200, 0), "", sink)
	if err != nil {
		t.Fatalf("BackfillPage: %v", err)
	}

	if len(listed) != 1 || !strings.HasPrefix(listed[0].Get("q"), "after:") || listed[0].Get("includeSpamTrash") != "false" || listed[0].Has("labelIds") {
		t.Fatalf("list query = %v, want a date query with spam and trash off and no label filter", listed)
	}
	var got []string
	for _, rec := range sink.recs {
		got = append(got, rec.Source)
	}
	slices.Sort(got)
	want := []string{"gmail:filed@mail.gmail.com", "gmail:inbox@mail.gmail.com", "gmail:update@mail.gmail.com"}
	if !slices.Equal(got, want) || res.Captured != 3 {
		t.Fatalf("stored %v (captured %d), want mail under every label but spam and trash", got, res.Captured)
	}
}
