// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Message is one mail message ready for mail parsing.
type Message struct {
	FolderID   uint64
	FolderPath string
	// FolderSpecial is the role of the message's folder, as in Folder.Special.
	FolderSpecial string
	ReceivedAt    time.Time
	MIME          []byte
	// Damaged is set, with no MIME, when the file cannot yield this message or
	// the message is over a limit. The walk goes on, so one bad message does
	// not stop the rest.
	Damaged error
}

// Property ids of a message and its sub-tables.
const (
	propSubject       = 0x0037
	propSubmitTime    = 0x0039
	propRepName       = 0x0042
	propRepEmail      = 0x0065
	propTransportHdrs = 0x007D
	propDeliveryTime  = 0x0E06
	propSenderName    = 0x0C1A
	propSenderEmail   = 0x0C1F
	propSenderSMTP    = 0x5D01
	propRepSMTP       = 0x5D02
	propBody          = 0x1000
	propHTML          = 0x1013
	propMessageID     = 0x1035
	propCreation      = 0x3007
	propModified      = 0x3008
	propCPID          = 0x3FDE
	propMsgCodepage   = 0x3FFD

	propRecipType     = 0x0C15
	propEmailAddress  = 0x3003
	propRecipSMTP     = 0x39FE
	propAttachMethod  = 0x3705
	propAttachData    = 0x3701
	propAttachLong    = 0x3707
	propAttachShort   = 0x3704
	propAttachMime    = 0x370E
	propAttachContent = 0x3712

	nidRecipientTable  = 0x692
	nidAttachmentTable = 0x671

	attachByValue = 1
	attachNote    = "[attachment not imported: %s]"
)

// Walk calls fn for every message of the chosen folders (nil means all mail
// folders), in folder id order and then message node id order. It stops at
// the first context or callback error. A message the file cannot yield, or one
// over a message limit, is passed with Damaged set. It names the node, so the
// caller can count it and go on.
func (r *Reader) Walk(ctx context.Context, folderIDs []uint64, fn func(Message) error) error {
	if err := r.loadFolders(); err != nil {
		return err
	}
	targets, err := r.targets(folderIDs)
	if err != nil {
		return err
	}
	emitted := 0
	for _, f := range targets {
		if err := r.walkFolder(ctx, f, 0, 0, &emitted, fn); err != nil {
			return err
		}
	}
	return nil
}

// WalkFrom walks one mail folder from row skip of its contents table, in the
// same order and under the same limits as Walk. Skipped rows are counted
// against MaxMessages but never decoded. A skip past the end yields nothing.
// A positive limit stops the walk after that many messages. The next row is
// never decoded, so a caller that wants no more cannot be refused by it.
func (r *Reader) WalkFrom(ctx context.Context, folderID uint64, skip, limit int, fn func(Message) error) error {
	if err := r.loadFolders(); err != nil {
		return err
	}
	targets, err := r.targets([]uint64{folderID})
	if err != nil {
		return err
	}
	emitted := max(skip, 0)
	return r.walkFolder(ctx, targets[0], skip, limit, &emitted, fn)
}

func (r *Reader) walkFolder(ctx context.Context, f folderInfo, skip, limit int, emitted *int, fn func(Message) error) error {
	t, err := r.contentsTable(f.id)
	if err != nil || t == nil {
		return err
	}
	return t.eachFrom(skip, limit, func(id uint32, _ []byte) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if *emitted++; *emitted > r.lim.MaxMessages {
			return fmt.Errorf("%w: more than %d messages", ErrTooLarge, r.lim.MaxMessages)
		}
		// Past the budget each remaining message counts as damaged, undecoded,
		// so a run over the file still ends.
		if err := r.overread(); err != nil {
			return fn(Message{FolderID: uint64(f.id), FolderPath: f.path, FolderSpecial: f.special, Damaged: fmt.Errorf("message %#x: %w", id, err)})
		}
		m, err := r.message(f, id)
		if onlyThisMessage(err) {
			return fn(Message{FolderID: uint64(f.id), FolderPath: f.path, FolderSpecial: f.special, Damaged: fmt.Errorf("message %#x: %w", id, err)})
		}
		if err != nil {
			return fmt.Errorf("folder %q message %#x: %w", f.path, id, err)
		}
		return fn(m)
	})
}

