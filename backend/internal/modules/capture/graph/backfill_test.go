// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package graph

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

func TestEstimateBackfillAsksProviderForTheWindow(t *testing.T) {
	after := time.Date(2026, 1, 18, 0, 0, 0, 0, time.UTC)
	api := &fakeAPI{estimate: 4200}
	c := pinnedConn(api)

	got, err := c.EstimateBackfill(context.Background(), authBytes(t), after)
	if err != nil {
		t.Fatalf("EstimateBackfill: %v", err)
	}
	if got.Messages != 4200 {
		t.Errorf("estimate = %d, want the provider's count 4200", got.Messages)
	}
	// Never a floor here: Graph answers an exact $count, so there is no cap to
	// bind and nothing for a surface to qualify.
	if got.Floor {
		t.Error("an exact $count was reported as a floor, which would make the preview hedge a number it knows")
	}
	if !api.estimateAfter.Equal(after) {
		t.Errorf("estimate window boundary = %v, want %v", api.estimateAfter, after)
	}
}

func TestBackfillPageCapturesAndCounts(t *testing.T) {
	api := &fakeAPI{
		listIDs:  []string{"m1", "m2", "m3"},
		listNext: "https://graph/messages?skiptoken=next",
		raws: map[string][]byte{
			"m1": rawMsg("m1@mail.example", "alice@acme.com"),
			"m2": []byte("not an rfc822 message at all"),
			"m3": rawMsg("m3@mail.example", "bob@acme.com"),
		},
	}
	c := pinnedConn(api)
	sink := &recordingSink{}

	res, err := c.BackfillPage(context.Background(), authBytes(t), time.Time{}, "", sink)
	if err != nil {
		t.Fatalf("BackfillPage: %v", err)
	}
	if res.NextToken != "https://graph/messages?skiptoken=next" {
		t.Errorf("NextToken = %q, want the provider's nextLink", res.NextToken)
	}
	if res.Scanned != 3 || res.Captured != 2 || res.Skipped != 1 {
		t.Errorf("tally = %+v, want scanned=3 captured=2 skipped=1 (the unparseable message is a skip)", res)
	}
	if len(sink.recs) != 2 {
		t.Errorf("sink received %d records, want 2", len(sink.recs))
	}
}

// observedProgress records every live report a page makes, in order.
type observedProgress struct{ calls [][3]int }

func (p *observedProgress) Observed(_ context.Context, scanned, captured, skipped int) {
	p.calls = append(p.calls, [3]int{scanned, captured, skipped})
}

func TestBackfillPageReportsProgressAfterEveryMessage(t *testing.T) {
	// A page is a hundred messages and minutes of provider I/O, so the walk
	// reports as it goes rather than only in its result. The numbers are the
	// page's absolute tally at each step: messages WALKED (not the page's
	// listing, which a retry would repeat) and how many of them were captured.
	api := &fakeAPI{
		listIDs: []string{"m1", "m2", "m3"},
		raws: map[string][]byte{
			// m2 is unparseable, so the second step advances scanned but not captured.
			"m1": rawMsg("m1@mail.example", "alice@acme.com"),
			"m2": []byte("not an rfc822 message at all"),
			"m3": rawMsg("m3@mail.example", "bob@acme.com"),
		},
	}
	c := pinnedConn(api)
	progress := &observedProgress{}
	ctx := connector.WithBackfillProgress(context.Background(), progress)

	res, err := c.BackfillPage(ctx, authBytes(t), time.Time{}, "", &recordingSink{})
	if err != nil {
		t.Fatalf("BackfillPage: %v", err)
	}
	want := [][3]int{{1, 1, 0}, {2, 1, 1}, {3, 2, 1}}
	if len(progress.calls) != len(want) {
		t.Fatalf("progress reported %d times, want one report per message: %v", len(progress.calls), progress.calls)
	}
	for i, w := range want {
		if progress.calls[i] != w {
			t.Fatalf("report %d = scanned %d / captured %d / skipped %d, want %d / %d / %d", i, progress.calls[i][0], progress.calls[i][1], progress.calls[i][2], w[0], w[1], w[2])
		}
	}
	if last := progress.calls[len(progress.calls)-1]; last[0] != res.Scanned || last[1] != res.Captured || last[2] != res.Skipped {
		t.Fatalf("last report = %v, want it to agree with the page result %+v", last, res)
	}
}

