// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"math/rand"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"
	"time"
)

var (
	t0      = time.Date(2023, 1, 2, 9, 0, 5, 0, time.UTC)
	pdfData = func() []byte {
		r := rand.New(rand.NewSource(7))
		b := make([]byte, 20000)
		r.Read(b)
		return b
	}()
)

// fixtureTree is the mailbox every reader test opens: nested mail folders, a
// folder without a class, and folders of other classes that must be ignored.
func fixtureTree() *wfolder {
	headers := "Received: from mx.example.test\r\nFrom: Ann <ann@example.test>\r\nTo: bob@example.test\r\n" +
		"Subject: Quarterly plan\r\nDate: Mon, 02 Jan 2023 10:00:00 +0100\r\nMessage-ID: <plan-1@example.test>\r\n" +
		"Content-Type: text/plain\r\nMIME-Version: 1.0\r\n\r\n"
	return &wfolder{name: "Top of Personal Folders", kids: []*wfolder{
		{name: "Inbox", class: "IPF.Note", msgs: []*wmsg{
			{subject: "Quarterly plan", id: "<plan-1@example.test>", plain: "Plan text", html: "<p>Plan html</p>", transport: headers, delivered: t0},
			{
				subject: "\x01\x01Grüße", plain: "Hallo\nWelt", sender: "Ann", senderEmail: "ann@example.test", delivered: t0.Add(time.Hour),
				submitted: t0.Add(30 * time.Minute), rcpts: []wrcpt{
					{"Bob", "bob@example.test", "", 1},
					{"Dora", "", "/O=EX/CN=DORA", 1},
					{"Carl", "carl@example.test", "", 2},
					{"Eve", "eve@example.test", "", 3},
				},
			},
			{subject: "Quarterly plan again", id: "<plan-1@example.test>", html: "<b>dup</b>", delivered: t0.Add(2 * time.Hour)},
		}, kids: []*wfolder{{name: "Customers", msgs: []*wmsg{
			{
				subject: "Invoice", id: "<inv-1@example.test>", plain: "see attached", html: "<i>see attached</i>", delivered: t0.Add(3 * time.Hour),
				atts: []watt{{"report.pdf", "application/pdf", 1, pdfData}, {"fwd.msg", "", 5, nil}},
			},
		}}}},
		{
			name: "Calendar", class: "IPF.Appointment", msgs: []*wmsg{{subject: "Meeting", plain: "x"}},
			kids: []*wfolder{{name: "Holidays", msgs: []*wmsg{{subject: "Day off", plain: "y"}}}},
		},
		{name: "Archive", msgs: []*wmsg{{subject: "caf\xe9", plain: "cr\xe8me", latin1: true, delivered: t0}}},
	}}
}

var variants = map[string]wopts{
	"plain":        {},
	"permute":      {crypt: cryptPermut},
	"small-pages":  {crypt: cryptPermut, pageFan: 3, bthFan: 2, subFan: 2, treeFan: 2, heapPage: 400, bigValue: 200},
	"subnode-rows": {subRows: true, treeFan: 3},
	"wver-21":      {version: 21},
	"deep-xxblock": {treeFan: 2, pageFan: 2},
}

func openFile(t *testing.T, data []byte, lim Limits) *Reader {
	t.Helper()
	r, err := Open(bytes.NewReader(data), int64(len(data)), lim)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	return r
}

func collect(t *testing.T, r *Reader, ids []uint64) []Message {
	t.Helper()
	var out []Message
	err := r.Walk(context.Background(), ids, func(m Message) error { out = append(out, m); return nil })
	if err != nil {
		t.Fatalf("Walk: %v", err)
	}
	return out
}

func TestFoldersListMailFoldersOnly(t *testing.T) {
	for name, o := range variants {
		t.Run(name, func(t *testing.T) {
			r := openFile(t, buildPST(fixtureTree(), o), Limits{})
			got, err := r.Folders()
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]int{"Inbox": 3, "Inbox/Customers": 1, "Archive": 1}
			if len(got) != len(want) {
				t.Fatalf("folders = %+v, want paths %v", got, want)
			}
			for _, f := range got {
				if n, ok := want[f.Path]; !ok || n != f.Messages {
					t.Errorf("folder %+v unexpected", f)
				}
			}
		})
	}
}

