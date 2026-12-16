// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftfloor

import (
	"context"
	"log/slog"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/convstate"
	"github.com/margince/margince/backend/internal/shared/kernel/greetingregister"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// Sender answers who is writing. It is a READ of the acting principal's own
// identity and writes nothing, which is what lets a drafting service that
// guarantees zero writes depend on it.
//
// A principal with no human behind it — the system, a connector acting on
// nobody's authority — answers with two empty strings and no error. That is not
// a failure: DRAFT-AC-E-6 makes an unsigned draft the specified answer there.
type Sender interface {
	ActorIdentity(ctx context.Context) (name, email string, err error)
}

// BookingLink answers the address of the booking page of the sender the mail
// is written as, or "" when they have none or it is paused. It reads only.
type BookingLink func(ctx context.Context) string

// Clock is the current time, injected rather than read, per the house pattern.
type Clock func() time.Time

// BaseLanguage answers the installation's own configured language.
//
// It is the tier BELOW the correspondence and above the hard default: a thread
// too short to detect is still being written by a team who told us which
// language they work in, and answering English to a German installation is a
// worse guess than the one they configured. Injected as a function because it
// lives in identity, and this package is reached by every drafting surface.
type BaseLanguage func(ctx context.Context) string

// UserLanguage answers the language the calling rep reads the app in, or ""
// when they never chose one. It sits above the installation's language.
// The rep sends the draft, so their own language is the better guess for a
// contact who has never written. Any correspondence that names a
// language outranks it.
type UserLanguage func(ctx context.Context) string

// Zone answers the installation's time zone, which says which date is today.
type Zone func(ctx context.Context) (*time.Location, error)

// GreetingRecipient scopes an opening lookup to the contact or lead being addressed.
type GreetingRecipient struct {
	RecordType string
	ID         ids.UUID
	Name       string
	FirstName  string
	LastName   string
}

// OpeningReader supplies the sender's latest greeting in the draft's language.
type OpeningReader func(context.Context, GreetingRecipient, Envelope) (string, error)

// WithOpeningReader keeps stored greetings behind the same envelope as generated ones.
func (r *Resolver) WithOpeningReader(read OpeningReader) *Resolver {
	r.opening = read
	return r
}

// Resolver assembles the envelope every drafting surface is handed.
//
// It is one type rather than a method on each service because the fallbacks are
// the interesting part and they must not differ by surface: a language that
// will not resolve becomes the default, and a sender that will not resolve
// becomes nobody. Two copies of that would eventually disagree about which
// failure is fatal, and the drafting screen would break on one surface only.
type Resolver struct {
	opening OpeningReader
	sender  Sender
	booking BookingLink
	base    BaseLanguage
	user    UserLanguage
	now     Clock
	zone    Zone
	logger  *slog.Logger
}

// NewResolver builds a resolver on the real clock, with no sender bound.
func NewResolver() *Resolver { return &Resolver{now: time.Now} }

// WithSender binds the identity lookup. Without one, every draft is unsigned.
func (r *Resolver) WithSender(sender Sender) *Resolver {
	r.sender = sender
	return r
}

// WithBookingLink binds the read of the sender's booking link. Without one,
// no draft carries a link and a meeting is proposed by asking for a time.
func (r *Resolver) WithBookingLink(booking BookingLink) *Resolver {
	r.booking = booking
	return r
}

// WithBaseLanguage binds the installation's configured language, the tier
// between the correspondence's own text and the hard default.
func (r *Resolver) WithBaseLanguage(base BaseLanguage) *Resolver {
	r.base = base
	return r
}

// WithUserLanguage binds the calling rep's own app language, the tier between
// the typed purpose and the installation's language.
func (r *Resolver) WithUserLanguage(user UserLanguage) *Resolver {
	r.user = user
	return r
}

// SetClock replaces the clock, so a test states the date its case is about.
func (r *Resolver) SetClock(now Clock) *Resolver {
	if now != nil {
		r.now = now
	}
	return r
}

// WithLogger binds the logger the degrade paths report through.
func (r *Resolver) WithLogger(logger *slog.Logger) *Resolver {
	r.logger = logger
	return r
}

// WithZone binds the installation's zone. Without one, today is the UTC date.
func (r *Resolver) WithZone(zone Zone) *Resolver {
	r.zone = zone
	return r
}

// Zone is the zone a draft reads which date is today in. A zone that will not
// resolve is UTC, the installation's default, and says so in the log.
func (r *Resolver) Zone(ctx context.Context) *time.Location {
	if r == nil || r.zone == nil {
		return time.UTC
	}
	zone, err := r.zone(ctx)
	if err != nil || zone == nil {
		r.log().WarnContext(ctx, "the installation zone could not be read; the draft reads today as the UTC date",
			"reason", err)
		return time.UTC
	}
	return zone
}

// Now is the resolver's clock, for a caller that needs the same instant the
// envelope was stamped with.
func (r *Resolver) Now() time.Time {
	if r == nil || r.now == nil {
		return time.Now()
	}
	return r.now()
}

// Written is what a draft is being written INTO: the correspondence it answers,
// and whatever the message itself already records about its language.
//
// Separate fields rather than one blob because they are not equally good
// evidence. Stored is a fact somebody wrote down at capture; Body and Subject
// are text to read; and the subject is the weaker of the two, being a line
// contacts often leave in the sender's language on a reply they wrote in theirs.
type Written struct {
	Recipient    GreetingRecipient
	CoRecipients int
	// Chosen is the language the rep picked for this draft. It outranks every
	// tier below: they asked for it, and no evidence makes that the wrong answer.
	Chosen textlang.Lang
	// Addressee is the text the addressee wrote in their own mail, newest
	// first, as draftcore.AddresseeEvidence gives it. It outranks Stored: it is
	// the sender's own text with quotes cut, read with today's quote rule.
	Addressee []string
	// Greeting is the register a rep set on the addressee. It outranks every
	// reading of the text, because the rep decided it once for this contact.
	Greeting greetingregister.Register
	// Salutation is an explicitly stored mr, ms or none; it is never inferred.
	Salutation string
	// Stored is the language recorded on the message, empty when none is.
	// It outranks the rest of the text: the same message read twice must not
	// answer two languages because a quoted chain grew underneath it.
	Stored string
	// Body is the correspondence itself, quoted history included.
	Body string
	// Subject is the answered message's own subject, read only when its body
	// says nothing.
	Subject string
	// DraftSubject is the subject the caller wrote for this draft. A language
	// it names outranks every tier but Chosen: a rep who writes a German
	// subject to an English contact has decided to write German.
	DraftSubject string
	// Thread is the other messages of the conversation, in the order
	// draftcore.LanguageEvidence gives them: the recipient's own mail first.
	// Read after the answered message so a reply whose own text names no
	// language still follows the exchange, not the rep's app language.
	Thread []string
	// Rewrite is the draft being rewritten, read after the correspondence and
	// before the purpose: "make it shorter" must not change its language.
	Rewrite string
	// Purpose is what the rep typed to ask for the draft. It is read only
	// when the correspondence says nothing: a contact's own language beats
	// the rep's, but a rep who typed English to a contact who never wrote
	// wants English back.
	Purpose string
}

// Resolve assembles the envelope from what the draft is written into and where
// the conversation stands.
//
// Nothing here can fail the draft. An unresolvable language falls through the
// ladder to the default (DRAFT-AC-E-2), and an unresolvable sender leaves the
// draft unsigned (DRAFT-AC-E-6) — a drafting screen that errors because it
// could not work out a greeting is worse than a draft the rep edits.
//
// The ladder is the rep's chosen language, then the subject they wrote for the
// draft, then the addressee's own mail, then stored. Then the correspondence
// (the answered message, then the rest of the thread). Then the draft being rewritten, then the rep's typed purpose, then
// the rep's own app language, then the installation's language, then English.
// A purpose too short to clear the detector's bar falls to the rep's app
// language, which is why that tier sits above the installation's.
func (r *Resolver) Resolve(ctx context.Context, written Written, state convstate.State) Envelope {
	now := r.Now()
	name, email := r.actor(ctx)
	// Language and register resolve together so their fallbacks cannot disagree.
	envelope := NewEnvelopeWithRegister(r.language(ctx, written),
		register(written), state, now, name, email)
	if greetingregister.Valid(written.Greeting) {
		envelope.GreetingRegister = string(written.Greeting)
	}
	switch written.Salutation {
	case "mr", "ms", "none":
		envelope.Salutation = written.Salutation
	}
	if r != nil && r.booking != nil {
		envelope.BookingLink = r.booking(ctx)
	}
	if r != nil && r.opening != nil && written.CoRecipients == 0 && !written.Recipient.ID.IsZero() {
		greeting, err := r.opening(ctx, written.Recipient, envelope)
		if err != nil {
			r.log().WarnContext(ctx, "the sender's last opening could not be read", "reason", err)
		} else {
			envelope.LearnedGreeting = greeting
		}
	}
	return envelope
}

// evidence is the text a draft's language and register are read from, in the
// order both ladders trust it. One list, so a rewrite or a first message with
// no correspondence keeps the du or Sie of the text that chose its language.
func (w Written) evidence() []string {
	out := make([]string, 0, 4+len(w.Addressee)+len(w.Thread))
	out = append(out, w.Addressee...)
	out = append(out, w.Body, w.Subject)
	out = append(out, w.Thread...)
	return append(out, w.Rewrite, w.DraftSubject, w.Purpose)
}

// register is the du or Sie the rep set on the addressee, else the first one the evidence shows.
func register(written Written) textlang.Register {
	if stored := greetingregister.Address(written.Greeting); stored != textlang.RegisterUnknown {
		return stored
	}
	for _, text := range written.evidence() {
		if found := textlang.DetectRegister(text); found != textlang.RegisterUnknown {
			return found
		}
	}
	return textlang.RegisterUnknown
}

// language walks the ladder, taking the first tier that names a language this
// product actually speaks.
//
// An unsupported stored or configured value is skipped rather than trusted: it
// would reach the prompt as an instruction to write in a language nothing else
// in the product can render.
func (r *Resolver) language(ctx context.Context, written Written) textlang.Lang {
	if textlang.Known(string(written.Chosen)) {
		return written.Chosen
	}
	if lang := textlang.Detect(written.DraftSubject); lang != textlang.Unknown {
		return lang
	}
	// The stored label sits under the addressee's own text and above the rest:
	// it was read at capture, possibly under an older quote rule.
	if lang := textlang.DetectFirst(written.Addressee...); lang != textlang.Unknown {
		return lang
	}
	if textlang.Known(written.Stored) {
		return textlang.Lang(written.Stored)
	}
	var user, base func(context.Context) string
	if r != nil {
		user, base = r.user, r.base
	}
	// The helper the footer under a sent message walks too, so the two cannot
	// disagree about how a text or a fallback is judged.
	return textlang.FirstKnown(written.evidence(), deferred(ctx, user), deferred(ctx, base))
}

// deferred reads a configured language only when FirstKnown reaches its tier.
func deferred(ctx context.Context, read func(context.Context) string) func() string {
	return func() string {
		if read == nil {
			return ""
		}
		return read(ctx)
	}
}

// actor names the acting human, or nobody.
//
// A lookup failure is reported and then degraded past, not swallowed: the
// caller gets an unsigned draft, and the reason it happened is in the log
// rather than only in the shape of the output.
func (r *Resolver) actor(ctx context.Context) (name, email string) {
	if r == nil || r.sender == nil {
		return "", ""
	}
	name, email, err := r.sender.ActorIdentity(ctx)
	if err != nil {
		r.log().WarnContext(ctx, "draft sender identity unavailable; drafting unsigned", "err", err)
		return "", ""
	}
	return name, email
}

// log is the resolver's logger, defaulting rather than being required at
// construction so a caller that only wants a draft is not made to supply one.
func (r *Resolver) log() *slog.Logger {
	if r == nil || r.logger == nil {
		return slog.Default()
	}
	return r.logger
}