func TestBackfillPageWithoutAReporterWalksNormally(t *testing.T) {
	// Reporting is optional on both sides: a context carrying no reporter must
	// walk the page exactly as before, never panic on a missing one.
	api := &fakeAPI{listIDs: []string{"m1"}, raws: map[string][]byte{"m1": rawMsg("m1@mail.example", "alice@acme.com")}}

	res, err := pinnedConn(api).BackfillPage(context.Background(), authBytes(t), time.Time{}, "", &recordingSink{})
	if err != nil || res.Scanned != 1 || res.Captured != 1 {
		t.Fatalf("page = %+v, %v — want an unreported page to walk normally", res, err)
	}
}

func TestBackfillPageResumesFromToken(t *testing.T) {
	api := &fakeAPI{listIDs: nil, listNext: ""}
	c := pinnedConn(api)

	res, err := c.BackfillPage(context.Background(), authBytes(t), time.Time{}, "https://graph/messages?skiptoken=p2", &recordingSink{})
	if err != nil {
		t.Fatalf("BackfillPage: %v", err)
	}
	if api.seenPageToken != "https://graph/messages?skiptoken=p2" {
		t.Errorf("page token passed to the provider = %q, want the resume token", api.seenPageToken)
	}
	if res.NextToken != "" {
		t.Errorf("NextToken = %q, want \"\" (window exhausted)", res.NextToken)
	}
}

func TestBackfillPageStopsOnFetchFault(t *testing.T) {
	api := &fakeAPI{listIDs: []string{"m1"}, getErr: ErrUnreachable}
	c := pinnedConn(api)

	if _, err := c.BackfillPage(context.Background(), authBytes(t), time.Time{}, "", &recordingSink{}); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("a fetch fault should stop the page, got %v", err)
	}
}

func TestBackfillMalformedAuthRejected(t *testing.T) {
	c := pinnedConn(&fakeAPI{})
	if _, err := c.EstimateBackfill(context.Background(), connector.Auth("{broken"), time.Time{}); err == nil {
		t.Fatal("EstimateBackfill with malformed auth must fail")
	}
	if _, err := c.BackfillPage(context.Background(), connector.Auth("{broken"), time.Time{}, "", &recordingSink{}); err == nil {
		t.Fatal("BackfillPage with malformed auth must fail")
	}
}

// The Graph half of the T1 correspondence evidence (ADR-0072 §1). Only the
// backfill can supply it: the incremental delta reads the inbox folder alone,
// while the backfill walks /me/messages across the whole mailbox, Sent Items
// included. Attestation needs BOTH halves, so each fixture below withholds a
// different one and only the third carries both.
func TestBackfillAttestsOnlyMailFiledInSentItemsAndWrittenByTheOwner(t *testing.T) {
	api := &fakeAPI{
		listIDs: []string{"m-in", "m-forged", "m-out"},
		sentIDs: map[string]bool{"m-out": true},
		raws: map[string][]byte{
			// Neither half: a stranger's mail, filed in the inbox.
			"m-in": rawMsg("in@mail.example", "alice@acme.com"),
			// Authorship claimed, placement absent — what a spoofer sends: the
			// From header names the owner, yet Graph filed it in the inbox
			// because the owner never sent it.
			"m-forged": rawMsg("forged@mail.example", owner),
			// Both halves.
			"m-out": rawMsg("out@mail.example", owner),
		},
	}
	sink := &recordingSink{}
	if _, err := pinnedConn(api).BackfillPage(context.Background(), authBytes(t), time.Time{}, "", sink); err != nil {
		t.Fatalf("BackfillPage: %v", err)
	}
	if len(sink.recs) != 3 {
		t.Fatalf("sink received %d records, want 3", len(sink.recs))
	}
	attested := map[string]bool{}
	for _, rec := range sink.recs {
		attested[rec.NaturalKey.SourceID] = rec.Counterparty.SentByOwner()
	}
	if attested["in@mail.example"] {
		t.Error("an inbox-filed stranger's message attested the owner's authorship")
	}
	if attested["forged@mail.example"] {
		t.Error("a forged From:owner message attested on authorship alone — the folder must be load-bearing")
	}
	if !attested["out@mail.example"] {
		t.Error("a Sent-Items-filed message the owner wrote did not attest")
	}
}