func parse(t *testing.T, m Message) *mail.Message {
	t.Helper()
	msg, err := mail.ReadMessage(bytes.NewReader(m.MIME))
	if err != nil {
		t.Fatalf("MIME does not parse: %v\n%s", err, m.MIME)
	}
	return msg
}

func bodyParts(t *testing.T, msg *mail.Message) (string, map[string][]byte) {
	t.Helper()
	ct, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	var walk func(ct string, params map[string]string, cte string, body io.Reader)
	walk = func(ct string, params map[string]string, cte string, body io.Reader) {
		if !strings.HasPrefix(ct, "multipart/") {
			switch strings.ToLower(cte) {
			case "quoted-printable":
				body = quotedprintable.NewReader(body)
			case "base64":
				body = base64.NewDecoder(base64.StdEncoding, body)
			}
			b, err := io.ReadAll(body)
			if err != nil {
				t.Errorf("part %s does not decode: %v", ct, err)
			}
			out[ct+"#"+string(rune('0'+len(out)))] = b
			return
		}
		mr := multipart.NewReader(body, params["boundary"])
		for {
			p, err := mr.NextPart()
			if err != nil {
				return
			}
			pct, pp, _ := mime.ParseMediaType(p.Header.Get("Content-Type"))
			walk(pct, pp, p.Header.Get("Content-Transfer-Encoding"), p)
		}
	}
	walk(ct, params, msg.Header.Get("Content-Transfer-Encoding"), msg.Body)
	return ct, out
}

func TestWalkBuildsMIMEForEveryVariant(t *testing.T) {
	for name, o := range variants {
		t.Run(name, func(t *testing.T) {
			msgs := collect(t, openFile(t, buildPST(fixtureTree(), o), Limits{}), nil)
			if len(msgs) != 5 {
				t.Fatalf("got %d messages, want 5", len(msgs))
			}
			bySubject := map[string]Message{}
			for _, m := range msgs {
				bySubject[decodeSubject(t, parse(t, m))] = m
			}
			checkStored(t, bySubject["Quarterly plan"])
			checkSynthesized(t, bySubject["Grüße"])
			checkDuplicate(t, bySubject["Quarterly plan again"])
			checkAttachment(t, bySubject["Invoice"])
			archive := bySubject["café"]
			if _, p := bodyParts(t, parse(t, archive)); !bytes.Contains(allBytes(p), []byte("crème")) {
				t.Errorf("latin1 body was not decoded: %s", archive.MIME)
			}
			if archive.FolderPath != "Archive" || !archive.ReceivedAt.Equal(t0) || archive.ReceivedAt.Location() != time.UTC {
				t.Errorf("folder/time = %q %v", archive.FolderPath, archive.ReceivedAt)
			}
		})
	}
}

func allBytes(p map[string][]byte) []byte {
	var all []byte
	for _, b := range p {
		all = append(all, b...)
	}
	return all
}

