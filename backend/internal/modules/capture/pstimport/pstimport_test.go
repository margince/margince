// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstimport_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture/pstimport"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

type fakeReader struct {
	folders []pstimport.Folder
	mail    map[uint64][]pstimport.Message
}

func (f *fakeReader) Folders() ([]pstimport.Folder, error) { return f.folders, nil }

func (f *fakeReader) Walk(ctx context.Context, ids []uint64, fn func(pstimport.Message) error) error {
	for _, id := range ids {
		for _, m := range f.mail[id] {
			if err := fn(m); err != nil {
				return err
			}
		}
	}
	return nil
}

type fakeSink struct {
	keys []string
	sent []bool
	fail map[string]error
}

func (s *fakeSink) Upsert(_ context.Context, rec connector.NormalizedRecord) (datasource.EntityRef, error) {
	if err := s.fail[rec.NaturalKey.SourceID]; err != nil {
		return datasource.EntityRef{}, err
	}
	s.keys = append(s.keys, rec.NaturalKey.SourceID)
	s.sent = append(s.sent, rec.Counterparty.SentByOwner())
	return datasource.EntityRef{}, nil
}

func mime(id, folderPath string) pstimport.Message {
	raw := fmt.Sprintf("From: Ann <ann@customer.example>\r\nTo: Me <me@own.example>\r\nSubject: hello %s\r\n"+
		"Message-ID: <%s@customer.example>\r\nDate: Mon, 02 Jan 2023 15:04:05 +0000\r\n\r\nbody of %s\r\n", id, id, id)
	return pstimport.Message{FolderPath: folderPath, ReceivedAt: time.Unix(1672671845, 0), MIME: []byte(raw)}
}

// file holds an inbox of n messages and a sent folder of one.
func file(n int) (*fakeReader, []pstimport.Folder) {
	inbox := pstimport.Folder{ID: 1, Path: "Top/Inbox", Messages: n}
	sent := pstimport.Folder{ID: 2, Path: "Top/Verschickt", Messages: 1, Special: pstimport.Sent}
	r := &fakeReader{folders: []pstimport.Folder{sent, inbox}, mail: map[uint64][]pstimport.Message{}}
	for i := range n {
		r.mail[1] = append(r.mail[1], mime(fmt.Sprintf("in%d", i), inbox.Path))
	}
	r.mail[2] = []pstimport.Message{mime("out0", sent.Path)}
	return r, pstimport.Plan(r.folders, nil)
}

var mb = pstimport.Mailbox{Provider: "graph", Owner: "me@own.example"}

func TestAPageStopsAtItsSizeAndTheNextOneResumesFromTheToken(t *testing.T) {
	r, plan := file(pstimport.PageSize + 5)
	sink := &fakeSink{}
	first, err := pstimport.Page(t.Context(), r, plan, mb, "", sink)
	noErr(t, err)
	eq(t, pstimport.PageSize, first.Scanned)
	eq(t, "0.100", first.NextToken)

	second, err := pstimport.Page(t.Context(), r, plan, mb, first.NextToken, sink)
	noErr(t, err)
	eq(t, 6, second.Scanned, "the rest of the inbox and the sent folder")
	eq(t, "", second.NextToken)
	eq(t, pstimport.PageSize+6, len(sink.keys))
	seen := map[string]bool{}
	for _, k := range sink.keys {
		isTrue(t, !seen[k], "no message is sent twice across pages")
		seen[k] = true
	}
}

func TestAFolderEndingExactlyOnAPageBoundaryMovesTheTokenOn(t *testing.T) {
	r, plan := file(pstimport.PageSize)
	res, err := pstimport.Page(t.Context(), r, plan, mb, "", &fakeSink{})
	noErr(t, err)
	eq(t, "1.0", res.NextToken)
}

func TestAMessageTheSinkRefusesIsASkipAndAWriteFaultNamesTheMessage(t *testing.T) {
	r, plan := file(2)
	sink := &fakeSink{fail: map[string]error{"in0@customer.example": connector.ErrSkip}}
	res, err := pstimport.Page(t.Context(), r, plan, mb, "", sink)
	noErr(t, err)
	eq(t, 1, res.Skipped)
	eq(t, 2, res.Captured)

	sink = &fakeSink{fail: map[string]error{"in1@customer.example": errors.New("database down")}}
	_, err = pstimport.Page(t.Context(), r, plan, mb, "", sink)
	fault, ok := errors.AsType[*connector.MessageFaultError](err)
	isTrue(t, ok)
	eq(t, "0.2", fault.ID)

	skipped := connector.WithBackfillSkip(t.Context(), "0.2")
	res, err = pstimport.Page(skipped, r, plan, mb, "", sink)
	noErr(t, err)
	eq(t, 1, res.Failed, "a message that failed its strikes is walked past")
}