// A page that cannot tell sent mail from received must capture nothing rather
// than stamp its whole window un-attested: the activity natural key would make
// that guess permanent, silently costing the mailbox its T1 evidence. The
// engine retries the page from its committed token, as with any provider fault.
func TestBackfillStopsWhenTheSentFolderCannotBeResolved(t *testing.T) {
	api := &fakeAPI{
		listIDs:       []string{"m-out"},
		sentIDs:       map[string]bool{"m-out": true},
		sentFolderErr: ErrUnreachable,
		raws:          map[string][]byte{"m-out": rawMsg("out@mail.example", owner)},
	}
	sink := &recordingSink{}
	if _, err := pinnedConn(api).BackfillPage(context.Background(), authBytes(t), time.Time{}, "", sink); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("BackfillPage = %v, want the page to stop on the unresolved folder", err)
	}
	if len(sink.recs) != 0 {
		t.Fatalf("%d records captured, want none — nothing may land with guessed provenance", len(sink.recs))
	}
}

// An oversized message is a deliberate per-message drop, and the backfill must
// step over it exactly as the incremental pull does. Failing the page instead
// would send the engine back to the same committed token, onto the same
// message, forever — one unreadable mail would wedge the whole backfill.
func TestBackfillSkipsAnUnreadableMessageAndKeepsGoing(t *testing.T) {
	api := &fakeAPI{
		listIDs: []string{"m-huge", "m-ok"},
		raws:    map[string][]byte{"m-ok": rawMsg("ok@mail.example", "alice@acme.com")},
		skipIDs: map[string]bool{"m-huge": true},
	}
	sink := &recordingSink{}
	res, err := pinnedConn(api).BackfillPage(context.Background(), authBytes(t), time.Time{}, "", sink)
	if err != nil {
		t.Fatalf("BackfillPage must not fail on a skippable message: %v", err)
	}
	if res.Captured != 1 || res.Skipped != 1 || res.Scanned != 2 {
		t.Fatalf("tally = %+v, want scanned=2 captured=1 skipped=1", res)
	}
	if len(sink.recs) != 1 {
		t.Fatalf("sink received %d records, want the readable one", len(sink.recs))
	}
}

// A history import reads the folders the standing sync reads and no others. A
// message in Junk Email is never downloaded, even one that looks like the
// owner's sent mail. It does not count toward the page's tally.
func TestBackfillNeverFetchesAMessageOutsideTheSyncedFolders(t *testing.T) {
	api := &fakeAPI{
		listIDs: []string{"m-in", "m-junk", "m-out"},
		sentIDs: map[string]bool{"m-out": true},
		junkIDs: map[string]bool{"m-junk": true},
		raws: map[string][]byte{
			"m-in":   rawMsg("in@mail.example", "alice@acme.com"),
			"m-junk": rawMsg("junk@mail.example", owner),
			"m-out":  rawMsg("out@mail.example", owner),
		},
	}
	sink := &recordingSink{}

	res, err := pinnedConn(api).BackfillPage(context.Background(), authBytes(t), time.Time{}, "", sink)
	if err != nil {
		t.Fatalf("BackfillPage: %v", err)
	}
	for _, id := range api.fetched {
		if id == "m-junk" {
			t.Fatal("the import downloaded a message filed in Junk Email")
		}
	}
	if len(sink.recs) != 2 || res.Scanned != 2 || res.Captured != 2 {
		t.Fatalf("records=%d tally=%+v, want the inbox and sent messages only", len(sink.recs), res)
	}
}