// onlyThisMessage reports a fault of one message, whose sender may be anybody.
// The limits on folders and messages are checked outside the message read.
func onlyThisMessage(err error) bool {
	return (errors.Is(err, ErrDamaged) || errors.Is(err, ErrTooLarge)) && !errors.Is(err, errShared)
}

// message extracts the properties, recipients and attachments of one node and
// hands them to the MIME builder.
func (r *Reader) message(f folderInfo, nid uint32) (Message, error) {
	n, err := r.nodeByNID(nid)
	if err != nil {
		return Message{}, shared(err)
	}
	r.reading = &readAllowance{left: readFactor*r.lim.MaxMessageBytes + readFloor}
	defer func() { r.reading = nil }()
	if n == nil {
		// A key damaged in a shared page looks the same, so a miss refuses the file.
		return Message{}, shared(damaged("message", "node listed in the folder is missing"))
	}
	p, err := r.openPC(n)
	if err != nil {
		return Message{}, err
	}
	cpid := 0
	if v, ok := p.u32(propCPID); ok {
		cpid = int(v)
	} else if v, ok := p.u32(propMsgCodepage); ok {
		cpid = int(v)
	}
	bud := &budget{left: r.lim.MaxMessageBytes}
	m := &parts{seed: nid}
	m.subject = cleanSubject(bud.text(p, propSubject, cpid))
	m.messageID = strings.TrimSpace(bud.text(p, propMessageID, cpid))
	m.headers = bud.optional(p, propTransportHdrs, cpid, maxHeaderText)
	m.plain = bud.body(p, propBody, cpid)
	m.html = bud.body(p, propHTML, cpid)
	if m.plain == "" && m.html == "" {
		m.plain, m.html = rtfBody(p, bud, cpid)
	}
	m.sender = pickAddress(p, bud, cpid, propSenderName, propSenderEmail, propSenderSMTP)
	m.from = pickAddress(p, bud, cpid, propRepName, propRepEmail, propRepSMTP)
	// Only delivery or submission shows when mail arrived or was sent. Creation
	// and modification times can be far newer. They may fill the Date header
	// but never decide whether the mail is inside the import window.
	m.received = firstTime(p.time(propDeliveryTime), p.time(propSubmitTime))
	m.date = firstTime(p.time(propSubmitTime), m.received, p.time(propModified), p.time(propCreation))
	if p.err != nil {
		return Message{}, p.err
	}
	if m.rcpts, err = r.recipients(n, cpid, bud); err != nil {
		return Message{}, err
	}
	if err := r.attachments(n, m, cpid, bud); err != nil {
		return Message{}, err
	}
	raw, err := m.build(r.lim.MaxMessageBytes)
	if err != nil {
		return Message{}, err
	}
	return Message{FolderID: uint64(f.id), FolderPath: f.path, FolderSpecial: f.special, ReceivedAt: m.received, MIME: raw}, nil
}

// budget is the one running byte allowance of a message. Every decoded string
// is charged to it, so many small fields cannot add up past MaxMessageBytes.
type budget struct{ left int64 }

func (b *budget) take(n int64) error {
	if n > b.left {
		return fmt.Errorf("%w: message text is over the message size limit", ErrTooLarge)
	}
	b.left -= n
	return nil
}

// text reads one string property with at most the remaining budget and
// charges its decoded size. A failure is kept in the property context.
func (b *budget) text(p *pc, id uint16, cpid int) string {
	s := p.text(id, cpid, b.left)
	if p.err == nil {
		p.err = b.take(int64(len(s)))
	}
	return s
}

