// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package graph

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture/graphconn"
	"github.com/margince/margince/backend/internal/modules/capture/oauthflow"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/mcp"
)

// --- fakes ---------------------------------------------------------------

type fakeOAuth struct {
	refresh, access string
	granted         []string
	// rotated is what Microsoft hands back in place of the stored refresh
	// token; empty means it rotated nothing this round.
	rotated string
	// askedFor records the scopes the last refresh requested — a refresh must
	// ask for the grant's own, never the deployment's configured list.
	askedFor []string
}

func (f *fakeOAuth) AuthCodeURL(state, _ string) string { return "https://auth?state=" + state }
func (f *fakeOAuth) Exchange(context.Context, string, string) (oauthflow.TokenGrant, error) {
	return oauthflow.TokenGrant{RefreshToken: f.refresh, Scopes: f.granted}, nil
}
func (f *fakeOAuth) AccessToken(context.Context, string) (string, error) { return f.access, nil }

// Refresh records what the caller asked to refresh FOR, which is half the
// point of the seam: a refresh must ask for the grant's own scopes, never the
// deployment's configured list.
func (f *fakeOAuth) Refresh(_ context.Context, _ string, granted []string) (oauthflow.TokenRefresh, error) {
	f.askedFor = granted
	return oauthflow.TokenRefresh{AccessToken: f.access, Rotated: f.rotated}, nil
}

type fakeAPI struct {
	// mu guards what GetMIME records: a backfill page fetches concurrently.
	mu         sync.Mutex
	fetchedVia map[string]string
	email      string
	receivedAt map[string]time.Time
	// DeltaInit's canned INBOX round (the initial/bounded anchor).
	initIDs   []string
	initDelta string
	initAfter time.Time
	initCalls int
	// DeltaInit's canned SENT ITEMS round. Left zero by every test that is
	// about the inbox, which is how the sent folder anchors to nothing.
	sentInitIDs   []string
	sentInitDelta string
	sentInitCalls int
	sentInitAfter time.Time
	// The Recoverable Items Deletions half.
	deletionsIDs       []string
	deletionsLink      string
	deletionsErr       error
	deletionsCalls     []string // the link each round started from
	listedDeletions    []string
	listDeletionsErr   error
	listDeletionsCalls int
	whereIs            map[string]string // message id to the folder it is filed in
	lookupErrIDs       map[string]error
	lookedUp           []string
	copiesOf           map[string][]string // internetMessageId to the folders holding it
	findMessageErr     error
	searchedFor        []string
	// Delta's canned round (the incremental resume).
	folders    []connector.NamedContainer
	foldersErr error
	foldersCut bool
	// archiveKids is what ListChildFolders answers for Archive, cut or not.
	archiveKids    []connector.NamedContainer
	archiveKidsCut bool
	childListings  int
	deltaIDs       []string
	deltaLink      string
	deltaErr       error
	deltaCalls     int
	seenDelta      string

	getErr  error
	fetched []string // every id GetMIME was asked for, in order
	// fetchedFrom is the folder each fetch named, "" for mailbox-wide.
	fetchedFrom []string
	getErrIDs   map[string]error // a fault scoped to one message, so a test can fault one folder alone
	raws        map[string][]byte

	estimate         int
	estimateAfter    time.Time
	listIDs          []string
	sentIDs          map[string]bool   // listed ids Graph filed under Sent Items
	junkIDs          map[string]bool   // listed ids Graph filed under Junk Email
	archiveIDs       map[string]bool   // listed ids Graph filed under Archive
	estimateFolders  []string          // the folder ids the estimates were asked to count
	estimateByFolder map[string]int    // per-folder counts, keyed by folder id
	subfolderIDs     map[string]bool   // listed ids Graph filed under a subfolder of Archive
	historyTree      []FolderNode      // the mailbox's folders, parents before children
	historyCut       bool              // the folder walk stopped at its budget
	parentOf         map[string]string // folder id to its parent's id, for FolderParent
	knownFolders     map[string]bool   // opaque folder ids FolderID resolves to themselves
	folderOf         map[string]string // listed id to the opaque folder Graph filed it under
	noArchive        bool              // the mailbox never created an Archive folder
	skipIDs          map[string]bool   // ids GetMIME refuses as a per-message drop
	sentFolderErr    error
	archiveInitIDs   []string // what Archive's anchor round lists
	archiveInitCalls int

	// The subscription half's state: what a round was asked for, and what
	// Microsoft answered.
	subCalls    int
	renewCalls  int
	renewID     string
	renewResult Subscription
	renewErr    error
	// The read a renewal makes before extending. getSubURL left empty means the
	// subscription points wherever the round is asking about, which is the
	// "nothing has moved" case.
	getSubCalls int
	getSubID    string
	getSubURL   string
	getSubErr   error
	subURL      string
	subState    string
	subDeadline time.Time
	subResult   Subscription
	subErr      error

	// The outbound half's state.
	sendCalls     int
	sendErr       error
	sentMIME      [][]byte
	findCalls     int
	findErr       error
	seenFindID    string
	sentByID      map[string]string
	listNext      string
	listCalls     int
	seenPageToken string
	listedAfter   time.Time
	listedBefore  time.Time
}