// The import fetches each message through the folder the listing found it in,
// so Graph can refuse one moved out since. The refusal skips that message.
func TestBackfillFetchesThroughTheListedFolderAndSkipsAMovedMessage(t *testing.T) {
	api := &fakeAPI{
		listIDs: []string{"m-moved", "m-out"},
		sentIDs: map[string]bool{"m-out": true},
		skipIDs: map[string]bool{"m-moved": true},
		raws:    map[string][]byte{"m-out": rawMsg("out@mail.example", owner)},
	}
	sink := &recordingSink{}

	res, err := pinnedConn(api).BackfillPage(context.Background(), authBytes(t), time.Time{}, "", sink)
	if err != nil {
		t.Fatalf("BackfillPage: %v", err)
	}
	if want := map[string]string{"m-moved": inboxFolderID, "m-out": sentFolderID}; !maps.Equal(api.fetchedVia, want) {
		t.Fatalf("fetched through folders %v, want each through its listed folder %v", api.fetchedVia, want)
	}
	if res.Skipped != 1 || res.Captured != 1 || len(sink.recs) != 1 {
		t.Fatalf("tally = %+v with %d records, want the moved message skipped", res, len(sink.recs))
	}
}

// pickySink refuses the records whose subject is listed, as a capture does for
// a row it cannot write.
type pickySink struct {
	recordingSink
	refuse string
}

func (s *pickySink) Upsert(ctx context.Context, rec connector.NormalizedRecord) (datasource.EntityRef, error) {
	if rec.Counterparty.Email == s.refuse {
		return datasource.EntityRef{}, errors.New("capture refused the message")
	}
	return s.recordingSink.Upsert(ctx, rec)
}

// One message the capture refuses is counted as failed and walked past, so the
// good messages around it are stored and the page commits.
func TestBackfillWalksPastAMessageTheCaptureRefuses(t *testing.T) {
	api := &fakeAPI{
		listIDs: []string{"m1", "m2", "m3"},
		raws: map[string][]byte{
			"m1": rawMsg("a@mail.example", "good@acme.com"),
			"m2": rawMsg("bad@mail.example", "bad@acme.com"),
			"m3": rawMsg("c@mail.example", "good@acme.com"),
		},
	}
	sink := &pickySink{refuse: "bad@acme.com"}
	res, err := pinnedConn(api).BackfillPage(context.Background(), authBytes(t), time.Time{}, "", sink)
	if err != nil {
		t.Fatalf("one refused message must not fail the page: %v", err)
	}
	if res.Scanned != 3 || res.Captured != 2 || res.Failed != 1 || res.Skipped != 0 {
		t.Fatalf("tally = %+v, want scanned=3 captured=2 failed=1", res)
	}
	if len(sink.recs) != 2 {
		t.Fatalf("sink stored %d records, want the 2 good ones", len(sink.recs))
	}
}

// A run of refusals is the database, not the messages, and ends the page.
func TestBackfillEndsThePageWhenEveryMessageIsRefused(t *testing.T) {
	api := &fakeAPI{listIDs: []string{"m1", "m2", "m3", "m4", "m5", "m6"}, raws: map[string][]byte{}}
	for _, id := range api.listIDs {
		api.raws[id] = rawMsg("bad@mail.example", "bad@acme.com")
	}
	sink := &pickySink{refuse: "bad@acme.com"}
	if _, err := pinnedConn(api).BackfillPage(context.Background(), authBytes(t), time.Time{}, "", sink); err == nil {
		t.Fatal("a run of refused messages should end the page")
	}
}

