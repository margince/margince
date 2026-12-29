// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package pstfile

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net/mail"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	rcptTo  = 1
	rcptCc  = 2
	rcptBcc = 3
)

type addr struct{ name, email string }

type recipient struct {
	name, smtp, email string
	kind              int
}

type attachment struct {
	name, ctype, cid, note string
	data                   []byte
}

// parts is everything the MIME builder needs from one message.
type parts struct {
	seed                 uint32
	subject, messageID   string
	headers, plain, html string
	from, sender         addr
	received, date       time.Time
	rcpts                []recipient
	atts                 []attachment
}

// droppedHeader names the stored headers that describe the original body
// layout. The body is rebuilt, so keeping them would contradict it.
func droppedHeader(name string) bool {
	n := strings.ToLower(name)
	return strings.HasPrefix(n, "content-") || n == "mime-version" || n == "lines"
}

type rawHeader struct{ name, text string }

// Stored transport headers past either bound are not used. A message that
// crossed dozens of relays carries a few hundred fields in some tens of KiB.
const (
	maxHeaderText   = 1 << 20
	maxHeaderFields = 4096
)

// soundHeaders splits stored transport headers into logical headers. It
// reports false when they are not a plausible header block, in which case the
// caller synthesizes headers instead of passing damage through.
func soundHeaders(raw string) ([]rawHeader, bool) {
	var out []rawHeader
	// The folded lines of the current field are joined once when it ends. A
	// field with many continuations is not copied again for each of them.
	var field []string
	flush := func() {
		if len(field) > 0 {
			out[len(out)-1].text = strings.Join(field, "\r\n")
		}
	}
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		if line == "" {
			if len(out) > 0 {
				break
			}
			continue
		}
		if line[0] == ' ' || line[0] == '\t' {
			if len(out) == 0 {
				return nil, false
			}
			field = append(field, line)
			continue
		}
		i := strings.IndexByte(line, ':')
		if i <= 0 || strings.ContainsAny(line[:i], " \t\x00") {
			return nil, false
		}
		if len(out) >= maxHeaderFields {
			return nil, false
		}
		flush()
		out = append(out, rawHeader{line[:i], ""})
		field = append(field[:0], line)
	}
	flush()
	for _, h := range out {
		if n := strings.ToLower(h.name); n == "from" || n == "message-id" {
			return out, true
		}
	}
	return nil, false
}

// emptyID reports a stored Message-ID with no id in it. It must not stop the
// message from getting the id of its own, or capture would skip it.
func emptyID(h rawHeader) bool {
	return strings.EqualFold(h.name, "message-id") && strings.Trim(h.text[len(h.name)+1:], "<> \t\r\n") == ""
}

// brokenDate reports a stored Date header that no mail parser accepts, such as
// free text. It is replaced by the message's own time.
func brokenDate(h rawHeader) bool {
	if !strings.EqualFold(h.name, "date") {
		return false
	}
	_, err := mail.ParseDate(strings.TrimSpace(h.text[len(h.name)+1:]))
	return err != nil
}

func oneLine(s string) string {
	return strings.NewReplacer("\r", " ", "\n", " ", "\x00", "").Replace(s)
}

func formatAddr(a addr) string {
	if a.email == "" {
		return ""
	}
	return (&mail.Address{Name: oneLine(a.name), Address: a.email}).String()
}

func (m *parts) recipientList(kind int) string {
	var out []string
	for _, r := range m.rcpts {
		email := r.smtp
		if !usableAddress(email) {
			email = r.email
		}
		if r.kind == kind && usableAddress(email) {
			out = append(out, formatAddr(addr{r.name, strings.TrimSpace(email)}))
		}
	}
	return strings.Join(out, ", ")
}

// ensureMessageID returns the stored id, or a stable one derived from the
// whole content. Importing the same file twice then deduplicates, while two
// different messages never share an id. Each field is length-prefixed, so a
// boundary cannot move between fields and still hash the same.
func (m *parts) ensureMessageID() string {
	id := strings.Trim(strings.TrimSpace(oneLine(m.messageID)), "<>")
	if id != "" {
		return "<" + id + ">"
	}
	h := sha256.New()
	field := func(s string) { h.Write([]byte(strconv.Itoa(len(s)) + ":" + s + ";")) }
	for _, s := range []string{m.subject, m.from.email, m.date.Format(time.RFC3339), m.recipientList(1), m.recipientList(2), m.plain, m.html} {
		field(s)
	}
	for _, a := range m.atts {
		field(a.name)
		field(string(a.data))
	}
	return "<pst-" + hex.EncodeToString(h.Sum(nil)[:16]) + "@pst-import.invalid>"
}

func (m *parts) headerBlock() []string {
	var lines []string
	have := map[string]bool{}
	if kept, ok := soundHeaders(m.headers); ok {
		for _, h := range kept {
			if !droppedHeader(h.name) && !brokenDate(h) && !emptyID(h) {
				lines = append(lines, h.text)
				have[strings.ToLower(h.name)] = true
			}
		}
	}
	add := func(name, value string) {
		if value != "" && !have[strings.ToLower(name)] {
			lines = append(lines, name+": "+value)
		}
	}
	add("From", formatAddr(m.from))
	if m.from.email == "" {
		add("From", formatAddr(m.sender))
	} else if m.sender.email != "" && m.sender.email != m.from.email {
		add("Sender", formatAddr(m.sender))
	}
	add("To", m.recipientList(rcptTo))
	add("Cc", m.recipientList(rcptCc))
	add("Bcc", m.recipientList(rcptBcc))
	add("Subject", mime.QEncoding.Encode("utf-8", oneLine(m.subject)))
	if !m.date.IsZero() {
		add("Date", m.date.UTC().Format(time.RFC1123Z))
	}
	add("Message-ID", m.ensureMessageID())
	return lines
}

