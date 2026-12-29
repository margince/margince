// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

// The sender's sign-off on an outbound message.
//
// The signature belongs to the identity module's world, not this one, so it
// arrives through a seam compose injects — this module may not import a
// sibling. Nil is a role wired without one, and a role that cannot read a
// signature sends unsigned mail rather than refusing to send: an unsigned
// message is what the product did for its whole life until now, and a rep
// blocked from replying because a settings row could not be read would be the
// worse failure.

import (
	"context"
	"html"
	"strings"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/mailcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/draftfloor"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/signature"
)

// SignatureReader answers what the SENDER signs their mail with. It is asked
// only about the authenticated caller, and no call shape here names anybody
// else. The
// sign-off wears the template, imprint and logo of entity. Zero is the entity
// the sender works for now.
type SignatureReader interface {
	SignatureFor(ctx context.Context, userID, entity ids.UUID) (SenderSignature, error)
}

// WithSignature wires the sign-off the send path appends. Compose calls this;
// the zero Store keeps sending unsigned.
func (s *Store) WithSignature(reader SignatureReader) *Store {
	clone := *s
	clone.signature = reader
	return &clone
}

// WithSignature returns handlers whose send path appends the sender's sign-off.
func (h Handlers) WithSignature(reader SignatureReader) Handlers {
	h.store = h.store.WithSignature(reader)
	return h
}

// SignOffKind says where a send's sign-off came from.
type SignOffKind string

const (
	// SignOffNone means the send appends nothing — an agent caller, or a role
	// wired without the signature seam.
	SignOffNone SignOffKind = "none"
	// SignOffSignature means the sender's own words from their settings.
	SignOffSignature SignOffKind = "signature"
	// SignOffClosing means the sender wrote no signature, so the send closes with
	// a plain greeting in the message's language above their name.
	SignOffClosing SignOffKind = "closing"
	// SignOffTemplate means the workspace's template, filled in with the
	// sender's own values.
	SignOffTemplate SignOffKind = "template"
)

// SignOff is the block a send appends beneath the message, and where it came
// from. The composer shows this same value, so what a rep reads under their
// draft is what the recipient gets.
type SignOff struct {
	Text string
	// HTML is the markup the HTML part carries, set for a template or personal HTML.
	HTML string
	// LogoKey is the logo the markup embeds, staged with the message so a
	// retry sends the same picture. Empty when the markup shows none.
	LogoKey string
	Kind    SignOffKind
}

// under returns the message with the sign-off beneath it.
//
// The separator is a blank line rather than the "-- " sig-dash: this product's
// own reply parser treats that dash as a signature boundary and cuts everything
// below it (textlang.NewTextOnly), so writing one here would make our own
// captured copy of the thread end at the signature we just added.
func (o SignOff) under(body string) string {
	if o.Text == "" {
		return body
	}
	return o.authored(body) + "\n\n" + o.Text
}

// authored is the part of body that stays the author's once this sign-off is
// put under it. The delivery records its length, so a send that repeats this
// one can start from the author's words alone.
func (o SignOff) authored(body string) string {
	if o.Text == "" {
		return body
	}
	return strings.TrimRight(body, "\n")
}

// signOff is what a send of this message appends: the caller's own signature,
// or, when they wrote none, a closing in the message's language with their
// name. Body and subject are asked only for that language.
//
// An agent caller signs nothing. It acts under a human's authority but it is
// not that human, and a tool-written message arriving under somebody's
// personal sign-off — or under their name below a closing — claims a hand that
// never touched it. The From header refuses the same claim (senderDisplayName).
//
// One lookup for both renderings. Two would be two chances for the plain part
// and the markup part of one message to disagree about who signed it.
//
// entity is the legal entity the message goes out for, as a frozen message
// keeps it. Zero is the one the sender works for now.
func (s *Store) PreviewMailSignOff(ctx context.Context, body, subject string, entity ids.UUID) (SignOff, error) {
	if err := auth.Require(ctx, "activity", principal.ActionCreate); err != nil {
		return SignOff{}, err
	}
	return s.signOff(ctx, body, subject, entity)
}

func (s *Store) signOff(ctx context.Context, body, subject string, entity ids.UUID) (SignOff, error) {
	name, err := s.senderDisplayName(ctx)
	if err != nil {
		return SignOff{}, err
	}
	return s.signOffAs(ctx, body, subject, name, entity)
}

// signatureDraft is what a settings form has typed and not saved. Each set
// field stands in for the stored one in a preview; a send never carries one.
type signatureDraft struct {
	Template, Title, Phone, HTML *string
}

func (d signatureDraft) over(stored SenderSignature) SenderSignature {
	if d.HTML != nil {
		stored.HTML = *d.HTML
	}
	if d.Template != nil {
		stored.Template = *d.Template
	}
	if d.Title != nil {
		stored.Title = *d.Title
	}
	if d.Phone != nil {
		stored.Phone = *d.Phone
	}
	return stored
}