func (f *fakeAPI) Profile(context.Context, string) (string, error) { return f.email, nil }

// The outbound half. sentByID is what Sent Items holds, keyed on the
// UNBRACKETED identity the caller asks about; sentRaw is the copy the read-back
// parses. sentMIME records what was submitted, so a test can assert that a
// retry which found a prior send transmitted NOTHING.
func (f *fakeAPI) SendMIME(_ context.Context, _ string, rfc822 []byte) error {
	f.sendCalls++
	if f.sendErr != nil {
		return f.sendErr
	}
	f.sentMIME = append(f.sentMIME, rfc822)
	return nil
}

func (f *fakeAPI) FindSentByMessageID(_ context.Context, _, id string) (string, bool, error) {
	f.findCalls++
	f.seenFindID = id
	if f.findErr != nil {
		return "", false, f.findErr
	}
	msgID, ok := f.sentByID[id]
	return msgID, ok, nil
}

// DeltaInit answers per folder, because the two are separate rounds with
// separate watermarks and a fake that conflated them would let the connector
// conflate them too.
func (f *fakeAPI) DeltaInit(ctx context.Context, _, folder string, after time.Time, _ *DeltaResume, visit PageVisitor) (string, error) {
	if folder == folderSent {
		f.sentInitCalls++
		f.sentInitAfter = after
		return f.sentInitDelta, visit(ctx, DeltaPage{Messages: f.messageRefs(f.sentInitIDs)})
	}
	if folder == FolderArchive {
		f.archiveInitCalls++
		return "https://graph/delta?token=archive-1", visit(ctx, DeltaPage{Messages: f.messageRefs(f.archiveInitIDs)})
	}
	f.initCalls++
	f.initAfter = after
	return f.initDelta, visit(ctx, DeltaPage{Messages: f.messageRefs(f.initIDs)})
}

func (f *fakeAPI) EnsureSubscription(
	_ context.Context, _, notificationURL, clientState string, deadline time.Time,
) (Subscription, error) {
	f.subCalls++
	f.subURL, f.subState, f.subDeadline = notificationURL, clientState, deadline
	if f.subErr != nil {
		return Subscription{}, f.subErr
	}
	if f.subResult.Expiration.IsZero() && f.subResult.ID == "" {
		// The default answer: Microsoft honored the deadline it was asked for.
		return Subscription{ID: "sub-1", Expiration: deadline}, nil
	}
	return f.subResult, nil
}

// RenewSubscription is the by-handle seam. It records the id it was given,
// because "did the renewal address the subscription it stored, or go looking
// for one" is the whole question this pair exists to answer.
func (f *fakeAPI) RenewSubscription(
	_ context.Context, _, id string, deadline time.Time,
) (Subscription, error) {
	f.renewCalls++
	f.renewID = id
	if f.renewErr != nil {
		return Subscription{}, f.renewErr
	}
	if f.renewResult.Expiration.IsZero() && f.renewResult.ID == "" {
		return Subscription{ID: id, Expiration: deadline}, nil
	}
	return f.renewResult, nil
}

// GetSubscription answers the read a renewal makes before extending. With no
// getURL set it reports the endpoint the caller is asking about, which is the
// "nothing has moved" case every renewal test but one is about.
func (f *fakeAPI) GetSubscription(_ context.Context, _, id string) (Subscription, error) {
	f.getSubCalls++
	f.getSubID = id
	// The real client refuses an id it cannot address and reports it as gone;
	// a fake that answered anyway would let a caller skip that refusal.
	if !isSubscriptionID(id) {
		return Subscription{}, ErrSubscriptionGone
	}
	if f.getSubErr != nil {
		return Subscription{}, f.getSubErr
	}
	url := f.getSubURL
	if url == "" {
		url = testNotifyURL
	}
	return Subscription{ID: id, NotificationURL: url}, nil
}

func (f *fakeAPI) Delta(ctx context.Context, _, deltaLink string, _ *DeltaResume, visit PageVisitor) (string, error) {
	f.deltaCalls++
	f.seenDelta = deltaLink
	if f.deltaErr != nil {
		return "", f.deltaErr
	}
	return f.deltaLink, visit(ctx, DeltaPage{Messages: f.messageRefs(f.deltaIDs)})
}

// DeletionsDelta answers the Recoverable Items Deletions round. With no
// deletionsLink set the fake closes every round on a fixed link.
func (f *fakeAPI) DeletionsDelta(ctx context.Context, _, deltaLink string, visit PageVisitor) (string, error) {
	f.deletionsCalls = append(f.deletionsCalls, deltaLink)
	// A 410 answers only a stored link, so the fresh round after it succeeds.
	if f.deletionsErr != nil && (deltaLink != "" || !errors.Is(f.deletionsErr, ErrDeltaGone)) {
		return "", f.deletionsErr
	}
	next := f.deletionsLink
	if next == "" {
		next = "https://graph/deletions?token=1"
	}
	return next, visit(ctx, DeltaPage{Messages: deletionRefs(f.deletionsIDs)})
}