// optional reads a property the message can do without. A value over limit is
// treated as absent.
func (b *budget) optional(p *pc, id uint16, cpid int, limit int64) string {
	if p.err != nil {
		return ""
	}
	s := p.text(id, cpid, min(limit, b.left))
	if errors.Is(p.err, ErrTooLarge) {
		p.err = nil
		return ""
	}
	if p.err == nil {
		p.err = b.take(int64(len(s)))
	}
	return s
}

// body reads one body property and charges what it costs as a
// quoted-printable part, so the attachments after it see the room that is left.
func (b *budget) body(p *pc, id uint16, cpid int) string {
	s := p.text(id, cpid, b.left)
	if p.err == nil {
		p.err = b.take(textSize(s))
	}
	return s
}

// textSize is what s costs as a quoted-printable text part: three bytes for
// each escaped one, a soft break every 73, and the part headers.
func textSize(s string) int64 {
	if s == "" {
		return 0
	}
	n := int64(len(s))
	for i := range len(s) {
		switch c := s[i]; {
		case c == '\r' || c == '\n':
			n++
		case c == ' ' || c == '\t':
			// White space that ends a line is escaped too.
			if i+1 == len(s) || s[i+1] == '\r' || s[i+1] == '\n' {
				n += 2
			}
		case c == '=' || c < ' ' || c > '~':
			n += 2
		}
	}
	return n + (n/73+1)*3 + 512
}

// rtfBody reads a body kept only as compressed RTF. It returns the text, or
// the HTML when the RTF wraps an HTML body. A body that cannot be decoded is
// treated as absent so the rest of the message still imports.
func rtfBody(p *pc, bud *budget, cpid int) (plain, html string) {
	b, ok := p.bytes(propRTFCompressed, bud.left)
	if !ok {
		return "", ""
	}
	raw, err := rtfDecompress(b, bud.left)
	if errors.Is(err, ErrTooLarge) {
		p.err = err
		return "", ""
	}
	if err != nil {
		return "", ""
	}
	s, isHTML := rtfText(raw, cpid)
	if p.err = bud.take(textSize(s)); p.err != nil {
		return "", ""
	}
	if isHTML {
		return "", s
	}
	return s, ""
}

// Row caps stop a table of tiny rows from costing more than the byte budget
// can show. Real mail has far fewer recipients and attachments.
const (
	maxRecipients  = 2048
	maxAttachments = 512
	// maxAttachmentText bounds an attachment's media type and content id. The
	// type parser keeps a map for each parameter, far larger than its text.
	maxAttachmentText = 4 << 10
)

func firstTime(ts ...time.Time) time.Time {
	for _, t := range ts {
		if !t.IsZero() {
			return t
		}
	}
	return time.Time{}
}

// cleanSubject drops the two-character prefix Outlook stores before the
// normalized subject (a control character plus a count of prefix characters).
func cleanSubject(s string) string {
	if len(s) >= 2 && s[0] == 1 {
		return s[2:]
	}
	return s
}

// usableAddress keeps only plain SMTP-looking addresses. An Exchange
// distinguished name is not deliverable and would create a false contact.
func usableAddress(a string) bool {
	a = strings.TrimSpace(a)
	at := strings.IndexByte(a, '@')
	return at > 0 && at < len(a)-1 && !strings.ContainsAny(a, " \t\r\n<>,;\"()")
}

// pickAddress prefers the explicit SMTP property, then the stored address
// when it already looks like one.
func pickAddress(p *pc, bud *budget, cpid int, name, email, smtp uint16) addr {
	a := addr{name: strings.TrimSpace(bud.text(p, name, cpid))}
	for _, c := range []string{bud.text(p, smtp, cpid), bud.text(p, email, cpid)} {
		if usableAddress(c) {
			a.email = strings.TrimSpace(c)
			break
		}
	}
	return a
}

