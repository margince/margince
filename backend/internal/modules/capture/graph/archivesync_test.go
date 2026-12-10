// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package graph

import (
	"context"
	"testing"
)

func archiveSyncAPI() *fakeAPI {
	return &fakeAPI{
		email:          owner,
		deltaIDs:       []string{"m3"},
		deltaLink:      "https://graph/delta?token=inbox-2",
		sentInitIDs:    []string{"s1"},
		archiveInitIDs: []string{"a1"},
		raws: map[string][]byte{
			"m3": rawMsg("m3@mail.example", "alice@acme.com"),
			"s1": sentMsg("s1@mail.example", "buyer@acme.com"),
			"a1": rawMsg("a1@mail.example", owner),
		},
	}
}

func TestSyncReadsArchiveOnlyWhenTheInstallationAddsIt(t *testing.T) {
	prior := testCursor(t, cursorState{DeltaLink: "https://graph/delta?token=inbox-1", SentDeltaLink: "https://graph/delta?token=sent-1", Email: owner})
	for _, tc := range []struct {
		name  string
		extra []string
		want  int
	}{{"default", nil, 0}, {"archive added", []string{FolderArchive}, 1}} {
		api := archiveSyncAPI()
		sink := &recordingSink{}
		cur, err := pinnedConn(api).WithHistoryFolders(tc.extra).Sync(context.Background(), authBytes(t), prior, sink)
		if err != nil {
			t.Fatalf("%s: Sync: %v", tc.name, err)
		}
		if api.archiveInitCalls != tc.want {
			t.Errorf("%s: archive anchored %d time(s), want %d", tc.name, api.archiveInitCalls, tc.want)
		}
		cs, _ := parseCursor(cur)
		if (cs.ArchiveDeltaLink != "") != (tc.want == 1) {
			t.Errorf("%s: archive link = %q", tc.name, cs.ArchiveDeltaLink)
		}
		archived := 0
		for _, rec := range sink.recs {
			if rec.NaturalKey.SourceID != "a1@mail.example" {
				continue
			}
			archived++
			if rec.Counterparty.SentByOwner() {
				t.Errorf("%s: archived mail must not attest the owner sent it", tc.name)
			}
		}
		if archived != tc.want {
			t.Errorf("%s: stored %d archived record(s), want %d", tc.name, archived, tc.want)
		}
	}
}

func TestSyncSkipsAnAbsentArchive(t *testing.T) {
	api := archiveSyncAPI()
	api.noArchive = true
	prior := testCursor(t, cursorState{DeltaLink: "https://graph/delta?token=inbox-1", SentDeltaLink: "https://graph/delta?token=sent-1", Email: owner})
	if _, err := pinnedConn(api).WithHistoryFolders([]string{FolderArchive}).Sync(context.Background(), authBytes(t), prior, &recordingSink{}); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if api.archiveInitCalls != 0 {
		t.Error("an absent Archive was read")
	}
}