// validate holds a draft to the limits of the saved fields. The template
// repeats the title and phone, so their length multiplies.
func (d signatureDraft) validate() error {
	for _, field := range []struct {
		name  string
		value *string
		limit int
	}{
		{"html", d.HTML, signature.MaxHTMLRunes},
		{"template", d.Template, signature.MaxTemplateRunes},
		{"title", d.Title, signature.MaxFieldRunes},
		{"phone", d.Phone, signature.MaxFieldRunes},
	} {
		if field.value == nil {
			continue
		}
		if err := signature.ValidateField(field.name, *field.value, field.limit); err != nil {
			return err
		}
	}
	return nil
}

// previewSignOff is signOff with a form's unsaved values in place of the
// stored ones, so a settings preview shows what Save would produce.
func (s *Store) previewSignOff(ctx context.Context, body, subject string, draft signatureDraft) (SignOff, error) {
	if err := draft.validate(); err != nil {
		return SignOff{}, err
	}
	name, err := s.senderDisplayName(ctx)
	if err != nil {
		return SignOff{}, err
	}
	return s.signOffDrafted(ctx, body, subject, name, ids.Nil, draft)
}

// signOffAs is signOff with the sender's display name already read, so a send
// writes one name in its From header and its closing.
func (s *Store) signOffAs(ctx context.Context, body, subject, name string, entity ids.UUID) (SignOff, error) {
	return s.signOffDrafted(ctx, body, subject, name, entity, signatureDraft{})
}

func (s *Store) signOffDrafted(ctx context.Context, body, subject, name string, entity ids.UUID, draft signatureDraft) (SignOff, error) {
	if s.signature == nil {
		return SignOff{Kind: SignOffNone}, nil
	}
	actor, ok := principal.Actor(ctx)
	if !ok || actor.Type != principal.PrincipalHuman || actor.UserID == ids.Nil {
		return SignOff{Kind: SignOffNone}, nil
	}
	stored, err := s.signature.SignatureFor(ctx, actor.UserID, entity)
	if err != nil {
		return SignOff{}, err
	}
	signature := draft.over(stored)
	if strings.TrimSpace(signature.HTML) != "" {
		markup, text, err := sanitizeSignature(signature.HTML)
		if err != nil {
			return SignOff{}, err
		}
		if text != "" {
			return signatureSignOff(signature, markup, text, SignOffSignature), nil
		}
	}
	if strings.TrimSpace(signature.Template) != "" {
		markup, text, err := renderSignatureTemplate(signature.Template, signatureValues{
			Name: draftfloor.NameLine(name), Title: signature.Title, Phone: signature.Phone,
			Imprint: signature.Imprint, HasLogo: signature.LogoKey != "",
		})
		if err != nil {
			return SignOff{}, err
		}
		return signatureSignOff(signature, markup, text, SignOffTemplate), nil
	}
	if sign := strings.TrimSpace(signature.Body); sign != "" {
		return SignOff{Text: sign, Kind: SignOffSignature}, nil
	}
	closing := mailcopy.For(string(s.footerLanguage(ctx, body, subject))).SignOffClosing
	// One line, or a line break typed into the name would split the closing.
	if name = draftfloor.NameLine(name); name != "" {
		closing += "\n" + name
	}
	return SignOff{Text: closing, Kind: SignOffClosing}, nil
}

func signatureSignOff(signature SenderSignature, markup, text string, kind SignOffKind) SignOff {
	if signature.LogoKey == "" {
		markup = strings.ReplaceAll(markup, signatureLogoTag, "")
	}
	sign := SignOff{Text: text, HTML: markup, Kind: kind}
	if strings.Contains(markup, signatureLogoSrc) {
		sign.LogoKey = signature.LogoKey
	}
	return sign
}

// signedHTML is SignOff.under's markup twin: the same sign-off and the same
// unsubscribe footer, rendered as HTML.
//
// Plain sign-offs are escaped; HTML sign-offs were sanitized by the signature
// renderer. PrepareSend adds the HTML body when a formatted sign-off needs it.
func signedHTML(htmlBody string, sign SignOff, derived sendDeliverability) string {
	if strings.TrimSpace(htmlBody) == "" {
		return ""
	}
	out := htmlBody
	switch {
	case sign.HTML != "":
		out += "\n" + sign.HTML
	case sign.Text != "":
		out += "\n<p>" + htmlLines(sign.Text) + "</p>"
	}
	// The DISCLOSURES before the unsubscribe footer, matching the plain-text
	// order: what the law requires the message to say, then the capability it
	// offers. A markup alternative that omitted them would disclose nothing to
	// every recipient whose client prefers HTML, while the recorded text copy
	// looked compliant.
	if disclosures := htmlDisclosures(derived.shown, derived.shortened); disclosures != "" {
		out += "\n" + disclosures
	}
	if footer := derived.htmlFooter(); footer != "" {
		out += "\n" + footer
	}
	return out
}

// htmlLines escapes plain text for a markup document and keeps its line breaks,
// which a signature depends on: a name, a company and a phone number written on
// three lines are three lines to the contact who wrote them.
func htmlLines(text string) string {
	return strings.ReplaceAll(html.EscapeString(text), "\n", "<br>")
}
