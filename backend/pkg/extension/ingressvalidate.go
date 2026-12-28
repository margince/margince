// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What the ingress seam refuses, and why. Separate from the declarations in
// ingress.go because the shapes are what a unit author reads and these are what
// a unit author trips over, and the two are read at different times.
//
//margince:extension-surface

package extension

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Validate checks everything decidable without knowing which unit is calling.
// Whether System is one the CALLER declared, and whether the caller may ingest
// at all, are the core's checks — made at the port against the invocation, for
// the same reason a Change's entity namespace is.
// Every refusal carries its CLASS as well as its sentence (see
// ingressrefusal.go): the sentence quotes the record back and so cannot be
// stored, while the class is what the core counts so that a connector whose
// every record is refused stops presenting as a quiet one.
func (r Record) Validate() error {
	if err := refuse(RefusalKey, r.validateKey()); err != nil {
		return err
	}
	if r.Kind() != KindActivity {
		return r.validateOtherKind()
	}
	if err := refuse(RefusalActivity, r.Activity.validate(r.OccurredPrecision == PrecisionUnknown)); err != nil {
		return err
	}
	if err := refuse(RefusalActivity, r.validatePrecision()); err != nil {
		return err
	}
	if err := refuse(RefusalActivity, r.validateSubject()); err != nil {
		return err
	}
	if err := refuse(RefusalActivity, r.validateParts()); err != nil {
		return err
	}
	if err := refuse(RefusalAddresses, r.validateAddresses()); err != nil {
		return err
	}
	if err := refuse(RefusalCounterparty, r.Counterparty.validate()); err != nil {
		return err
	}
	if err := refuse(RefusalParticipants, r.validateParticipants()); err != nil {
		return err
	}
	if len(r.ThreadKey) > MaxThreadKeyLength {
		return refuse(RefusalSize, fmt.Errorf("extension: the thread key is %d bytes, over the %d-byte cap", len(r.ThreadKey), MaxThreadKeyLength))
	}
	if len(r.Raw) > MaxRawBytes {
		return refuse(RefusalSize, fmt.Errorf("extension: the raw record is %d bytes, over the %d-byte cap every landed record pays for", len(r.Raw), MaxRawBytes))
	}
	return nil
}

// validateOtherKind is Validate for a company or a deal, which carry none of an
// activity's counterparty, address or roster.
func (r Record) validateOtherKind() error {
	if r.ChosenSubject != nil || r.OccurredPrecision != "" || len(r.Parts) > 0 || len(r.PartDrops) > 0 {
		return refuse(RefusalActivity, fmt.Errorf("extension: a %s record carries no chosen subject, occurred precision or files — those belong to an activity", r.Kind()))
	}
	if err := refuse(RefusalActivity, r.validatePayload()); err != nil {
		return err
	}
	if len(r.Raw) > MaxRawBytes {
		return refuse(RefusalSize, fmt.Errorf("extension: the raw record is %d bytes, over the %d-byte cap every landed record pays for", len(r.Raw), MaxRawBytes))
	}
	return nil
}

func (r Record) validateKey() error {
	switch {
	case strings.TrimSpace(r.System) == "":
		return errors.New("extension: the record names no ingress system")
	case strings.TrimSpace(r.Key) == "":
		return errors.New("extension: the record carries no key — unkeyed capture cannot be idempotent, so a replay would land a second copy")
	case len(r.Key) > MaxKeyLength:
		return fmt.Errorf("extension: the record key is %d bytes, over the %d-byte cap", len(r.Key), MaxKeyLength)
	}
	return nil
}

func (r Record) validateAddresses() error {
	// A record that names no ADDRESS at all may name no addresses: a chat
	// message can have none anywhere in it, and the core's own shape already
	// says so — connector.NormalizedRecord treats an empty set as "I cannot
	// enumerate the parties", which the internal-message gate reads as NOT
	// internal and keeps. Refusing it here would have turned away every record
	// from a provider that issues opaque account ids and no mail, before it
	// reached a core that would have accepted it.
	//
	// The condition is the counterparty's EMAIL rather than "is this a channel
	// record", because that is the partition the core itself draws: a record
	// naming its human by a channel account and one naming nobody at all are
	// the same case here, and both are legal.
	if len(r.Addresses) == 0 {
		if r.Counterparty.Email == "" {
			return nil
		}
		return errors.New("extension: the record names an address for its counterparty and no addresses at all — the internal-message gate reads every party from that set, and over an empty one it answers \"not internal\" and keeps the record, so leaving it empty disables the gate rather than passing it")
	}
	if len(r.Addresses) > MaxAddresses {
		return fmt.Errorf("extension: the record names %d addresses, over the cap of %d", len(r.Addresses), MaxAddresses)
	}
	for _, addr := range r.Addresses {
		switch {
		case strings.TrimSpace(addr) == "":
			return errors.New("extension: the record names a blank address — the internal-message gate skips a party it cannot read, so a blank one is a party the gate never judges")
		case len(addr) > MaxAddressLength:
			return fmt.Errorf("extension: an address is %d bytes, over the %d-byte cap", len(addr), MaxAddressLength)
		}
	}
	return nil
}