func TestBackfillReadsArchiveOnlyWhenTheInstallationAddsIt(t *testing.T) {
	newAPI := func() *fakeAPI {
		return &fakeAPI{
			listIDs:    []string{"m-in", "m-arch"},
			archiveIDs: map[string]bool{"m-arch": true},
			raws: map[string][]byte{
				"m-in":   rawMsg("in@mail.example", "alice@acme.com"),
				"m-arch": rawMsg("arch@mail.example", owner),
			},
		}
	}
	for _, tc := range []struct {
		name  string
		extra []string
		want  int
	}{{"default", nil, 1}, {"archive added", []string{FolderArchive}, 2}} {
		sink := &recordingSink{}
		res, err := pinnedConn(newAPI()).WithHistoryFolders(tc.extra).BackfillPage(context.Background(), authBytes(t), time.Time{}, "", sink)
		if err != nil {
			t.Fatalf("%s: BackfillPage: %v", tc.name, err)
		}
		if res.Scanned != tc.want || len(sink.recs) != tc.want {
			t.Errorf("%s: scanned %d, stored %d, want %d", tc.name, res.Scanned, len(sink.recs), tc.want)
		}
		for _, rec := range sink.recs {
			if rec.NaturalKey.SourceID == "arch@mail.example" && rec.Counterparty.SentByOwner() {
				t.Errorf("%s: archived mail must not attest the owner sent it", tc.name)
			}
		}
	}
}

func TestBackfillWithArchiveEnabledStillRunsOnAMailboxWithoutOne(t *testing.T) {
	api := &fakeAPI{
		listIDs:   []string{"m-in"},
		noArchive: true,
		estimate:  3,
		raws:      map[string][]byte{"m-in": rawMsg("in@mail.example", "alice@acme.com")},
	}
	conn := pinnedConn(api).WithHistoryFolders([]string{FolderArchive})
	if _, err := conn.EstimateBackfill(context.Background(), authBytes(t), time.Time{}); err != nil {
		t.Fatalf("EstimateBackfill: %v", err)
	}
	if want := []string{sentFolderID, inboxFolderID}; !slices.Equal(api.estimateFolders, want) {
		t.Fatalf("estimate counted %v, want only the folders that exist: %v", api.estimateFolders, want)
	}
	sink := &recordingSink{}
	res, err := conn.BackfillPage(context.Background(), authBytes(t), time.Time{}, "", sink)
	if err != nil || res.Scanned != 1 {
		t.Fatalf("BackfillPage = %+v, %v; want the inbox message walked without Archive", res, err)
	}
}

func TestEstimateCountsTheSameFoldersTheWalkReads(t *testing.T) {
	api := &fakeAPI{estimate: 5, archiveKids: archiveKids}
	conn := pinnedConn(api).WithHistoryFolders([]string{FolderArchive})
	if _, err := conn.EstimateBackfill(context.Background(), authBytes(t), time.Time{}); err != nil {
		t.Fatalf("EstimateBackfill: %v", err)
	}
	ids, err := conn.historyFolderIDs(context.Background(), "tok", "")
	if err != nil {
		t.Fatalf("historyFolderIDs: %v", err)
	}
	walked := slices.Sorted(maps.Keys(ids))
	counted := slices.Sorted(slices.Values(api.estimateFolders))
	if !slices.Equal(counted, walked) {
		t.Errorf("estimate counted %v but the walk reads %v", counted, walked)
	}
}

// archiveKids is what Archive holds, named below it as ListChildFolders names it.
var archiveKids = []connector.NamedContainer{{ID: archiveSubFolderID, Name: "Projects"}}

// A folder elsewhere may have a path that looks like it sits under Archive.
// It is not one of Archive's subfolders, so the preview counts none of its mail.
func TestArchiveSubfoldersAreFoundFromArchiveNotByName(t *testing.T) {
	api := &fakeAPI{archiveKids: archiveKids, folders: []connector.NamedContainer{
		{ID: archiveFolderID, Name: "Archive"}, {ID: "folder-look-alike", Name: "Archive/Look-alike"},
	}}
	if _, err := pinnedConn(api).WithHistoryFolders([]string{FolderArchive}).
		EstimateBackfill(context.Background(), authBytes(t), time.Time{}); err != nil {
		t.Fatalf("EstimateBackfill: %v", err)
	}
	if slices.Contains(api.estimateFolders, "folder-look-alike") {
		t.Errorf("counted %v, want only Archive's own subfolders", api.estimateFolders)
	}
}