func (f *fakeAPI) ListDeletions(context.Context, string) ([]MessageRef, error) {
	f.listDeletionsCalls++
	return deletionRefs(f.listedDeletions), f.listDeletionsErr
}

// deletionRefs gives each id the internetMessageId internetIDOf names.
func deletionRefs(ids []string) []MessageRef {
	messages := make([]MessageRef, len(ids))
	for i, id := range ids {
		messages[i] = MessageRef{ID: id, InternetMessageID: internetIDOf(id)}
	}
	return messages
}

func internetIDOf(id string) string { return "<" + id + "@mail.example>" }

// FindMessage answers from copiesOf: an identity it does not name is in no
// folder.
func (f *fakeAPI) FindMessage(_ context.Context, _, internetMessageID string) ([]string, error) {
	f.searchedFor = append(f.searchedFor, internetMessageID)
	if f.findMessageErr != nil {
		return nil, f.findMessageErr
	}
	return f.copiesOf[internetMessageID], nil
}

// MessageFolder answers from whereIs: an id it does not name is a 404.
func (f *fakeAPI) MessageFolder(_ context.Context, _, id string) (string, bool, error) {
	f.lookedUp = append(f.lookedUp, id)
	if err := f.lookupErrIDs[id]; err != nil {
		return "", false, err
	}
	folder, ok := f.whereIs[id]
	return folder, ok, nil
}

func (f *fakeAPI) GetMIME(_ context.Context, _, folder, id string) ([]byte, error) {
	f.mu.Lock()
	f.fetched = append(f.fetched, id)
	f.fetchedFrom = append(f.fetchedFrom, folder)
	if f.fetchedVia == nil {
		f.fetchedVia = map[string]string{}
	}
	f.fetchedVia[id] = folder
	f.mu.Unlock()
	if f.skipIDs[id] {
		return nil, fmt.Errorf("graph: message %s exceeds the size cap: %w", id, connector.ErrSkip)
	}
	if err := f.getErrIDs[id]; err != nil {
		return nil, err
	}
	if f.getErr != nil {
		return nil, f.getErr
	}
	return f.raws[id], nil
}

// CountAfter puts the whole canned estimate in the inbox unless a test splits
// it by folder id.
func (f *fakeAPI) CountAfter(_ context.Context, _ string, after time.Time, folder string) (int, error) {
	f.estimateAfter = after
	f.estimateFolders = append(f.estimateFolders, folder)
	if f.estimateByFolder != nil {
		return f.estimateByFolder[folder], nil
	}
	if folder == inboxFolderID {
		return f.estimate, nil
	}
	return 0, nil
}

func (f *fakeAPI) ListBetween(ctx context.Context, access string, after, before time.Time, pageToken string, size int) ([]MessageRef, string, error) {
	f.listedBefore = before
	return f.ListAfter(ctx, access, after, pageToken, size)
}

func (f *fakeAPI) ListAfter(_ context.Context, _ string, after time.Time, pageToken string, _ int) ([]MessageRef, string, error) {
	f.listCalls++
	f.listedAfter = after
	f.seenPageToken = pageToken
	msgs := make([]MessageRef, 0, len(f.listIDs))
	for _, id := range f.listIDs {
		folder := inboxFolderID
		switch {
		case f.folderOf[id] != "":
			folder = f.folderOf[id]
		case f.sentIDs[id]:
			folder = sentFolderID
		case f.junkIDs[id]:
			folder = junkFolderID
		case f.archiveIDs[id]:
			folder = archiveFolderID
		case f.subfolderIDs[id]:
			folder = archiveSubFolderID
		}
		msgs = append(msgs, MessageRef{ID: id, ParentFolderID: folder, ReceivedAt: f.receivedAt[id]})
	}
	return msgs, f.listNext, nil
}

// The stub mailbox's folder ids: a listed message carries one of them, and
// FolderID names the two the sync reads.
const (
	sentFolderID       = "folder-sent"
	inboxFolderID      = "folder-inbox"
	junkFolderID       = "folder-junk"
	archiveFolderID    = "folder-archive"
	archiveSubFolderID = "folder-archive-sub"
	// deletionsFolderID is Recoverable Items Deletions.
	deletionsFolderID = "folder-deletions"
)

func (f *fakeAPI) ListFolders(context.Context, string) ([]connector.NamedContainer, bool, error) {
	return f.folders, f.foldersCut, f.foldersErr
}

func (f *fakeAPI) ListHistoryFolders(context.Context, string) ([]FolderNode, bool, error) {
	return f.historyTree, f.historyCut, nil
}

func (f *fakeAPI) FolderParent(_ context.Context, _, id string) (string, error) {
	return f.parentOf[id], nil
}

func (f *fakeAPI) ListChildFolders(_ context.Context, _, parentID string) ([]connector.NamedContainer, bool, error) {
	if parentID != archiveFolderID {
		return nil, false, nil
	}
	f.childListings++
	return f.archiveKids, f.archiveKidsCut, nil
}