func decodeSubject(t *testing.T, m *mail.Message) string {
	t.Helper()
	s, err := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func checkStored(t *testing.T, m Message) {
	t.Helper()
	msg := parse(t, m)
	if msg.Header.Get("Received") == "" || msg.Header.Get("Message-Id") != "<plan-1@example.test>" {
		t.Errorf("stored headers were not kept: %v", msg.Header)
	}
	if ct, p := bodyParts(t, msg); ct != "multipart/alternative" || len(p) != 2 {
		t.Errorf("content type %q with %d parts, want alternative with 2", ct, len(p))
	}
	if strings.Count(string(m.MIME), "Content-Type: text/plain\r\n") != 0 {
		t.Errorf("stored body headers leaked into the rebuilt message")
	}
	if !m.ReceivedAt.Equal(t0) {
		t.Errorf("received = %v", m.ReceivedAt)
	}
}

func checkSynthesized(t *testing.T, m Message) {
	t.Helper()
	msg := parse(t, m)
	if from, err := mail.ParseAddress(msg.Header.Get("From")); err != nil || from.Address != "ann@example.test" {
		t.Errorf("From = %q (%v)", msg.Header.Get("From"), err)
	}
	if to := msg.Header.Get("To"); !strings.Contains(to, "bob@example.test") || strings.Contains(to, "DORA") || strings.Contains(to, "Dora") {
		t.Errorf("To must hold only deliverable addresses, got %q", to)
	}
	if !strings.Contains(msg.Header.Get("Cc"), "carl@") || !strings.Contains(msg.Header.Get("Bcc"), "eve@") {
		t.Errorf("Cc/Bcc = %q / %q", msg.Header.Get("Cc"), msg.Header.Get("Bcc"))
	}
	if d, err := msg.Header.Date(); err != nil || !d.Equal(t0.Add(30*time.Minute)) || !strings.HasSuffix(msg.Header.Get("Date"), "+0000") {
		t.Errorf("Date = %q (%v)", msg.Header.Get("Date"), err)
	}
	if id := msg.Header.Get("Message-Id"); !strings.HasSuffix(id, "@pst-import.invalid>") {
		t.Errorf("synthesized Message-ID = %q", id)
	}
	if ct, _ := bodyParts(t, msg); ct != "text/plain" {
		t.Errorf("plain-only message has content type %q", ct)
	}
}

func checkDuplicate(t *testing.T, m Message) {
	t.Helper()
	if id := parse(t, m).Header.Get("Message-Id"); id != "<plan-1@example.test>" {
		t.Errorf("duplicate must keep the shared Message-ID, got %q", id)
	}
}

func checkAttachment(t *testing.T, m Message) {
	t.Helper()
	msg := parse(t, m)
	ct, p := bodyParts(t, msg)
	if ct != "multipart/mixed" {
		t.Fatalf("content type %q, want multipart/mixed", ct)
	}
	var found, noted bool
	for k, v := range p {
		if strings.HasPrefix(k, "application/pdf") {
			found = bytes.Equal(v, pdfData)
		}
		noted = noted || bytes.Contains(v, []byte("attachment not imported: fwd.msg"))
	}
	if !found || !noted {
		t.Errorf("pdf intact = %v, embedded-message note = %v", found, noted)
	}
	if !strings.Contains(string(m.MIME), `filename=report.pdf`) {
		t.Errorf("attachment name missing")
	}
}

func TestWalkOrderSubsetAndStop(t *testing.T) {
	r := openFile(t, buildPST(fixtureTree(), wopts{}), Limits{})
	folders, _ := r.Folders()
	ids := map[string]uint64{}
	for _, f := range folders {
		ids[f.Path] = f.ID
	}
	all := collect(t, r, nil)
	for i := 1; i < len(all); i++ {
		if all[i-1].FolderID > all[i].FolderID {
			t.Fatalf("folders out of order at %d", i)
		}
	}
	again := collect(t, r, nil)
	for i := range all {
		if !bytes.Equal(all[i].MIME, again[i].MIME) {
			t.Fatalf("message %d differs between runs", i)
		}
	}
	if sub := collect(t, r, []uint64{ids["Inbox/Customers"]}); len(sub) != 1 || sub[0].FolderPath != "Inbox/Customers" {
		t.Errorf("subset = %+v", sub)
	}
	stop := errors.New("stop")
	n := 0
	if err := r.Walk(context.Background(), nil, func(Message) error { n++; return stop }); !errors.Is(err, stop) || n != 1 {
		t.Errorf("callback error: err=%v calls=%d", err, n)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := r.Walk(ctx, nil, func(Message) error { return nil }); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled walk: %v", err)
	}
	if err := r.Walk(context.Background(), []uint64{1}, func(Message) error { return nil }); err == nil {
		t.Errorf("unknown folder must be refused")
	}
}

func TestOpenRefusals(t *testing.T) {
	good := buildPST(fixtureTree(), wopts{})
	mut := func(f func([]byte)) []byte { b := append([]byte(nil), good...); f(b); return b }
	cases := map[string]struct {
		data []byte
		want error
	}{
		"text":      {[]byte("hello world, this is not a mailbox"), ErrNotPST},
		"tiny":      {[]byte("!B"), ErrNotPST},
		"ansi":      {mut(func(b []byte) { b[offVer] = 14 }), ErrANSI},
		"4k pages":  {mut(func(b []byte) { b[offVer] = 36 }), ErrFourK},
		"ost":       {mut(func(b []byte) { b[9] = 'O' }), ErrNotPST},
		"cyclic":    {mut(func(b []byte) { b[offCrypt] = 2 }), ErrEncrypted},
		"password":  {buildPST(fixtureTree(), wopts{password: true}), ErrEncrypted},
		"truncated": {good[:400], ErrDamaged},
		"no root":   {mut(func(b []byte) { copy(b[offRootNBT+8:], u64(1<<40)) }), ErrDamaged},
		"bad crypt": {mut(func(b []byte) { b[offCrypt] = 9 }), ErrDamaged},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Open(bytes.NewReader(c.data), int64(len(c.data)), Limits{}); !errors.Is(err, c.want) {
				t.Errorf("err = %v, want %v", err, c.want)
			}
		})
	}
}