func (r *Reader) recipients(n *node, cpid int, bud *budget) ([]recipient, error) {
	s, ok, err := n.sub(nidRecipientTable)
	if err != nil || !ok {
		return nil, err
	}
	t, err := r.openTC(s)
	if err != nil {
		return nil, err
	}
	if t.count() > maxRecipients {
		return nil, fmt.Errorf("%w: message has more than %d recipients", ErrTooLarge, maxRecipients)
	}
	var out []recipient
	err = t.each(func(_ uint32, row []byte) error {
		rc := recipient{kind: rcptTo}
		if b, _, ok, err := t.cell(row, propRecipType); err != nil {
			return err
		} else if ok && len(b) >= 4 {
			rc.kind = int(le32(b))
		}
		for _, c := range []struct {
			id  uint16
			dst *string
		}{{propDisplayName, &rc.name}, {propRecipSMTP, &rc.smtp}, {propEmailAddress, &rc.email}} {
			t.max = bud.left / 2
			b, typ, ok, err := t.cell(row, c.id)
			if err != nil {
				return err
			}
			if ok {
				*c.dst = strings.TrimSpace(decodeText(typ, b, cpid))
				if err := bud.take(int64(len(*c.dst))); err != nil {
					return err
				}
			}
		}
		out = append(out, rc)
		return nil
	})
	return out, err
}

// attachments appends the attachment parts. Embedded messages, OLE objects,
// references and anything past the size budget become a text note, so one
// unsupported attachment never fails the whole message.
func (r *Reader) attachments(n *node, m *parts, cpid int, bud *budget) error {
	s, ok, err := n.sub(nidAttachmentTable)
	if err != nil || !ok {
		return err
	}
	t, err := r.openTC(s)
	if err != nil {
		return err
	}
	if t.count() > maxAttachments {
		return fmt.Errorf("%w: message has more than %d attachments", ErrTooLarge, maxAttachments)
	}
	return t.each(func(id uint32, _ []byte) error {
		an, ok, err := n.sub(id)
		if err != nil {
			return err
		}
		if !ok {
			return damaged("attachment", "row refers to a missing subnode")
		}
		ap, err := r.openPC(an)
		if err != nil {
			return err
		}
		a := attachment{name: attachName(ap, bud, cpid)}
		a.ctype = strings.TrimSpace(bud.optional(ap, propAttachMime, cpid, maxAttachmentText))
		a.cid = strings.TrimSpace(bud.optional(ap, propAttachContent, cpid, maxAttachmentText))
		if ap.err != nil {
			return ap.err
		}
		if method, _ := ap.u32(propAttachMethod); method != attachByValue {
			a.note = fmt.Sprintf(attachNote, a.name+", not a file attachment")
		} else if limit := min(maxAttachmentBytes(bud.left-8192), r.lim.MemoryBudget); limit <= 0 {
			a.note = fmt.Sprintf(attachNote, a.name+", message size limit")
		} else {
			a.data, _ = ap.bytes(propAttachData, limit)
			if errors.Is(ap.err, ErrTooLarge) {
				ap.err, a.note = nil, fmt.Sprintf(attachNote, a.name+", too large")
			}
			if err := bud.take(mimeSize(int64(len(a.data)))); err != nil {
				return err
			}
		}
		if ap.err == nil {
			ap.err = bud.take(textSize(a.note))
		}
		if ap.err != nil {
			return ap.err
		}
		m.atts = append(m.atts, a)
		return nil
	})
}

// mimeSize is what an attachment of n bytes costs once it is base64 encoded,
// wrapped at 76 characters with CRLF, and given its part headers.
func mimeSize(n int64) int64 {
	enc := (n + 2) / 3 * 4
	return enc + (enc/76+1)*2 + 512
}

// maxAttachmentBytes is the largest attachment whose encoded form fits in
// room: 57 raw bytes become one 76-character line plus CRLF.
func maxAttachmentBytes(room int64) int64 { return (room - 520) / 78 * 57 }

func attachName(p *pc, bud *budget, cpid int) string {
	for _, id := range []uint16{propAttachLong, propAttachShort, propDisplayName} {
		if s := strings.TrimSpace(bud.text(p, id, cpid)); s != "" {
			return s
		}
	}
	return "attachment"
}