func (f *fakeAPI) FolderID(_ context.Context, _, wellKnown string) (string, error) {
	if f.knownFolders[wellKnown] {
		return wellKnown, nil
	}
	switch wellKnown {
	case "junkemail":
		return junkFolderID, nil
	case "deleteditems", "drafts":
		return "", errFolderAbsent
	case folderInbox:
		return inboxFolderID, nil
	case folderDeletions:
		return deletionsFolderID, nil
	case FolderArchive:
		if f.noArchive {
			return "", errFolderAbsent
		}
		return archiveFolderID, nil
	}
	if f.sentFolderErr != nil {
		return "", f.sentFolderErr
	}
	return sentFolderID, nil
}

type recordingSink struct{ recs []connector.NormalizedRecord }

func (s *recordingSink) Upsert(_ context.Context, rec connector.NormalizedRecord) (datasource.EntityRef, error) {
	s.recs = append(s.recs, rec)
	return datasource.EntityRef{}, nil
}

// sentMsg is a message the OWNER wrote: it is the From line, not the folder,
// that decides who the counterparty is once the folder has attested authorship.
func sentMsg(msgID, to string) []byte {
	return []byte(strings.Join([]string{
		"From: " + owner,
		"To: " + to,
		"Subject: hi",
		"Date: Wed, 04 Jun 2026 08:00:00 +0000",
		"Message-ID: <" + msgID + ">",
		"Content-Type: text/plain; charset=utf-8",
		"",
		"hello there",
		"",
	}, "\r\n"))
}

func rawMsg(msgID, from string) []byte {
	return []byte(strings.Join([]string{
		"From: " + from,
		"To: " + owner,
		"Subject: hi",
		"Date: Wed, 04 Jun 2026 08:00:00 +0000",
		"Message-ID: <" + msgID + ">",
		"Content-Type: text/plain; charset=utf-8",
		"",
		"hello there",
		"",
	}, "\r\n"))
}

const owner = "rep@myco.com"

func testCursor(t *testing.T, state cursorState) connector.Cursor {
	t.Helper()
	cursor, err := marshalCursor(state)
	if err != nil {
		t.Fatal(err)
	}
	return cursor
}

func authBytes(t *testing.T) connector.Auth {
	t.Helper()
	// A map (not the authState struct) so the marshal carries no secret-named
	// struct field — same JSON the connector unmarshals, without tripping the
	// marshaled-secret lint on a test fixture.
	b, err := json.Marshal(map[string]any{"refresh_token": "refresh-1", "owner_email": owner, "scopes": []string{"read"}})
	if err != nil {
		t.Fatalf("marshal auth: %v", err)
	}
	return b
}

// pinned is the deterministic clock the anchor-window assertions use.
var pinned = time.Date(2026, 7, 18, 12, 0, 0, 0, time.UTC)

func pinnedConn(api *fakeAPI) *Connector {
	c := New(&fakeOAuth{access: "access-1"}, api)
	c.now = func() time.Time { return pinned }
	return c
}

// --- tests ---------------------------------------------------------------

func TestDescriptorIsAutoExecuteReadOnly(t *testing.T) {
	d := New(&fakeOAuth{}, &fakeAPI{}).Descriptor()
	if d.Name != "graph" {
		t.Errorf("Name = %q, want graph", d.Name)
	}
	if d.RiskTier != mcp.TierAutoExecute {
		t.Errorf("RiskTier = %v, want auto_execute (read-only capture)", d.RiskTier)
	}
	if len(d.Scopes) != 1 || d.Scopes[0] != principal.ScopeRead {
		t.Errorf("Scopes = %v, want [read]", d.Scopes)
	}
	if len(d.Produces) != 1 || d.Produces[0] != datasource.EntityActivity {
		t.Errorf("Produces = %v, want [activity]", d.Produces)
	}
}

func TestAuthenticateBindsRefreshTokenAndOwner(t *testing.T) {
	c := New(&fakeOAuth{refresh: "refresh-1", access: "access-1"}, &fakeAPI{email: owner})
	req, err := AuthRequestFrom("the-code", "https://app/callback")
	if err != nil {
		t.Fatalf("AuthRequestFrom: %v", err)
	}
	auth, err := c.Authenticate(context.Background(), req)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	var st graphconn.AuthState
	if err := json.Unmarshal(auth, &st); err != nil {
		t.Fatalf("auth is not authState json: %v", err)
	}
	if st.RefreshToken != "refresh-1" || st.Owner != owner {
		t.Errorf("authState = %+v, want refresh-1 / %s", st, owner)
	}
}

func TestAuthenticateRequiresCode(t *testing.T) {
	c := New(&fakeOAuth{}, &fakeAPI{})
	req, err := AuthRequestFrom("", "https://app/callback")
	if err != nil {
		t.Fatalf("AuthRequestFrom: %v", err)
	}
	if _, err := c.Authenticate(context.Background(), req); !errors.Is(err, ErrAuthRejected) {
		t.Fatalf("Authenticate without a code = %v, want ErrAuthRejected", err)
	}
}