// validateParticipants holds the roster to its cap and refuses a party with no
// identity at all.
//
// A party naming neither an account nor an address is not a small loss the core
// can absorb — it is a row that would say somebody unnameable was present, and
// the core drops it silently. A unit reading its own refusal here learns that
// its mapping lost the field, which is the bug; a silent drop reports a
// four-contact group as a three-contact one and nothing fails.
//
// Over the cap is a refusal of the RECORD rather than a truncation, for the
// reason the cap exists: half a broadcast list reads like a small conversation,
// and a unit told which bound it crossed can decide what its provider sent,
// where a silent trim leaves it believing a sixty-contact group landed whole.
func (r Record) validateParticipants() error {
	if len(r.Participants) > MaxParticipants {
		return fmt.Errorf("extension: the record names %d participants, over the cap of %d — past it a roster is a broadcast list rather than a conversation, and the record is refused rather than trimmed to look like a small one",
			len(r.Participants), MaxParticipants)
	}
	// An account is only meaningful against the transport that issued it, and
	// the record names that transport in one place: ActivityFields.
	// ChannelProvider, which the core admits for a message and for nothing
	// else. A roster of accounts on any other kind is a set of ids nothing can
	// ever attribute — including the subject-access export and the erasure
	// scrub, both of which resolve an account through the transport — so it is
	// refused here, where the unit author reads which field is missing, rather
	// than dropped where nothing reports it.
	if strings.TrimSpace(r.Activity.ChannelProvider) == "" {
		for _, p := range r.Participants {
			if strings.TrimSpace(p.Account) != "" {
				return fmt.Errorf("extension: a participant names account %q on a record that names no channel provider — an account id is only meaningful against the transport that issued it, and nothing could attribute this one afterwards", p.Account)
			}
		}
	}
	for _, p := range r.Participants {
		switch {
		case strings.TrimSpace(p.Account) == "" && strings.TrimSpace(p.Email) == "":
			return errors.New("extension: a participant names neither an account nor an address — a party with no identity would be recorded as somebody unnameable having been present, so it is refused here rather than dropped where nothing reports it")
		case len(p.Account) > MaxChannelUserIDLength:
			return fmt.Errorf("extension: a participant account is %d bytes, over the %d-byte cap", len(p.Account), MaxChannelUserIDLength)
		case len(p.Email) > MaxAddressLength:
			return fmt.Errorf("extension: a participant address is %d bytes, over the %d-byte cap", len(p.Email), MaxAddressLength)
		case utf8.RuneCountInString(p.Name) > MaxDisplayNameRunes:
			return fmt.Errorf("extension: a participant display name is over the %d-rune cap", MaxDisplayNameRunes)
		case !participantRoles[p.Role]:
			return fmt.Errorf("extension: %q is not a participant role — the set is closed at the core's own database, so an unlisted value is a refused record rather than a stored surprise", p.Role)
		}
	}
	return nil
}

// participantRoles is the closed set validateParticipants admits, built from
// ParticipantRoles at init so a role a unit reads off this surface is one this
// validator accepts. TestEveryPublishedRoleIsAdmitted walks the same list.
var participantRoles = func() map[string]bool {
	admitted := make(map[string]bool, len(ParticipantRoles))
	for _, role := range ParticipantRoles {
		admitted[role] = true
	}
	return admitted
}()

func (c Counterparty) validate() error {
	if len(c.Email) > MaxAddressLength {
		return fmt.Errorf("extension: the counterparty address is %d bytes, over the %d-byte cap", len(c.Email), MaxAddressLength)
	}
	if utf8.RuneCountInString(c.DisplayName) > MaxDisplayNameRunes {
		return fmt.Errorf("extension: the counterparty display name is over the %d-rune cap", MaxDisplayNameRunes)
	}
	if c.Direction != "" && c.Direction != DirectionInbound && c.Direction != DirectionOutbound {
		return fmt.Errorf("extension: %q is not a direction (%q, %q, or empty for a record with no honest direction)",
			c.Direction, DirectionInbound, DirectionOutbound)
	}
	// A counterparty carrying BOTH is well-formed here, and deliberately so: the
	// channel identity NAMES the human and the address CORROBORATES them, which
	// is a shape only the core can admit or refuse, because only the core knows
	// which merge keys this source declared. Refusing it here would refuse it
	// for every source alike and put the decision in the wrong place.
	return c.ChannelIdentity.validate()
}