func TestLimitsRefuseWithErrTooLarge(t *testing.T) {
	data := buildPST(fixtureTree(), wopts{})
	for name, lim := range map[string]Limits{
		"folders":  {MaxFolders: 2},
		"depth":    {MaxDepth: 1},
		"messages": {MaxMessages: 3},
	} {
		r := openFile(t, data, lim)
		if _, err := r.Folders(); !errors.Is(err, ErrTooLarge) {
			t.Errorf("%s: Folders err = %v", name, err)
		}
	}
	r := openFile(t, data, Limits{MaxMessageBytes: 30000})
	var invoice []byte
	err := r.Walk(context.Background(), nil, func(m Message) error {
		if bytes.Contains(m.MIME, []byte("Subject: Invoice")) {
			invoice = m.MIME
		}
		return nil
	})
	if err != nil || !bytes.Contains(invoice, []byte("attachment not imported: report.pdf, too large")) {
		t.Errorf("oversized attachment must become a note: err=%v", err)
	}
	if err := openFile(t, data, Limits{MaxMessageBytes: 300}).Walk(context.Background(), nil, func(Message) error { return nil }); !errors.Is(err, ErrTooLarge) {
		t.Errorf("message over the byte limit: %v", err)
	}
}

func TestMutatedFilesNeverPanic(t *testing.T) {
	for _, o := range []wopts{{crypt: cryptPermut}, {pageFan: 3, bthFan: 2, subFan: 2, treeFan: 2, heapPage: 400, bigValue: 200}} {
		good := buildPST(fixtureTree(), o)
		rnd := rand.New(rand.NewSource(42))
		var positions []int
		for i := range 600 {
			positions = append(positions, i)
		}
		for i := len(good) - 6000; i < len(good); i += 3 {
			positions = append(positions, i)
		}
		for range 400 {
			positions = append(positions, rnd.Intn(len(good)))
		}
		for _, pos := range positions {
			bad := append([]byte(nil), good...)
			bad[pos] ^= byte(1 + rnd.Intn(255))
			exercise(t, bad, pos)
		}
	}
}

// exercise runs the whole read path and fails on a panic or on an error that
// is not one of the documented refusals.
func exercise(t *testing.T, data []byte, pos int) {
	t.Helper()
	defer func() {
		if p := recover(); p != nil {
			t.Fatalf("panic with byte %d mutated: %v", pos, p)
		}
	}()
	check := func(err error) {
		if err == nil {
			return
		}
		for _, s := range []error{ErrNotPST, ErrANSI, ErrFourK, ErrEncrypted, ErrDamaged, ErrTooLarge} {
			if errors.Is(err, s) {
				return
			}
		}
		t.Fatalf("byte %d mutated: error %v is not a documented refusal", pos, err)
	}
	r, err := Open(bytes.NewReader(data), int64(len(data)), Limits{})
	if err != nil {
		check(err)
		return
	}
	if _, err := r.Folders(); err != nil {
		check(err)
		return
	}
	check(r.Walk(context.Background(), nil, func(m Message) error {
		if m.Damaged != nil {
			check(m.Damaged)
			return nil //nolint:nilerr // a damaged message is checked above and the walk goes on
		}
		_, err := mail.ReadMessage(bytes.NewReader(m.MIME))
		return err
	}))
}