func TestSyncInitialAnchorIsBoundedAndCaptures(t *testing.T) {
	api := &fakeAPI{
		email:     owner,
		initIDs:   []string{"m1", "m2"},
		initDelta: "https://graph/delta?token=d1",
		raws: map[string][]byte{
			"m1": rawMsg("m1@mail.example", "alice@acme.com"),
			"m2": rawMsg("m2@mail.example", "bob@acme.com"),
		},
	}
	c := pinnedConn(api)
	sink := &recordingSink{}

	cur, err := c.Sync(context.Background(), authBytes(t), nil, sink)
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if len(sink.recs) != 2 {
		t.Fatalf("captured %d records, want 2", len(sink.recs))
	}
	if sink.recs[0].Source != "graph:m1@mail.example" {
		t.Errorf("Source = %q, want graph:m1@mail.example", sink.recs[0].Source)
	}
	if got := sink.recs[0].ProviderMessageID; got != "m1" {
		t.Errorf("provider message id = %q", got)
	}
	if sink.recs[0].CapturedBy != "connector:graph" {
		t.Errorf("CapturedBy = %q, want connector:graph", sink.recs[0].CapturedBy)
	}
	if cs, _ := parseCursor(cur); cs.DeltaLink != "https://graph/delta?token=d1" {
		t.Errorf("cursor deltaLink = %q, want the DeltaInit link", cs.DeltaLink)
	}
	if want := pinned.Add(-anchorWindow); !api.initAfter.Equal(want) {
		t.Errorf("initial delta bound = %v, want %v (now - anchorWindow)", api.initAfter, want)
	}
	if api.deltaCalls != 0 {
		t.Errorf("initial anchor must not resume a delta, got %d Delta calls", api.deltaCalls)
	}
}

func TestSyncIncrementalResumesDeltaAndAdvancesCursor(t *testing.T) {
	api := &fakeAPI{
		email:     owner,
		deltaIDs:  []string{"m3"},
		deltaLink: "https://graph/delta?token=d2",
		raws:      map[string][]byte{"m3": rawMsg("m3@mail.example", "carol@acme.com")},
	}
	c := pinnedConn(api)
	sink := &recordingSink{}

	prior, _ := json.Marshal(cursorState{DeltaLink: "https://graph/delta?token=d1", Email: owner})
	cur, err := c.Sync(context.Background(), authBytes(t), prior, sink)
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if len(sink.recs) != 1 || sink.recs[0].NaturalKey.SourceID != "m3@mail.example" {
		t.Fatalf("want 1 record m3, got %+v", sink.recs)
	}
	if api.deltaCalls != 1 || api.initCalls != 0 {
		t.Errorf("incremental path should resume delta once, never re-anchor; got delta=%d init=%d", api.deltaCalls, api.initCalls)
	}
	if api.seenDelta != "https://graph/delta?token=d1" {
		t.Errorf("resumed deltaLink = %q, want the stored one", api.seenDelta)
	}
	if cs, _ := parseCursor(cur); cs.DeltaLink != "https://graph/delta?token=d2" {
		t.Errorf("cursor = %q, want advanced to token=d2", cs.DeltaLink)
	}
}

func TestSyncDeltaGoneReAnchorsBounded(t *testing.T) {
	api := &fakeAPI{
		email:     owner,
		deltaErr:  ErrDeltaGone,
		initIDs:   []string{"m1"},
		initDelta: "https://graph/delta?token=fresh",
		raws:      map[string][]byte{"m1": rawMsg("m1@mail.example", "alice@acme.com")},
	}
	c := pinnedConn(api)
	sink := &recordingSink{}

	prior, _ := json.Marshal(cursorState{DeltaLink: "https://graph/delta?token=stale", Email: owner})
	cur, err := c.Sync(context.Background(), authBytes(t), prior, sink)
	if err != nil {
		t.Fatalf("a gone deltaLink must not fail Sync: %v", err)
	}
	if len(sink.recs) != 1 {
		t.Fatalf("re-anchor should capture the bounded window, captured %d want 1", len(sink.recs))
	}
	if api.initCalls != 1 {
		t.Errorf("re-anchor should call DeltaInit once, got %d", api.initCalls)
	}
	if want := pinned.Add(-anchorWindow); !api.initAfter.Equal(want) {
		t.Errorf("re-anchor bound = %v, want %v (now - anchorWindow)", api.initAfter, want)
	}
	if cs, _ := parseCursor(cur); cs.DeltaLink != "https://graph/delta?token=fresh" {
		t.Errorf("cursor should re-anchor at the fresh deltaLink, got %q", cs.DeltaLink)
	}
}