// boundary is derived from the message so the same message always yields the
// same bytes, which keeps a repeated import byte-identical.
func (m *parts) boundary(kind string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|%d|%d|%d|%d", kind, m.seed, len(m.plain), len(m.html), len(m.atts))))
	return "pst-" + kind + "-" + hex.EncodeToString(sum[:12])
}

func qpBody(s string) ([]byte, error) {
	var b bytes.Buffer
	q := quotedprintable.NewWriter(&b)
	if _, err := q.Write([]byte(s)); err != nil {
		return nil, err
	}
	// Close flushes the last line, so it must run before the bytes are read.
	if err := q.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// entity is one MIME entity: header lines, a blank line, then the body.
func entity(headers []string, body []byte) []byte {
	return []byte(strings.Join(headers, "\r\n") + "\r\n\r\n" + string(body))
}

func textEntity(sub, text string) ([]byte, error) {
	body, err := qpBody(text)
	if err != nil {
		return nil, err
	}
	return entity([]string{
		"Content-Type: text/" + sub + "; charset=utf-8",
		"Content-Transfer-Encoding: quoted-printable",
	}, body), nil
}

// joinParts joins entities under one boundary and returns the Content-Type
// header line that announces it.
func joinParts(subtype, boundary string, entities [][]byte) (string, []byte) {
	var b bytes.Buffer
	for _, e := range entities {
		b.WriteString("--" + boundary + "\r\n")
		b.Write(e)
		b.WriteString("\r\n")
	}
	b.WriteString("--" + boundary + "--\r\n")
	return fmt.Sprintf("Content-Type: multipart/%s; boundary=%q", subtype, boundary), b.Bytes()
}

// bodyEntity is the text of the message: one part, or multipart/alternative
// with plain first because readers prefer the last part they understand.
func (m *parts) bodyEntity() ([]byte, error) {
	switch {
	case m.plain != "" && m.html != "":
		plain, err := textEntity("plain", m.plain)
		if err != nil {
			return nil, err
		}
		html, err := textEntity("html", m.html)
		if err != nil {
			return nil, err
		}
		h, body := joinParts("alternative", m.boundary("alt"), [][]byte{plain, html})
		return entity([]string{h}, body), nil
	case m.html != "":
		return textEntity("html", m.html)
	}
	return textEntity("plain", m.plain)
}

func attachmentEntity(a attachment) ([]byte, error) {
	if a.note != "" {
		body, err := qpBody(a.note)
		if err != nil {
			return nil, err
		}
		return entity([]string{
			"Content-Type: text/plain; charset=utf-8",
			"Content-Transfer-Encoding: quoted-printable",
			"Content-Disposition: inline",
		}, body), nil
	}
	ctype := attachmentType(a)
	name := oneLine(a.name)
	headers := []string{
		"Content-Type: " + mime.FormatMediaType(ctype, map[string]string{"name": name}),
		"Content-Transfer-Encoding: base64",
		"Content-Disposition: " + mime.FormatMediaType("attachment", map[string]string{"filename": name}),
	}
	if cid := strings.Trim(oneLine(a.cid), "<> "); cid != "" {
		headers = append(headers, "Content-ID: <"+cid+">")
	}
	return entity(headers, wrap76(base64.StdEncoding.EncodeToString(a.data))), nil
}

// attachmentType is the stored media type, or the one the file extension
// implies. The extension's answer may carry parameters such as a charset, which
// FormatMediaType would turn into an empty type, so it is parsed first.
func attachmentType(a attachment) string {
	for _, raw := range []string{a.ctype, mime.TypeByExtension(filepath.Ext(a.name))} {
		if mt, _, err := mime.ParseMediaType(raw); err == nil && strings.Contains(mt, "/") {
			return mt
		}
	}
	return "application/octet-stream"
}

func wrap76(s string) []byte {
	var b bytes.Buffer
	for len(s) > 76 {
		b.WriteString(s[:76] + "\r\n")
		s = s[76:]
	}
	b.WriteString(s)
	return b.Bytes()
}

// build assembles the message. Text over the limit is refused rather than cut, so
// the caller never imports a silently truncated message.
func (m *parts) build(limit int64) ([]byte, error) {
	var buf bytes.Buffer
	for _, l := range m.headerBlock() {
		buf.WriteString(l + "\r\n")
	}
	buf.WriteString("MIME-Version: 1.0\r\n")
	top, err := m.bodyEntity()
	if err != nil {
		return nil, err
	}
	if len(m.atts) > 0 {
		all := [][]byte{top}
		for _, a := range m.atts {
			e, err := attachmentEntity(a)
			if err != nil {
				return nil, err
			}
			all = append(all, e)
		}
		h, body := joinParts("mixed", m.boundary("mixed"), all)
		top = entity([]string{h}, body)
	}
	buf.Write(top)
	if int64(buf.Len()) > limit {
		return nil, fmt.Errorf("%w: message is %d bytes, limit %d", ErrTooLarge, buf.Len(), limit)
	}
	return buf.Bytes(), nil
}