func TestWalkFromSeeksIntoTheFolder(t *testing.T) {
	r := openFile(t, buildPST(fixtureTree(), wopts{subRows: true}), Limits{})
	folders, _ := r.Folders()
	var inbox uint64
	for _, f := range folders {
		if f.Path == "Inbox" {
			inbox = f.ID
		}
	}
	from := func(skip int) []Message {
		var out []Message
		err := r.WalkFrom(context.Background(), inbox, skip, 0, func(m Message) error { out = append(out, m); return nil })
		if err != nil {
			t.Fatalf("WalkFrom(%d): %v", skip, err)
		}
		return out
	}
	all := collect(t, r, []uint64{inbox})
	if got := from(0); len(got) != len(all) || !bytes.Equal(got[0].MIME, all[0].MIME) {
		t.Errorf("skip 0 gave %d messages, Walk gave %d", len(got), len(all))
	}
	if got := from(1); len(got) != len(all)-1 || !bytes.Equal(got[0].MIME, all[1].MIME) {
		t.Errorf("skip 1 must yield the tail, got %d", len(got))
	}
	if got := from(len(all)); len(got) != 0 {
		t.Errorf("skip at the end yielded %d", len(got))
	}
	if got := from(1000); len(got) != 0 {
		t.Errorf("skip beyond the end yielded %d", len(got))
	}
	if err := r.WalkFrom(context.Background(), 1, 0, 0, func(Message) error { return nil }); err == nil {
		t.Errorf("unknown folder must be refused")
	}
}

func TestWalkFromReusesTheFolderIndexAcrossPages(t *testing.T) {
	r := openFile(t, buildPST(fixtureTree(), wopts{}), Limits{})
	folders, _ := r.Folders()
	var inbox uint64
	for _, f := range folders {
		if f.Path == "Inbox" {
			inbox = f.ID
		}
	}
	page := func(skip int) {
		if err := r.WalkFrom(context.Background(), inbox, skip, 0, func(Message) error { return nil }); err != nil {
			t.Fatalf("WalkFrom(%d): %v", skip, err)
		}
	}
	page(0)
	first := r.active
	page(1)
	if first == nil || r.active != first {
		t.Errorf("second page rebuilt the contents index")
	}
}

// A flipped attachment byte keeps the block's size and id, so only the stored
// checksum can tell it from an intact attachment.
func TestACorruptedBlockFailsItsChecksum(t *testing.T) {
	bad := buildPST(fixtureTree(), wopts{})
	// The attachment spans several blocks, so the first one is found by its head.
	at := bytes.Index(bad, pdfData[:1000])
	if at < 0 {
		t.Fatal("the attachment bytes are not in the fixture file")
	}
	bad[at+500] ^= 0xff
	var got []Message
	err := openFile(t, bad, Limits{}).Walk(context.Background(), nil, func(m Message) error { got = append(got, m); return nil })
	if err != nil {
		t.Fatalf("a damaged message must not stop the walk: %v", err)
	}
	var hit int
	for _, m := range got {
		if m.Damaged != nil {
			hit++
			if !errors.Is(m.Damaged, ErrDamaged) || m.MIME != nil {
				t.Errorf("damaged message = %+v", m)
			}
		}
	}
	if hit != 1 || len(got) < 2 {
		t.Errorf("damaged = %d of %d messages, want 1 and the rest read", hit, len(got))
	}
}

// Damage in the shared node B-tree reaches every message, so it must refuse
// the file instead of failing each message one by one.
func TestDamageInASharedBTreeEndsTheWalk(t *testing.T) {
	data := buildPST(fixtureTree(), wopts{})
	r := openFile(t, data, Limits{})
	folders, _ := r.Folders()
	var inbox uint64
	for _, f := range folders {
		if f.Path == "Inbox" {
			inbox = f.ID
		}
	}
	fn := func(Message) error { return nil }
	if err := r.WalkFrom(context.Background(), inbox, 0, 0, fn); err != nil {
		t.Fatal(err)
	}
	data[r.hdr.nbt.ib+496] = 0x99
	copy(data[r.hdr.nbt.ib+500:], u32(blockCRC(data[r.hdr.nbt.ib:r.hdr.nbt.ib+496])))
	clear(r.pages)
	var damagedSeen int
	err := r.WalkFrom(context.Background(), inbox, 0, 0, func(m Message) error {
		if m.Damaged != nil {
			damagedSeen++
		}
		return nil
	})
	if !errors.Is(err, ErrDamaged) || damagedSeen != 0 {
		t.Errorf("err = %v, damaged messages = %d, want ErrDamaged and none", err, damagedSeen)
	}
}