func TestSyncOtherDeltaErrorPropagates(t *testing.T) {
	api := &fakeAPI{email: owner, deltaErr: ErrUnreachable}
	c := pinnedConn(api)
	prior, _ := json.Marshal(cursorState{DeltaLink: "https://graph/delta?token=d1", Email: owner})
	if _, err := c.Sync(context.Background(), authBytes(t), prior, &recordingSink{}); !errors.Is(err, ErrUnreachable) {
		t.Fatalf("a non-gone delta fault should propagate, got %v", err)
	}
	if api.initCalls != 0 {
		t.Errorf("an unreachable provider must not trigger a re-anchor, got %d DeltaInit calls", api.initCalls)
	}
}

func TestSyncUnreadableCursorStopsWithoutReAnchor(t *testing.T) {
	api := &fakeAPI{email: owner}
	c := pinnedConn(api)
	if _, err := c.Sync(context.Background(), authBytes(t), connector.Cursor("{not json"), &recordingSink{}); err == nil {
		t.Fatal("a corrupt stored cursor must fail Sync, not silently re-anchor")
	}
	if api.initCalls != 0 || api.deltaCalls != 0 {
		t.Errorf("a corrupt cursor must stop before any provider pull (init=%d delta=%d)", api.initCalls, api.deltaCalls)
	}
}

func TestSyncEmptyDeltaKeepsPriorWatermark(t *testing.T) {
	// Provider closes the round with no new link (defensive: Graph always
	// sends one, but the watermark must never regress to empty).
	api := &fakeAPI{email: owner, deltaIDs: nil, deltaLink: ""}
	c := pinnedConn(api)
	prior, _ := json.Marshal(cursorState{DeltaLink: "https://graph/delta?token=d1", Email: owner})
	cur, err := c.Sync(context.Background(), authBytes(t), prior, &recordingSink{})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if cs, _ := parseCursor(cur); cs.DeltaLink != "https://graph/delta?token=d1" {
		t.Errorf("cursor = %q, want the prior watermark kept", cs.DeltaLink)
	}
}

func TestCursorCarriesMailboxEmail(t *testing.T) {
	api := &fakeAPI{email: owner, initDelta: "https://graph/delta?token=d1"}
	c := pinnedConn(api)
	cur, err := c.Sync(context.Background(), authBytes(t), nil, &recordingSink{})
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	var cs cursorState
	if err := json.Unmarshal(cur, &cs); err != nil {
		t.Fatalf("cursor is not cursorState json: %v", err)
	}
	if cs.Email != owner {
		t.Errorf("cursor email = %q, want %q (the mailbox the watermark belongs to)", cs.Email, owner)
	}
}

func TestNormalizeSkipsAutomatedMail(t *testing.T) {
	c := New(&fakeOAuth{}, &fakeAPI{})
	c.owner = owner
	auto := []byte(strings.Join([]string{
		"From: system@acme.com", "To: " + owner, "Subject: OOO",
		"Auto-Submitted: auto-replied", "Message-ID: <ooo@acme.com>",
		"Content-Type: text/plain", "", "away", "",
	}, "\r\n"))
	if _, err := c.Normalize(context.Background(), auto); !errors.Is(err, connector.ErrSkip) {
		t.Fatalf("want ErrSkip for auto-submitted mail, got %v", err)
	}

	recs, err := c.Normalize(context.Background(), rawMsg("keep@acme.com", "dave@acme.com"))
	if err != nil {
		t.Fatalf("Normalize a normal message: %v", err)
	}
	if len(recs) != 1 || recs[0].Source != "graph:keep@acme.com" {
		t.Fatalf("want 1 record graph:keep@acme.com, got %+v", recs)
	}
}

// A connection is named by the mailbox it authorized, so a human with two of
// them can tell which is which. It is read out of the bundle the connect
// already produced — no vault round-trip and no network — and a bundle that
// names no mailbox is a blank line in the UI, not a lost connection.
func TestAccountLabelNamesTheAuthorizedMailbox(t *testing.T) {
	c := New(&fakeOAuth{refresh: "refresh-1", access: "access-1"}, &fakeAPI{email: owner})
	req, err := AuthRequestFrom("the-code", "https://app/callback")
	if err != nil {
		t.Fatalf("AuthRequestFrom: %v", err)
	}
	auth, err := c.Authenticate(context.Background(), req)
	if err != nil {
		t.Fatalf("Authenticate: %v", err)
	}
	label, err := c.AccountLabel(auth)
	if err != nil {
		t.Fatalf("AccountLabel: %v", err)
	}
	if label != owner {
		t.Errorf("AccountLabel = %q, want %q", label, owner)
	}
}

func TestAccountLabelOfAnOwnerlessBundleIsAbsentNotAnError(t *testing.T) {
	c := New(&fakeOAuth{}, &fakeAPI{})
	bundle, err := json.Marshal(graphconn.AuthState{RefreshToken: "r"})
	if err != nil {
		t.Fatal(err)
	}
	label, err := c.AccountLabel(bundle)
	if err != nil {
		t.Fatalf("AccountLabel of an ownerless bundle: %v, want no error", err)
	}
	if label != "" {
		t.Errorf("AccountLabel = %q, want empty", label)
	}
}

