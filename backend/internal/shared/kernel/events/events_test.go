// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package events

// Contract fitness tests (B-EP04.1/.2): the stream set matches events.md
// §4.1 exactly, every catalog type obeys the §1 naming law, the envelope
// survives a JSON round-trip bit-for-bit, and event_ids are time-ordered.

import (
	"encoding/json"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// coreFamilyStreams is the events.md §4.1 stream set, spelled out rather than
// derived: these tests exist to catch a change to the stream layout, and an
// expectation computed from the code under test would move with it.
var coreFamilyStreams = []string{
	"gw:events:crm:activity",
	"gw:events:crm:approval",
	"gw:events:crm:audit",
	"gw:events:crm:capture",
	"gw:events:crm:coldstart",
	"gw:events:crm:company",
	"gw:events:crm:contact",
	"gw:events:crm:deal",
	"gw:events:crm:identity",
	"gw:events:crm:lead",
	"gw:events:crm:voice",
}

func TestStreamsMatchSpecList(t *testing.T) {
	// The families, plus the extension tier's one stream — enumerated here
	// because the data reset unlinks exactly what this returns, and a stream
	// missing from it is one a reset silently leaves behind.
	// The aitask stream joins them for the same reason and only that reason:
	// it is enumerable and resettable, while staying outside coreStreams() so
	// no all-stream group subscribes to an internal projection feed. The brief
	// stream is the second of that kind — product telemetry, not a family — and
	// belongs here for the resettability half: a reset that left a rep's
	// reading history behind would outlive the data it describes.
	want := append(append([]string{}, coreFamilyStreams...),
		"gw:events:crm:extension", "gw:events:crm:aitask",
		"gw:events:crm:aibudget", "gw:events:crm:brief")
	sort.Strings(want)
	if got := Streams(); !reflect.DeepEqual(got, want) {
		t.Errorf("Streams() = %v, want the events.md stream set plus the extension stream %v", got, want)
	}
}

// segment is the §1 law: lowercase snake_case, no leading/trailing/double
// underscores.
var segment = regexp.MustCompile(`^[a-z]+(_[a-z]+)*$`)

func TestCatalogTypesObeyNamingConvention(t *testing.T) {
	// The closed verb law: events.md §1's enumeration plus the §5
	// catalog's own additions.
	pastTenseVerbs := map[string]bool{
		"created": true, "updated": true, "archived": true, "merged": true,
		"restored": true, "erased": true, "stage_changed": true, "phase_changed": true, "owner_changed": true,
		// A contract's asserted status moved — the same shape as a deal's stage
		// and a project's phase, one noun further along.
		"status_changed": true,
		// An extension proposed a record for a message, or a reader decided one.
		"link_suggestion_changed": true,
		// A lead's first-response deadline passed unanswered (formulas §18.2).
		"sla_breached": true,
		// A reading of how a project is going was appended to its history.
		"health_assessed": true,
		// A record joined or left a Shortlist.
		"member_added": true, "member_removed": true,
		// A Live List's scheduled check saw records join or leave it.
		"evaluated": true,
		"promoted":  true, "captured": true, "requested": true,
		"decided": true, "failed": true, "appended": true,
		"changed": true, "applied": true, "sent": true, "accepted": true,
		"rejected": true, "superseded": true, "disqualified": true, "demoted": true,
		// A rep said a Deal Scout suggestion is not a deal.
		"dismissed": true,
		// A deal's side took back a request it made, such as a legal review.
		"withdrawn": true,
		"received":  true, "normalized": true, "skipped": true,
		// The recipient read the notice — the verb is its own past tense.
		"read":               true,
		"read_back_proposed": true, "detected": true, "resolved": true,
		"deactivated": true, "revoked": true, "restricted": true,
		"invited": true, "activated": true, "reactivated": true,
		// The Deal Room lifecycle. `published` is the human act that makes a
		// release buyer-visible; `closed` freezes content while access
		// continues, which is why it is not `archived`.
		"opened": true, "published": true, "paused": true, "resumed": true, "closed": true,
		"participant_invited": true, "participant_revoked": true,
		"participant_credential_reissued": true,
		// Either side ticking a shared to-do off, or re-opening one. Past tense
		// like the rest, and it names the CHANGE rather than the completion
		// because un-ticking is the same event travelling the other way.
		// The room's conversation: somebody spoke, the seller settled a thread,
		// a reviewer decided on a version. All three name the act done.
		"comment_posted": true, "thread_resolved": true, "decision_recorded": true,
		// The receiving mail system returned a sent message. Named like
		// sla_breached — the noun carries which half of comms it happened to.
		"delivery_bounced":   true,
		"state_changed":      true,
		"exception_resolved": true,
		"assurance_created":  true,
		"snapshot_created":   true,
		"profile_created":    true, "profile_updated": true, "profile_archived": true,
		"corpus_changed": true, "build_changed": true, "version_changed": true,
		"draft_outcome_recorded": true,
		// engagement.reply is the §5.11 spec-pinned type name (EVT-SEM-14):
		// "reply" is the noun naming the fact, not a verb — the contract
		// wins over the tense convention (P3).
		"reply":    true,
		"conflict": true, "budget_degraded": true, "write_rejected": true, "deleted": true,
		"connected": true, "disconnected": true, "selected": true,
		// A member imported their own LinkedIn network. Past tense like the
		// rest; the list simply had not met it before.
		"imported": true,
		// An admin issued a member's set-password link. The verb carries its
		// object because "issued" alone would not say what was issued, and on
		// an identity stream that also mints passports the distinction is the
		// whole point of the event.
		"password_link_issued": true, "mfa_removed": true,
		// A won deal earned its partner a commission. Past tense like the rest;
		// `decided` above already covers the approve/pay/void half.
		"accrued": true,
		// An introduction ran its course. `completed` rather than `introduced`
		// because the two outcomes it covers are different events — a handshake
		// and a lent name — and naming the type for one of them would leave the
		// other with no way to be reported.
		"completed": true,
		"recorded":  true,
		// The contact answered. It is a verb of its own because nothing a contact
		// presses produces it: the fact is observed from captured activity.
		"replied": true,
		// A rep decided what to do about a waiting message and it left the
		// queue. The verb carries its object for the reason password_link_issued
		// does: "recorded" alone would not say what was recorded, and on the
		// activity stream — which also carries captures and edits — the
		// distinction is the whole point of the type.
		"disposition_recorded": true,
		// One reader marked a waiting message done. "handled" alone would read
		// as the message being settled for everybody; "marked" says it is one
		// reader's mark.
		"marked_handled": true,
		// One attendee's readiness for a meeting; "recorded" alone would not say
		// what was recorded on a stream that also carries edits.
		"readiness_recorded": true,
		// One reader answered a calendar invitation that came by email.
		// "answered" alone would not say what was answered on a stream that
		// also carries the reader's replies.
		"invitation_answered": true,
		// Same shape and the same reason: "requested" alone would not say what
		// was asked for, and a weekly plan's stream also carries its ordinary
		// updates — the distinction is the point of the type, because this is
		// the one change somebody else is meant to act on.
		"help_requested": true,
		// A link that shows a forecast to somebody was created, and later
		// closed. Both verbs carry their object for the reason
		// password_link_issued does: this stream also carries calls, snapshots
		// and assurance runs, and "issued" alone would not say which of them
		// was issued. The pair is two types rather than one with a field
		// because an access review asks for the WINDOW — when it opened and
		// when it closed — and a single type carrying a state would make that
		// question a scan of every event rather than a join of two.
		"share_issued":  true,
		"share_revoked": true,
		// Somebody recorded that we may not write to a subject. It sits beside
		// "changed" on the same contact stream and must not fold into it: a
		// suppression outranks a grant and a later re-grant does not erase it,
		// so a consumer that saw only "changed" would resume mail the subject
		// asked us to stop. The distinction IS the type.
		"suppressed": true,
		// A stop was taken back. The verb carries its object for the reason
		// password_link_issued does: this stream also carries the recording, and
		// "lifted" alone would not say which of the two happened.
		"suppression_lifted": true,
		// A seat decided how one class of notification reaches them. The verb
		// carries its object for the reason password_link_issued does: this
		// stream also carries the notices themselves, so "changed" alone would
		// leave a consumer unable to tell a notice moving from the routing that
		// decides where the next one goes.
		"preference_changed": true,
		// The identifier stream distinguishes a stored spelling correction from other changes.
		"spelling_changed": true,
		// A rep vouched that a machine-level refusal may be overruled for one
		// category. The verb carries its object for the same reason
		// suppression_lifted's does: this stream also carries "changed" and
		// "suppressed", and "recorded" alone would not say what was recorded.
		"override_recorded": true,
		// A standing override was taken back. The verb carries its object for
		// the same reason suppression_lifted's does: this stream also carries
		// the recording, and "lifted" alone would not say which of the two
		// happened.
		"override_lifted": true,
		// A decider took a failed approval off their list. The verb carries its
		// object because this stream also carries the decision itself. Alone,
		// "acknowledged" would not say which of the two the reader saw.
		"failure_acknowledged": true,
	}

	for _, typ := range Types() {
		entity, verb, err := SplitType(typ)
		if err != nil {
			t.Errorf("catalog type %q: %v", typ, err)
			continue
		}
		if !segment.MatchString(entity) || !segment.MatchString(verb) {
			t.Errorf("catalog type %q: segments must be lowercase snake_case", typ)
		}
		if !pastTenseVerbs[verb] {
			t.Errorf("catalog type %q: verb %q is not a known past-tense catalog verb", typ, verb)
		}
		if stream, err := StreamFor(typ); err != nil || stream == StreamPrefix {
			t.Errorf("catalog type %q: no stream route (%v)", typ, err)
		}
	}
}

func TestStreamForRoutesFamiliesWithoutOwnStream(t *testing.T) {
	// consent/retention ride the contact family, offer rides deal — the
	// documented routing for §5 types whose entity segment has no §4.1
	// stream.
	for typ, want := range map[string]string{ // #nosec G101 -- event-type→stream routing pins, not credentials
		"consent.changed":          "gw:events:crm:contact",
		"retention.applied":        "gw:events:crm:contact",
		"offer.accepted":           "gw:events:crm:deal",
		"deal.updated":             "gw:events:crm:deal",
		"signal.detected":          "gw:events:crm:capture",
		"signal.resolved":          "gw:events:crm:capture",
		"user.deactivated":         "gw:events:crm:identity",
		"role.changed":             "gw:events:crm:identity",
		"passport.revoked":         "gw:events:crm:identity",
		"onboarding.state_changed": "gw:events:crm:identity",
		"voice.profile_created":    "gw:events:crm:voice",
		"voice.version_changed":    "gw:events:crm:voice",
	} {
		if got, err := StreamFor(typ); err != nil || got != want {
			t.Errorf("StreamFor(%q) = %q, %v; want %q", typ, got, err, want)
		}
	}

	if _, err := StreamFor("invoice.created"); err == nil {
		t.Error("StreamFor accepted a type outside the catalog; an unroutable outbox row would wedge the relay")
	}
}

func TestGroupStreamSetsMatchSpecTable(t *testing.T) {
	// "Everything" a CORE group subscribes to is the FAMILY streams. The
	// extension stream is deliberately not among them; see
	// TestNoCoreGroupCarriesTheExtensionStream.
	all := coreFamilyStreams
	want := map[string][]string{
		"cg:context-graph": {"gw:events:crm:activity", "gw:events:crm:company", "gw:events:crm:contact", "gw:events:crm:deal", "gw:events:crm:lead"},
		// The interaction-edge projection (ADR-0078): activity events move an
		// edge, contact events (merge, archive, restore) move every edge to
		// that contact.
		"cg:graph-edge": {"gw:events:crm:activity", "gw:events:crm:contact"},
		// The audience-change corrector: an activity.updated carrying an
		// audience narrows the derived signals citing the message and drops
		// the thread's scan watermark.
		"cg:audience-rescope":   {"gw:events:crm:activity"},
		"cg:voice-copy-recheck": {"gw:events:crm:activity", "gw:events:crm:contact"},
		// The LinkedIn ghost matcher (ADR-0078 §8b): a contact appearing is a
		// chance to attach a ghost, and so is an account appearing — employer
		// resolution is what most unmatched ghosts are waiting on.
		"cg:linkedin-match": {"gw:events:crm:company", "gw:events:crm:contact"},
		// The captured-cohort repair: a contact's earlier mail is linked when the
		// contact appears or gains an address. Its own group so a slow enrichment
		// cannot delay a record becoming complete.
		"cg:deal-refile":         {"gw:events:crm:activity", "gw:events:crm:contact", "gw:events:crm:deal", "gw:events:crm:lead"},
		"cg:cohort-promote":      {"gw:events:crm:contact"},
		"cg:contact-auto-enrich": {"gw:events:crm:contact"},
		// The prompt half of captured-company auto-enrich: an
		// company appearing or changing queues the workspace's enrich
		// pass now rather than on the next daily sweep.
		"cg:company-auto-enrich": {"gw:events:crm:company"},
		// Automatic enrichment from a licensed provider (ADR-0101). Its own
		// group rather than a second handler on the pass above: that one
		// reads pages already crawled, this one SPENDS credits, and a
		// consumer whose retries buy data must not share a cursor with one
		// whose retries are free.
		"cg:contact-data": {"gw:events:crm:contact"},
		// Mail landing queues the signature-enrich pass. Its own group for
		// cg:contact-data's reason: this one spends the customer's token budget,
		// and a consumer whose retries cost money must not share a cursor with
		// one whose retries are free.
		"cg:capture-enrich": {"gw:events:crm:activity", "gw:events:crm:contact"},
		// A card attached to captured mail imports itself. Its own group beside
		// the one above: that one needs a model and this one only parses, so
		// they run in different deployments and must not share a cursor.
		"cg:vcard-ingest": {"gw:events:crm:activity"},
		// Turning a won deal into what its partner earned. Its own group
		// because accrual is money: a projection rebuild must not be able to
		// stall it, and a failure to accrue must not read as a failure to index.
		"cg:commissions": {"gw:events:crm:deal"},
		// Activating a partner on its first sourced win; apart from the accrual
		// so neither waits on the other.
		"cg:partner-activation": {"gw:events:crm:deal"},
		// Both streams: contract.* and deal_room.* ride the deal one,
		// activity.captured its own.
		"cg:stage-evidence": {"gw:events:crm:activity", "gw:events:crm:deal"},
		// Seating whom a deal's records name.
		"cg:deal-seats": {"gw:events:crm:activity", "gw:events:crm:deal"},
		// The stored standing of a deal: activities, the deal family, a company
		// owner change and signals.
		"cg:deal-standing": {"gw:events:crm:activity", "gw:events:crm:capture", "gw:events:crm:company", "gw:events:crm:contact", "gw:events:crm:deal", "gw:events:crm:identity"},
		// How it stands: a model call per landed activity, apart so it never
		// holds up the evidence ledger.
		"cg:standing-line": {"gw:events:crm:activity"},
		// The stored sentence under a deal: a rewrite job queued per changed deal.
		"cg:home-advice": {"gw:events:crm:activity", "gw:events:crm:company", "gw:events:crm:deal"},
		// Closing an introduction the contact answered. Its own group because
		// `replied` may only be reached from a captured message: a lane wedged
		// behind an enrichment backlog leaves every introduction reading as
		// unanswered, which to the rep who asked looks like a refusal.
		//
		// BOTH streams. The activity stream is the reply arriving; the contact
		// stream is the repair, because capture promotes an address to a
		// contact in a transaction AFTER the one that wrote the message — so a
		// reply captured before its sender was a contact names nobody the
		// activity arm can act on.
		"cg:intro-advance":    {"gw:events:crm:activity", "gw:events:crm:contact"},
		"cg:notice-case-open": {"gw:events:crm:activity", "gw:events:crm:contact"},
		// What happened in a Deal Room, written onto the deal's timeline. Its
		// own group because a room's traffic is live: a projection backlog must
		// not delay the note saying the buyer just asked something.
		"cg:deal-room-timeline": {"gw:events:crm:deal"},
		// The input check's reading marked out of date by what it read: deals,
		// forecast calls, activities, buying signals and their companies.
		"cg:assurance-freshness": {
			"gw:events:crm:activity", "gw:events:crm:capture", "gw:events:crm:company",
			"gw:events:crm:deal", "gw:events:crm:identity",
		},
		"cg:commitment-settle":     {"gw:events:crm:activity", "gw:events:crm:contact"},
		"cg:meeting-delivery-wake": {"gw:events:crm:activity"},
		// What happens on a deal or project, posted into its linked chat channel.
		"cg:chat-links": {"gw:events:crm:activity", "gw:events:crm:contact", "gw:events:crm:deal"},
		// The AI-activity projection (ai_task_run). Its own group, and the only
		// group on the aitask stream: a projection backlog must not be able to
		// stall a consumer that spends money or moves a record.
		"cg:ai-budget-resume": {"gw:events:crm:aibudget"},
		"cg:ai-activity":      {"gw:events:crm:aitask"},
		"cg:overnight-agent":  {"gw:events:crm:activity", "gw:events:crm:approval", "gw:events:crm:deal", "gw:events:crm:lead"},
		"cg:workflows":        all,
		"cg:capture":          {"gw:events:crm:capture"},
		"cg:flow-bridge":      {"gw:events:crm:activity", "gw:events:crm:contact", "gw:events:crm:deal"},
		"cg:read-model":       all,
		"cg:audit-stream":     all,
		"cg:webhooks":         all,
		// How each proposed stage move was received. The APPROVAL stream: a
		// verdict rides there, including the `expired` one the sweep writes
		// when nobody answers a card.
		"cg:approval-notice-retract": {"gw:events:crm:approval"},
		"cg:scheduled-send-stop":     {"gw:events:crm:contact"},
		// Telling the seats that could decide a staged proposal that it is
		// waiting on them. The same stream as the ledger above and a group of
		// its own: that one counts what has already happened to a card, this
		// one is the only thing that puts the card in front of anybody.
		"cg:approval-notify": {"gw:events:crm:approval"},
	}

	groups := Groups()
	if len(groups) != len(want) {
		t.Fatalf("Groups() returned %d groups, want %d — the core groups the catalog defines, the outbound-webhook fan-out, the interaction-edge projection, the LinkedIn ghost matcher, the licensed-provider enrichment consumer, the audience-rescope corrector, the voice-copy recheck, the captured-cohort repair, the commission accrual, the AI-activity projection, the Deal Room timeline, the chat channel links, the commitment-settle consumer, the signature-enrich trigger, the introduction reply consumer, the deterministic stage-evidence writers, the deal seats seater, the How it stands check, the stage-progression outcome ledger, the approval-pending fan-out, and the assurance freshness marker", len(groups), len(want))
	}
	for _, g := range groups {
		if !reflect.DeepEqual(g.Streams, want[g.Name]) {
			t.Errorf("group %s subscribes %v, want %v", g.Name, g.Streams, want[g.Name])
		}
	}
}

func TestEnvelopeRoundTripPreservesEveryField(t *testing.T) {
	passport := ids.NewV7()
	env := Envelope{
		EventID:    ids.NewV7(),
		Type:       "deal.stage_changed",
		Version:    1,
		OccurredAt: time.Date(2026, 7, 3, 10, 15, 30, 123e6, time.UTC),
		Actor: Actor{
			Type:       "agent",
			ID:         "agent:overnight",
			PassportID: &passport,
			// OnBehalfOf nil: the null branch must survive too.
		},
		Entity:  EntityRef{Type: "deal", ID: ids.NewV7()},
		Payload: json.RawMessage(`{"from_stage_id":"a","to_stage_id":"b"}`),
		Trace: Trace{
			CorrelationID: ids.NewV7(),
			CausationID:   nil, // first event in its chain
			AuditLogID:    ids.NewV7(),
		},
	}
	if err := env.Validate(); err != nil {
		t.Fatalf("fixture envelope invalid: %v", err)
	}

	raw, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	var back Envelope
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(env, back) {
		t.Errorf("round trip changed the envelope:\n got %+v\nwant %+v", back, env)
	}
	if back.Trace.CausationID != nil {
		t.Error("null causation_id came back non-nil")
	}
}

func TestEventIDsAreTimeOrdered(t *testing.T) {
	earlier := ids.NewV7()
	later := ids.NewV7()
	if earlier.String() >= later.String() {
		t.Errorf("UUIDv7 ordering violated: %s minted before %s but does not sort earlier", earlier, later)
	}
}

func TestValidateRejectsTheDishonestEnvelopes(t *testing.T) {
	valid := func() Envelope {
		return Envelope{
			EventID:    ids.NewV7(),
			Type:       "contact.created",
			Version:    1,
			OccurredAt: time.Now().UTC(),
			Actor:      Actor{Type: "human", ID: "human:x"},
			Entity:     EntityRef{Type: "contact", ID: ids.NewV7()},
			Trace:      Trace{CorrelationID: ids.NewV7(), AuditLogID: ids.NewV7()},
		}
	}

	cases := map[string]func(*Envelope){
		"zero event_id":       func(e *Envelope) { e.EventID = ids.Nil },
		"uncataloged type":    func(e *Envelope) { e.Type = "contact.exploded" },
		"wrong version":       func(e *Envelope) { e.Version = 2 },
		"missing occurred_at": func(e *Envelope) { e.OccurredAt = time.Time{} },
		"missing actor":       func(e *Envelope) { e.Actor = Actor{} },
		"missing entity":      func(e *Envelope) { e.Entity = EntityRef{} },
		"missing trace":       func(e *Envelope) { e.Trace.AuditLogID = ids.Nil },
	}
	for name, corrupt := range cases {
		env := valid()
		corrupt(&env)
		if err := env.Validate(); err == nil {
			t.Errorf("Validate accepted an envelope with %s", name)
		}
	}
	if err := valid().Validate(); err != nil {
		t.Errorf("Validate rejected the valid fixture: %v", err)
	}
}

func TestAiTaskStateChangedRoutesToItsOwnStream(t *testing.T) {
	stream, err := StreamFor("ai_task.state_changed")
	if err != nil {
		t.Fatalf("StreamFor: %v", err)
	}
	if want := StreamPrefix + "aitask"; stream != want {
		t.Fatalf("stream = %q, want %q", stream, want)
	}
	if !IsPipelineEvent("ai_task.state_changed") {
		t.Fatal("ai_task.state_changed must be an entity-less pipeline event: an AI task names no domain record")
	}
}

func TestBudgetRecoveryNoticeStaysInternal(t *testing.T) {
	if !IsPipelineEvent("ai_budget.updated") {
		t.Fatal("an allowance revision must not be offered as a subscribable domain event")
	}
	stream, err := StreamFor("ai_budget.updated")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(Streams(), stream) || slices.Contains(coreStreams(), stream) {
		t.Fatal("budget notices must be enumerable without reaching all-stream consumers")
	}
	for _, group := range Groups() {
		if slices.Contains(group.Streams, stream) != (group.Name == "cg:ai-budget-resume") {
			t.Fatalf("unexpected budget notice subscription for %s", group.Name)
		}
	}
}

// The aitask stream is enumerable by the ops surface and the purge, and it is
// NOT part of what an all-stream group subscribes to. Both halves matter: a
// stream missing from Streams() is one no operator can see and no reset
// unlinks, while a stream inside coreStreams() is auto-subscribed by
// cg:workflows, cg:read-model, cg:audit-stream and cg:webhooks — which would
// make an internal projection feed a webhook-subscribable public event.
func TestTheAiTaskStreamIsEnumerableButNotSubscribedByAllStreamGroups(t *testing.T) {
	stream := StreamPrefix + "aitask"
	if !slices.Contains(Streams(), stream) {
		t.Fatal("Streams() must enumerate the aitask stream")
	}
	if slices.Contains(coreStreams(), stream) {
		t.Fatal("coreStreams() must not carry the aitask stream: every all-stream group would subscribe to an internal projection feed")
	}
	for _, g := range Groups() {
		if g.Name == "cg:ai-activity" {
			if !slices.Contains(g.Streams, stream) {
				t.Fatalf("cg:ai-activity must subscribe to %s", stream)
			}
			continue
		}
		if slices.Contains(g.Streams, stream) {
			t.Fatalf("group %s must not carry the aitask stream", g.Name)
		}
	}
}
