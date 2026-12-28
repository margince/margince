// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package draftfloor

import (
	"strconv"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/convstate"
	"github.com/margince/margince/backend/internal/shared/kernel/greetingregister"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

const noSalutation = "none"

// Envelope is what every drafting surface is told about the correspondence it
// is writing into, as opposed to what it is writing about.
//
// The fields are pinned by ai-operational-spec.md §2.4 and they are all flat
// strings, which is a constraint rather than a style: the certification harness
// decodes a prompt payload as a string map to bound every field it carries, so
// a nested value here would refuse every draft case at preparation time. It is
// also the reason SilenceDays is a string — the field is rendered into a
// prompt, never arithmetic.
//
// The learned greeting comes only from the sender's own readable mail.
type Envelope struct {
	// Language the draft must be written in (DRAFT-AC-E-1).
	Language string `json:"output_language"`
	// ConversationState is the convstate band (DRAFT-AC-E-3, E-4).
	ConversationState string `json:"conversation_state"`
	// Register is du or Sie for a German draft, empty elsewhere and empty when
	// the correspondence does not say. Resolved server-side for the same reason
	// the language is: asked to work it out per call, a model answers
	// differently each time, and two consecutive drafts to one contact in two
	// registers read as a machine that does not know who it is writing to.
	Register string `json:"register,omitempty"`
	// GreetingRegister is formal or familiar when a rep set it on the
	// addressee, empty otherwise. Unlike Register it holds in every language.
	GreetingRegister string `json:"greeting_register,omitempty"`
	Salutation       string `json:"salutation,omitempty"`
	LearnedGreeting  string `json:"greeting,omitempty"`
	// SilenceDays is whole days since the last message either way, empty at
	// band none where there is no last message to count from.
	SilenceDays string `json:"silence_days,omitempty"`
	// Now is the current time, RFC 3339. Without it a model cannot tell two
	// days from eight months apart, which is every time-truthful sentence in a
	// draft (DRAFT-AC-E-5).
	Now string `json:"now"`
	// SenderName and SenderEmail are the acting human's, so the draft is not
	// written as whoever appears in a quoted header. Both empty for a system
	// principal with no human authority behind it, where drafting degrades to
	// an unsigned draft rather than failing (DRAFT-AC-E-6).
	SenderName  string `json:"sender_name,omitempty"`
	SenderEmail string `json:"sender_email,omitempty"`
	// BookingLink is the sender's own public booking page, set only while that
	// page takes bookings. It is the one link a draft may offer for a meeting.
	BookingLink string `json:"booking_link,omitempty"`
	// zone says which date is today for a date-only activity. Not sent to a model.
	zone *time.Location
	// titles stand before the recipient's name in a formal greeting. Not sent to a model.
	titles string
}

// IdentityMaxRunes bounds the sender's name and address in the prompt.
//
// A name is a name; this is generous for one. It exists because
// app_user.display_name is unconstrained text, so without a bound an absurd
// value reaches the prompt at whatever length the database accepted — and the
// certification harness bounds every field it finds, which would make a payload
// the product can actually produce look impossible to a cert case.
const IdentityMaxRunes = 200

// NewEnvelope assembles the envelope from the resolved facts.
//
// Everything it stamps is server-derived and fixed-shape except the two
// identity fields, which come from a text column and are bounded here.
func NewEnvelope(lang textlang.Lang, state convstate.State, now time.Time, senderName, senderEmail string) Envelope {
	return NewEnvelopeWithRegister(lang, textlang.RegisterUnknown, state, now, senderName, senderEmail)
}

// NewEnvelopeWithRegister is NewEnvelope plus the resolved German register.
// Separate rather than a sixth positional argument on the common path: only a
// caller that has the correspondence to read can resolve one, and the rest
// should not be made to pass Unknown.
func NewEnvelopeWithRegister(lang textlang.Lang, register textlang.Register,
	state convstate.State, now time.Time, senderName, senderEmail string,
) Envelope {
	envelope := Envelope{
		Language:          string(langOrDefault(lang)),
		ConversationState: string(state.Band),
		Now:               now.UTC().Format(time.RFC3339),
		SenderName:        textcut.Runes(senderName, IdentityMaxRunes),
		SenderEmail:       textcut.Runes(senderEmail, IdentityMaxRunes),
	}
	if state.Band != convstate.BandNone {
		envelope.SilenceDays = strconv.Itoa(state.SilenceDays)
	}
	// Only German has the distinction, so carrying it elsewhere would be a
	// field the prompt has to explain away.
	if envelope.Lang() == textlang.German {
		envelope.Register = string(registerOrFormal(register))
	}
	return envelope
}

// registerOrFormal resolves an undecided register to Sie.
//
// Being too formal with somebody who would have accepted du is a smaller error
// than being familiar with somebody who never invited it, and German business
// correspondence defaults formal.
func registerOrFormal(register textlang.Register) textlang.Register {
	if register == textlang.RegisterDu {
		return textlang.RegisterDu
	}
	return textlang.RegisterSie
}

// Lang reads the envelope's language back as a typed value, so a caller
// rendering the floor does not have to re-parse the string it just wrote.
func (e Envelope) Lang() textlang.Lang { return langOrDefault(textlang.Lang(e.Language)) }

// Reported is a draft's language as a contract enum, nil for a code the
// product does not write, so every draft route reports it alike.
func Reported[Wire ~string](lang textlang.Lang) *Wire {
	if !textlang.Known(string(lang)) {
		return nil
	}
	wired := Wire(lang)
	return &wired
}

// At reads the envelope's "now" back as a time, so a caller that needs to
// compare a date against it does not re-read a clock and get a different
// instant than the draft was stamped with. An unparseable or absent value
// answers the zero time, which every comparison treats as "not yet".
func (e Envelope) At() time.Time {
	at, err := time.Parse(time.RFC3339, e.Now)
	if err != nil {
		return time.Time{}
	}
	return at
}

// InZone is the envelope with the zone its date-only activities are read in.
func (e Envelope) InZone(zone *time.Location) Envelope {
	e.zone = zone
	return e
}

// Zone is the zone InZone set, and UTC, the installation default, when none was.
func (e Envelope) Zone() *time.Location {
	if e.zone == nil {
		return time.UTC
	}
	return e.zone
}

// WithTitles is the envelope with the titles of the recipient's name.
func (e Envelope) WithTitles(titles string) Envelope {
	e.titles = titles
	return e
}

// Formal says whether this draft opens formally: the rep's stored register in
// any language, else the Sie a German thread reads as.
func (e Envelope) Formal() bool {
	if greetingregister.Register(e.GreetingRegister) == greetingregister.Formal {
		return true
	}
	return e.GreetingRegister == "" && e.Lang() == textlang.German && e.Register == string(textlang.RegisterSie)
}

// Greeting uses the stored salutation for formal English and German mail.
// An unset or neutral choice keeps the full name and its titles. Names are
// folded to one line so they cannot open a paragraph of their own.
func (e Envelope) Greeting(firstName, lastName string) string {
	if e.LearnedGreeting != "" {
		return e.LearnedGreeting
	}
	lastName = NameLine(lastName)
	if e.Lang() == textlang.Vietnamese && (!e.Formal() || lastName == "") {
		if name := NameLine(firstName); name != "" {
			form := "anh/chị "
			switch e.Salutation {
			case "mr":
				form = "anh "
			case "ms":
				form = "chị "
			case noSalutation:
				form = ""
			}
			return Greeting(e.Lang(), e.Band(), form+name)
		}
	}
	if e.Formal() && lastName != "" {
		if e.Lang() == textlang.German {
			if e.Salutation == "mr" {
				return "Sehr geehrter Herr " + lastName + ","
			}
			if e.Salutation == "ms" {
				return "Sehr geehrte Frau " + lastName + ","
			}
		}
		if e.Lang() == textlang.English {
			if e.Salutation == "mr" {
				return "Dear Mr " + lastName + ","
			}
			if e.Salutation == "ms" {
				return "Dear Ms " + lastName + ","
			}
		}
		firstName = e.titles + " " + firstName
	}
	if e.Formal() && lastName == "" && e.titles != "" && NameLine(firstName) != "" {
		// A name that could not be split keeps its titles before the whole of it.
		firstName, lastName = e.titles, firstName
	}
	return OpeningLine(e.Lang(), e.Band(), e.Formal(), firstName, lastName)
}

// GreetingTo is the opening line of a message to the recipient and to others
// further readers. With any others it greets the group, since naming one
// reader would leave the rest out.
func (e Envelope) GreetingTo(firstName, lastName string, others int) string {
	if others > 0 {
		return GroupGreeting(e.Lang())
	}
	return e.Greeting(firstName, lastName)
}

// Band reads the envelope's conversation state back as a typed value.
func (e Envelope) Band() convstate.Band { return convstate.Band(e.ConversationState) }

// langOrDefault resolves an unknown or unrecognized language to the default.
// One spelling, so the envelope, the floor table and the prompt cannot disagree
// about what an unresolved language means.
func langOrDefault(lang textlang.Lang) textlang.Lang {
	if _, ok := table[lang]; ok {
		return lang
	}
	return DefaultLang
}

// SalutationValue reads an explicitly stored choice without deriving one from
// the contact's name, signature or language.
func SalutationValue[T ~string](value *T) string {
	if value == nil {
		return ""
	}
	switch string(*value) {
	case "mr", "ms", noSalutation:
		return string(*value)
	}
	return ""
}