// What the owner SENT is half the correspondence, and it is the half that
// attests the counterparty: ADR-0072 §1 makes an outbound activity to an
// address the evidence that address is corresponded with. An Outlook mailbox
// that walked its inbox alone told a different story from the same mailbox's
// own backfill, which has always read Sent Items.
func TestSyncCapturesSentItemsAndAttestsTheOwnersAuthorship(t *testing.T) {
	api := &fakeAPI{
		email:         owner,
		initIDs:       []string{"m1"},
		initDelta:     "https://graph/delta?token=inbox-1",
		sentInitIDs:   []string{"s1"},
		sentInitDelta: "https://graph/delta?token=sent-1",
		raws: map[string][]byte{
			"m1": rawMsg("m1@mail.example", "alice@acme.com"),
			"s1": sentMsg("s1@mail.example", "buyer@acme.com"),
		},
	}
	c := pinnedConn(api)
	sink := &recordingSink{}

	cur, err := c.Sync(context.Background(), authBytes(t), nil, sink)
	if err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if len(sink.recs) != 2 {
		t.Fatalf("captured %d records, want the inbox message and the sent one", len(sink.recs))
	}
	// Keyed by source, not by position: which record is which is the question,
	// and the ORDER is pinned on its own below where the reason for it lives.
	bySource := map[string]connector.NormalizedRecord{}
	for _, r := range sink.recs {
		bySource[r.Source] = r
	}
	if bySource["graph:m1@mail.example"].Counterparty.SentByOwner() {
		t.Error("an inbox message was attested as sent by the owner")
	}
	sent := bySource["graph:s1@mail.example"]
	if !sent.Counterparty.SentByOwner() {
		t.Error("a Sent Items message landed unattested — the T1 evidence its folder proves is lost")
	}
	if sent.Counterparty.Email != "buyer@acme.com" {
		t.Errorf("counterparty of the sent message = %q, want its addressee", sent.Counterparty.Email)
	}

	// Two folders, two watermarks. One shared link would make each round
	// resume the other's folder.
	cs, err := parseCursor(cur)
	if err != nil {
		t.Fatalf("parseCursor: %v", err)
	}
	if cs.DeltaLink != "https://graph/delta?token=inbox-1" || cs.SentDeltaLink != "https://graph/delta?token=sent-1" {
		t.Errorf("cursor = %+v, want each folder's own link", cs)
	}
}

// A mailbox connected before the sent folder was followed carries an inbox link
// and no sent one. It must anchor the sent side — bounded by the same window a
// fresh connection gets — rather than re-anchoring the inbox it already has.
func TestSyncAnchorsTheSentFolderOnAMailboxThatPredatesIt(t *testing.T) {
	api := &fakeAPI{
		email:         owner,
		deltaIDs:      []string{"m3"},
		deltaLink:     "https://graph/delta?token=inbox-2",
		sentInitIDs:   []string{"s1"},
		sentInitDelta: "https://graph/delta?token=sent-1",
		raws: map[string][]byte{
			"m3": rawMsg("m3@mail.example", "alice@acme.com"),
			"s1": sentMsg("s1@mail.example", "buyer@acme.com"),
		},
	}
	c := pinnedConn(api)
	sink := &recordingSink{}

	prior := testCursor(t, cursorState{DeltaLink: "https://graph/delta?token=inbox-1", Email: owner})
	if _, err := c.Sync(context.Background(), authBytes(t), prior, sink); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if api.initCalls != 0 {
		t.Errorf("the inbox re-anchored %d time(s); its watermark was still good", api.initCalls)
	}
	if api.sentInitCalls != 1 {
		t.Errorf("the sent folder anchored %d time(s), want exactly one", api.sentInitCalls)
	}
	// BOUNDED by the same window a fresh connection gets, which is the whole
	// claim: an unbounded anchor would walk the mailbox's entire sent history on
	// the first cycle after an upgrade.
	if want := pinned.Add(-anchorWindow); !api.sentInitAfter.Equal(want) {
		t.Errorf("sent anchor bound = %v, want %v (now - anchorWindow)", api.sentInitAfter, want)
	}
	if len(sink.recs) != 2 {
		t.Fatalf("captured %d records, want the resumed inbox message and the anchored sent one", len(sink.recs))
	}
}

// A fetch fault anywhere in the round stores NO watermark — neither folder's.
// One cursor is returned, and only after both folders are through, so a round
// that lost either half leaves the next cycle re-reading the same window rather
// than advancing past it.
func TestSyncStoresNoWatermarkWhenTheSentFolderFails(t *testing.T) {
	api := &fakeAPI{
		email:       owner,
		initIDs:     []string{"m1"},
		initDelta:   "https://graph/delta?token=inbox-1",
		sentInitIDs: []string{"s1"},
		getErrIDs:   map[string]error{"s1": ErrUnreachable},
		raws:        map[string][]byte{"m1": rawMsg("m1@mail.example", "alice@acme.com")},
	}
	c := pinnedConn(api)

	cur, err := c.Sync(context.Background(), authBytes(t), nil, &recordingSink{})
	if !errors.Is(err, ErrUnreachable) {
		t.Fatalf("Sync = %v, want the fetch fault to stop the round", err)
	}
	if cur != nil {
		t.Errorf("cursor = %s, want none — a stored watermark would skip the window that failed", cur)
	}
}