// A listing of Archive's subfolders that stopped short leaves some uncounted,
// so the preview says its count is a floor.
func TestAShortArchiveListingMakesTheEstimateAFloor(t *testing.T) {
	for _, cut := range []bool{false, true} {
		api := &fakeAPI{archiveKids: archiveKids, archiveKidsCut: cut}
		got, err := pinnedConn(api).WithHistoryFolders([]string{FolderArchive}).
			EstimateBackfill(context.Background(), authBytes(t), time.Time{})
		if err != nil || got.Floor != cut {
			t.Errorf("listing cut %v: floor = %v, %v; want %v", cut, got.Floor, err, cut)
		}
	}
}

func TestEstimateNamesEveryFolderItCountedAndTheCountsAddUp(t *testing.T) {
	api := &fakeAPI{archiveKids: archiveKids, estimateByFolder: map[string]int{
		inboxFolderID: 5, sentFolderID: 2, archiveFolderID: 1, archiveSubFolderID: 3,
	}}
	got, err := pinnedConn(api).WithHistoryFolders([]string{FolderArchive}).
		EstimateBackfill(context.Background(), authBytes(t), time.Time{})
	if err != nil {
		t.Fatalf("EstimateBackfill: %v", err)
	}
	want := []connector.FolderCount{{Name: "Sent Items", Count: 2}, {Name: "Inbox", Count: 5}, {Name: "Archive", Count: 1}, {Name: "Archive/Projects", Count: 3}}
	if !slices.Equal(got.Folders, want) || got.Messages != 11 {
		t.Errorf("estimate = %d over %v, want 11 over %v", got.Messages, got.Folders, want)
	}
}

func TestBackfillReadsAnArchiveSubfolderOnlyWhenArchiveIsEnabled(t *testing.T) {
	for _, tc := range []struct {
		extra []string
		want  int
	}{{nil, 0}, {[]string{FolderArchive}, 1}} {
		api := &fakeAPI{
			listIDs: []string{"m-sub"}, subfolderIDs: map[string]bool{"m-sub": true}, archiveKids: archiveKids,
			raws: map[string][]byte{"m-sub": rawMsg("sub@mail.example", owner)},
		}
		res, err := pinnedConn(api).WithHistoryFolders(tc.extra).
			BackfillPage(context.Background(), authBytes(t), time.Time{}, "", &recordingSink{})
		if err != nil || res.Scanned != tc.want {
			t.Errorf("archive %v: scanned %d, %v; want %d", tc.extra, res.Scanned, err, tc.want)
		}
	}
}

// A truncated Archive listing stops the page instead of narrowing the import.
func TestBackfillPageRefusesATruncatedArchiveListing(t *testing.T) {
	api := &fakeAPI{archiveKids: archiveKids, archiveKidsCut: true}
	conn := pinnedConn(api).WithHistoryFolders([]string{FolderArchive})
	_, err := conn.BackfillPage(context.Background(), authBytes(t), time.Time{}, "", &recordingSink{})
	if !errors.Is(err, errFoldersIncomplete) {
		t.Fatalf("BackfillPage error = %v, want errFoldersIncomplete", err)
	}
}

// Pages of one import resolve Archive's subtree once.
func TestBackfillPagesResolveTheArchiveSubtreeOnce(t *testing.T) {
	api := &fakeAPI{archiveKids: archiveKids}
	conn := pinnedConn(api).WithHistoryFolders([]string{FolderArchive})
	for range 3 {
		if _, err := conn.historyFolderIDs(context.Background(), "tok", "owner"); err != nil {
			t.Fatalf("historyFolderIDs: %v", err)
		}
	}
	if api.childListings != 1 {
		t.Errorf("Archive's subfolders listed %d times, want 1", api.childListings)
	}
}