func TestAnUnreadableMessageIsASkipNotAFault(t *testing.T) {
	r, plan := file(1)
	r.mail[1][0].MIME = nil
	res, err := pstimport.Page(t.Context(), r, plan, mb, "", &fakeSink{})
	noErr(t, err)
	eq(t, 1, res.Skipped)
}

type progressRec struct{ scanned, captured, skipped int }

func (p *progressRec) Observed(_ context.Context, scanned, captured, skipped int) {
	p.scanned, p.captured, p.skipped = scanned, captured, skipped
}

func TestADamagedMessageIsCountedAsFailedAndTheRestStillRead(t *testing.T) {
	r, plan := file(2)
	r.mail[1][0] = pstimport.Message{FolderPath: "Top/Inbox", Damaged: errors.New("bad node")}
	rec := &progressRec{}
	ctx := connector.WithBackfillProgress(t.Context(), rec)
	res, err := pstimport.Page(ctx, r, plan, mb, "", &fakeSink{})
	noErr(t, err)
	// The live tally keeps scanned - captured = skipped, failures included.
	eq(t, rec.scanned-rec.captured, rec.skipped)
	eq(t, 3, res.Scanned)
	eq(t, 1, res.Failed)
	eq(t, 2, res.Captured)
	eq(t, res.Scanned-res.Captured, res.Skipped+res.Failed)
}

func TestAForeignTokenFailsTheRun(t *testing.T) {
	r, plan := file(1)
	_, err := pstimport.Page(t.Context(), r, plan, mb, "garbage", &fakeSink{})
	errIs(t, err, pstimport.ErrBadToken)
	for _, bad := range []string{"1", "a.b", "-1.0", "1.-2"} {
		_, err := pstimport.ParseToken(bad)
		errIs(t, err, pstimport.ErrBadToken, bad)
	}
}

func TestTheDefaultSelectionLeavesOutDiscardedMailAndEmptyFolders(t *testing.T) {
	all := []pstimport.Folder{
		{ID: 1, Path: "Top/Inbox", Messages: 3},
		{ID: 2, Path: "Top/Gelöschte Elemente", Messages: 9, Special: pstimport.Deleted},
		{ID: 3, Path: "Top/Junk-E-Mail", Messages: 1, Special: pstimport.Junk},
		{ID: 4, Path: "Top/Drafts", Messages: 0},
		{ID: 5, Path: "Top/Archive/2019", Messages: 4},
	}
	plan := pstimport.Plan(all, nil)
	eq(t, []uint64{5, 1}, []uint64{plan[0].ID, plan[1].ID}, "ordered by path")
	eq(t, 2, len(plan))
	eq(t, 7, pstimport.Total(plan))

	chosen := pstimport.Plan(all, []uint64{2})
	eq(t, 1, len(chosen), "a chosen folder is read even where the default would not")
	eq(t, []uint64{99, 4}, pstimport.Unknown(all, []uint64{99, 4, 1}))
}

// seekingReader counts the messages it hands out, so a test can see what a
// resumed page cost.
type seekingReader struct {
	*fakeReader
	delivered int
	// refuseAt is the row whose decoding fails, as an oversized message does.
	refuseAt int
}

func (s *seekingReader) Walk(ctx context.Context, ids []uint64, fn func(pstimport.Message) error) error {
	return s.fakeReader.Walk(ctx, ids, func(m pstimport.Message) error { s.delivered++; return fn(m) })
}

func (s *seekingReader) WalkFrom(ctx context.Context, id uint64, skip, limit int, fn func(pstimport.Message) error) error {
	for i, m := range s.mail[id][skip:] {
		if limit > 0 && i >= limit {
			return nil
		}
		if s.refuseAt > 0 && skip+i == s.refuseAt {
			return errors.New("refused row")
		}
		s.delivered++
		if err := fn(m); err != nil {
			return err
		}
	}
	return nil
}