// One RFC822 message can sit in BOTH folders — a message the owner sent to a
// list they are on, or to themselves. The Sink is idempotent on the natural key,
// so whichever pass reaches it first is the one whose attestation sticks and the
// second is a no-op: reading the inbox first left exactly those messages
// permanently unattested, which is the evidence this connector exists to collect.
func TestAMessageInBothFoldersIsAttestedByTheSentPass(t *testing.T) {
	const both = "both@mail.example"
	api := &fakeAPI{
		email:         owner,
		initIDs:       []string{"dup"},
		initDelta:     "https://graph/delta?token=inbox-1",
		sentInitIDs:   []string{"dup"},
		sentInitDelta: "https://graph/delta?token=sent-1",
		raws:          map[string][]byte{"dup": sentMsg(both, "list@acme.com")},
	}
	c := pinnedConn(api)
	sink := &recordingSink{}

	if _, err := c.Sync(context.Background(), authBytes(t), nil, sink); err != nil {
		t.Fatalf("Sync: %v", err)
	}
	if len(sink.recs) == 0 {
		t.Fatal("the message reached the sink from neither folder")
	}
	// The FIRST write is the one that decides, because the natural key makes
	// every later one a no-op.
	if !sink.recs[0].Counterparty.SentByOwner() {
		t.Error("the first write of a message present in both folders carried no attestation; the Sent Items pass ran second and was swallowed by the natural key")
	}
}

// The removal reporter's branches, which the Sync-level tests reach only on
// their happy path.
//
// This is gmail's reportRemovals, and the
// two are deliberately NOT shared: a connector package here owns its whole
// conversation with one provider and imports no sibling connector, which leaves
// the connector port to host a shared helper — the seam every provider
// implements, not a place for one caller's loop. Both copies are eight lines
// over an optional interface, and growing the port for them would be the larger
// coupling. The duty they share is asserted on both sides instead, here and in
// gmail's TestAFailedRemovalDoesNotStopTheOnesBehindIt.
type graphRemovalSink struct {
	recordingSink
	removed []connector.NaturalKey
	err     error
}

func (s *graphRemovalSink) RemoveMessage(_ context.Context, key connector.NaturalKey) error {
	s.removed = append(s.removed, key)
	return s.err
}

// Every removal is attempted, and any failure is returned to the sync.
func TestAFailedRemovalDoesNotStopTheGraphRemovalsBehindIt(t *testing.T) {
	sink := &graphRemovalSink{err: errors.New("the copy is held by a legal duty")}

	if err := reportRemovals(context.Background(), sink, []string{"a", "b", "c"}); err == nil {
		t.Fatal("removal failures were lost")
	}

	if len(sink.removed) != 3 {
		t.Fatalf("reached %d removals, want all 3 — one failure stopped the rest", len(sink.removed))
	}
}

// A Sink that takes no removals is not a fault: connector.MessageRemover is
// optional, so a fixture implementing only Upsert behaves as this connector did
// before it learned about tombstones.
func TestAGraphSinkThatTakesNoRemovalsIsNotAFailure(t *testing.T) {
	plain := &recordingSink{}

	if err := reportRemovals(context.Background(), plain, []string{"gone"}); err != nil {
		t.Fatal(err)
	}

	if len(plain.recs) != 0 {
		t.Errorf("a removal reached Upsert: %+v", plain.recs)
	}
}

// Nothing removed asks the seam nothing, even of a sink that could take it.
func TestAnEmptyGraphRemovalListAsksTheSinkNothing(t *testing.T) {
	sink := &graphRemovalSink{}

	if err := reportRemovals(context.Background(), sink, nil); err != nil {
		t.Fatal(err)
	}

	if len(sink.removed) != 0 {
		t.Errorf("an empty list reached the sink: %+v", sink.removed)
	}
}

// Each removal names this connector's own source system, not the caller's — a
// key naming the wrong provider would select another connector's message.
func TestEachGraphRemovalNamesThisConnectorsSourceSystem(t *testing.T) {
	sink := &graphRemovalSink{}

	if err := reportRemovals(context.Background(), sink, []string{"AAMkAGI2"}); err != nil {
		t.Fatal(err)
	}

	if len(sink.removed) != 1 {
		t.Fatalf("want one removal, got %+v", sink.removed)
	}
	if got := sink.removed[0]; got.SourceSystem != connectorName || got.SourceID != "AAMkAGI2" {
		t.Errorf("removal named %+v, want this connector's system and Graph's id", got)
	}
}

func (f *fakeAPI) messageRefs(ids []string) []MessageRef {
	messages := make([]MessageRef, len(ids))
	for i, id := range ids {
		messages[i] = MessageRef{ID: id, ReceivedAt: f.receivedAt[id]}
	}
	return messages
}