// validate refuses a HALF-stated channel identity, which is the shape that
// looks populated and routes nowhere.
//
// Either both the provider and the account id are present or neither is. One
// without the other reaches the core as a binding it cannot key — and the core
// would drop it rather than fail, so the record would land, look ordinary, and
// carry no reply address, which is indistinguishable from a provider that
// simply does not identify its senders.
func (c ChannelIdentity) validate() error {
	switch {
	case c.Provider == "" && c.ChannelUserID == "":
		return nil
	case c.Provider == "":
		return errors.New("extension: the channel identity names an account with no provider — the binding is keyed on the pair, so half of it binds nothing")
	case c.ChannelUserID == "":
		return errors.New("extension: the channel identity names a provider with no account id — a party identified only by transport cannot be replied to")
	case !providerGrammar.MatchString(c.Provider):
		return fmt.Errorf("extension: channel identity provider %q must start with a letter and contain only lower-case letters, digits and underscores", c.Provider)
	case len(c.ChannelUserID) > MaxChannelUserIDLength:
		return fmt.Errorf("extension: the channel account id is %d bytes, over the %d-byte cap", len(c.ChannelUserID), MaxChannelUserIDLength)
	case utf8.RuneCountInString(c.DisplayName) > MaxDisplayNameRunes:
		return fmt.Errorf("extension: the channel identity display name is over the %d-rune cap", MaxDisplayNameRunes)
	}
	return nil
}

func (a ActivityFields) validate(timeMayBeUnknown bool) error {
	if strings.TrimSpace(a.Kind) == "" {
		return errors.New("extension: the activity names no kind")
	}
	if utf8.RuneCountInString(a.Subject) > MaxSubjectRunes {
		return fmt.Errorf("extension: the subject is over the %d-rune cap", MaxSubjectRunes)
	}
	if utf8.RuneCountInString(a.Body) > MaxBodyRunes {
		return fmt.Errorf("extension: the body is over the %d-rune cap", MaxBodyRunes)
	}
	if a.OccurredAt.IsZero() && !timeMayBeUnknown {
		return errors.New("extension: the activity has no occurred-at — a timeline ordered by when a poll noticed is a timeline of this system's own scheduling")
	}
	if a.Direction != "" && a.Direction != DirectionInbound && a.Direction != DirectionOutbound {
		return fmt.Errorf("extension: %q is not a direction (%q, %q, or empty)", a.Direction, DirectionInbound, DirectionOutbound)
	}
	if a.Kind != ActivityKindTask && (a.AssigneeID != "" || !a.DueAt.IsZero()) {
		return fmt.Errorf("extension: only a %q carries an assignee or a due date, and this activity is a %q", ActivityKindTask, a.Kind)
	}
	if a.NextWorkday && (a.SourceActivityID == "" || !a.DueAt.IsZero()) {
		return errors.New("extension: a next working day replaces an explicit due date and requires a message")
	}
	if a.SourceActivityID != "" && (a.Kind != ActivityKindTask || a.AssigneeID == "" || !uuidGrammar.MatchString(a.SourceActivityID)) {
		return errors.New("extension: only an assigned task may reference a message by id")
	}
	if a.AssigneeID != "" && !uuidGrammar.MatchString(string(a.AssigneeID)) {
		return errors.New("extension: the assignee is not a canonical user id")
	}
	return nil
}

// validateSubject holds a chosen subject to its grammar. Whether the member may
// see it is the core's check, made against their live authority.
func (r Record) validateSubject() error {
	if r.ChosenSubject == nil {
		return nil
	}
	return r.ChosenSubject.validate()
}

// maxPartDrops bounds the breadcrumbs a record may carry. A drop is a count per
// reason, so more than a handful of reasons is a unit inventing them.
const maxPartDrops = 8

// validateParts holds the files a record carries to the published inbound
// bounds. A unit cannot ask the core to keep more than mail may carry.
func (r Record) validateParts() error {
	if len(r.Parts) > MaxInboundFiles {
		return fmt.Errorf("extension: the record carries %d files, over the cap of %d", len(r.Parts), MaxInboundFiles)
	}
	seen := make(map[int]bool, len(r.Parts))
	total := 0
	for _, part := range r.Parts {
		switch {
		case part.Ordinal < 0 || seen[part.Ordinal]:
			return errors.New("extension: a file's ordinal is negative or repeats — it is what a retry is recognised by, so each file needs its own, stable between pulls")
		case len(part.Body) == 0:
			return errors.New("extension: a file carries no bytes")
		case len(part.Body) > MaxInboundFileBytes:
			return fmt.Errorf("extension: a file is %d bytes, over the cap of %d", len(part.Body), MaxInboundFileBytes)
		}
		seen[part.Ordinal] = true
		total += len(part.Body)
	}
	if total > MaxInboundMessageBytes {
		return fmt.Errorf("extension: the record's files total %d bytes, over the cap of %d", total, MaxInboundMessageBytes)
	}
	if len(r.PartDrops) > maxPartDrops {
		return fmt.Errorf("extension: the record names %d drop reasons, over the cap of %d", len(r.PartDrops), maxPartDrops)
	}
	for _, drop := range r.PartDrops {
		if drop.Count <= 0 || strings.TrimSpace(drop.Reason) == "" || utf8.RuneCountInString(drop.Reason) > MaxDisplayNameRunes {
			return errors.New("extension: a file drop names no reason or no count, or a reason over the display-name cap")
		}
	}
	return nil
}