func TestAFullPageReturnsItsTokenBeforeDecodingTheNextMessage(t *testing.T) {
	base, plan := file(pstimport.PageSize + 1)
	r := &seekingReader{fakeReader: base, refuseAt: pstimport.PageSize}
	res, err := pstimport.Page(t.Context(), r, plan, mb, "0.0", &fakeSink{})
	noErr(t, err)
	eq(t, pstimport.PageSize, res.Scanned)
	eq(t, "0.100", res.NextToken)
	_, err = pstimport.Page(t.Context(), r, plan, mb, res.NextToken, &fakeSink{})
	if err == nil {
		t.Fatal("the next page must meet the refused message")
	}
}

func TestAResumedPageOfASeekingReaderReadsOnlyItsOwnMessages(t *testing.T) {
	base, plan := file(3*pstimport.PageSize + 5)
	r := &seekingReader{fakeReader: base}
	sink := &fakeSink{}
	token := "0.200"
	res, err := pstimport.Page(t.Context(), r, plan, mb, token, sink)
	noErr(t, err)
	eq(t, pstimport.PageSize, res.Scanned)
	eq(t, "0.300", res.NextToken)
	if r.delivered > pstimport.PageSize+1 {
		t.Errorf("%s: delivered %d", "the 200 messages before the token are not read again", r.delivered)
	}
	eq(t, "in200@customer.example", sink.keys[0])
}

func TestMailOlderThanTheReachLimitIsSkippedNotStored(t *testing.T) {
	r, plan := file(2)
	r.mail[1][0].ReceivedAt = time.Unix(1_000_000_000, 0)
	limited := mb
	limited.After = time.Unix(1_600_000_000, 0)
	sink := &fakeSink{}
	res, err := pstimport.Page(t.Context(), r, plan, limited, "", sink)
	noErr(t, err)
	eq(t, 1, res.Skipped)
	eq(t, 2, res.Captured)
	if slices.Contains(sink.keys, "in0@customer.example") {
		t.Error("a skipped message was stored")
	}
}

func TestUndatedMailIsSkippedWhenAReachLimitApplies(t *testing.T) {
	r, plan := file(1)
	r.mail[1][0].ReceivedAt = time.Time{}
	limited := mb
	limited.After = time.Unix(1_600_000_000, 0)
	res, err := pstimport.Page(t.Context(), r, plan, limited, "", &fakeSink{})
	noErr(t, err)
	eq(t, 1, res.Skipped)
	open, err := pstimport.Page(t.Context(), r, plan, mb, "", &fakeSink{})
	noErr(t, err)
	eq(t, 0, open.Skipped)
}

func noErr(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func eq[T any](t *testing.T, want, got T, msg ...any) {
	t.Helper()
	if !reflect.DeepEqual(want, got) {
		t.Errorf("want %v, got %v %v", want, got, msg)
	}
}

func isTrue(t *testing.T, ok bool, msg ...any) {
	t.Helper()
	if !ok {
		t.Fatalf("expected true %v", msg)
	}
}

func errIs(t *testing.T, err, target error, msg ...any) {
	t.Helper()
	if !errors.Is(err, target) {
		t.Errorf("want error %v, got %v %v", target, err, msg)
	}
}

func TestOnlyAFolderTheFileRecordsAsSentAttestsTheOwner(t *testing.T) {
	out := "From: Me <me@own.example>\r\nTo: Ann <ann@customer.example>\r\nSubject: hi\r\n" +
		"Message-ID: <o1@own.example>\r\nDate: Mon, 02 Jan 2023 15:04:05 +0000\r\n\r\nbody\r\n"
	for _, tc := range []struct {
		name, special string
		want          bool
	}{{"the file's sent folder under a German name", pstimport.Sent, true}, {"a folder named like Sent Items", "", false}} {
		m := pstimport.Message{FolderPath: "Top/Sent Items", FolderSpecial: tc.special, ReceivedAt: time.Unix(1672671845, 0), MIME: []byte(out)}
		sink := &fakeSink{}
		_, err := pstimport.Page(t.Context(), &fakeReader{
			folders: []pstimport.Folder{{ID: 1, Path: "Top/Sent Items", Messages: 1}},
			mail:    map[uint64][]pstimport.Message{1: {m}},
		}, []pstimport.Folder{{ID: 1, Path: "Top/Sent Items", Messages: 1}}, mb, "", sink)
		noErr(t, err)
		eq(t, []bool{tc.want}, sink.sent, tc.name)
	}
}
