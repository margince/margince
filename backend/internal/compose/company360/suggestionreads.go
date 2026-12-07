// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

// What the suggestion rules read, and why they do not read the nested
// sections above them.
//
// The 360's collections are TRUNCATED SUMMARIES capped at sectionLimit — the
// card shows the newest 25 and links to the dedicated endpoint for the rest.
// A rule derived from that page answers a different question than the one it
// claims to: an account whose newest 25 timeline entries are all notes would
// miss an overdue unanswered email underneath them, and its 26th open deal
// would never be reported as stalled. A rep would read that as "nothing to
// chase here", which is the one thing the surface must never say wrongly.
//
// So each rule reads exactly what it needs, under the SAME row-scope
// predicates the sections use — the caller cannot see more this way, only
// further back, and nothing here reads an assembled section at all.
//
// Every figure they state covers the whole visible set, and comes from ONE read
// of it. A count bounded by its own fetch is one a rep cannot tell from a real
// one, and two reads of the same pipeline can disagree — the 360's as_of
// promises one instant, so the rules take one snapshot.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/occurredday"
	"github.com/margince/margince/backend/internal/shared/kernel/relstrength"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// lastMessage is the newest two-way exchange on an account, as the no-reply
// rule needs it: who spoke, when, and which activity to cite — and, where the
// reader may read the message itself, its own words for the citation to carry.
type lastMessage struct {
	ID        ids.UUID
	Direction string
	At        time.Time
	// DateOnly says At is a day entry's anchor, so only its date is known.
	DateOnly bool
	// Kind is the channel the exchange happened on, which is what lets the
	// citation say "email you sent" rather than "activity".
	Kind string
	// Subject and Excerpt are the message's own words. Both are EMPTY when the
	// reader may know the message exists but not what it says — a limited
	// audience is a property of the row a human set — so the rule still fires
	// on the fact of the silence while the citation carries no words.
	Subject string
	Excerpt string
	// Move is the History badge's move when the message is a mail.
	Move *crmcontracts.EmailSummaryMove
	// EarlierOwed says our message left the correspondent's newest earlier mail
	// still owed (activities.EarlierMailOwed).
	EarlierOwed bool
}

// excerptRunes bounds what a citation quotes of a message body. A quote is
// what a reader checks the claim against at a glance; past this it is the
// message, and the chip already opens that.
const excerptRunes = 200

// newestMessage reads the newest two-way exchange linked to the account, or
// reports that there is none.
//
// The filter is relstrength's interaction rule: every channel an answer can
// ARRIVE on, which is wider than the set we send on. A returned call or a
// meeting answers an email as completely as a reply does, so leaving them out
// would tell a rep to chase someone they spoke to yesterday. A note or a task
// is excluded for the opposite reason: it is something we wrote to ourselves,
// nobody owes a reply to it, and letting one count would silence the rule
// every time a rep left themselves a reminder. A canceled or no-show meeting
// answers nothing either.
//
// Reachability is activities.CompanyLinkedActivityExists, the walk every reader of
// the account's timeline uses — one spelling, so they cannot drift. Every
// candidate still passes the activity row scope, so the reader can open it.
func newestMessage(
	ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, now time.Time, opts AssembleOptions,
) (lastMessage, bool, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	companyPos, nowPos := arg(companyID), arg(now)
	activityScope, err := auth.ActivityDiscoverClause(ctx, "a", arg)
	if err != nil {
		return lastMessage{}, false, err
	}
	if activityScope == "" {
		activityScope = scopeAll
	}
	// The WORDS ride the content gate and the ROW does not. Which message is
	// newest is a fact about the account; what it said is content a limited
	// audience withholds. Filtering the row would fall through to an older
	// message and advise a chase on a thread somebody else already answered.
	// The words and the move test membership in one gated set.
	readable, err := activities.MailThreadReadableSQL(ctx, newestMessageRows, arg)
	if err != nil {
		return lastMessage{}, false, err
	}
	contentReadable := activities.InGatedSetSQL(newestMessageReadable, "a")
	// A mail's own History badge says whose move it is, so the strip and the
	// no-reply advice read the same rule as the message's row.
	move, err := activities.MailMoveColumnSQL(ctx, tx, arg, now, newestMessageReadable)
	if err != nil {
		return lastMessage{}, false, err
	}
	reached := fmt.Sprintf(`%[3]s AND a.archived_at IS NULL AND %[1]s AND %[2]s`, activityScope,
		activities.CompanyLinkedActivityExists(companyPos),
		relstrength.InteractionCountsAtSQL("a", fmt.Sprintf("$%d::timestamptz", nowPos))) + opts.projectScope(arg)
	// LastWord wants every row at the newest stored instant, in the timeline's order (storekit's created_at, id).
	// Not a rank() window: without a small LIMIT the planner sorts every reached row instead of stopping on the index.
	query := fmt.Sprintf(`
		WITH %[6]s AS MATERIALIZED (
		      SELECT a.id, a.created_at, a.thread_key, a.kind, a.channel_provider FROM activity a
		      WHERE %[4]s AND a.occurred_at = (
		        SELECT a.occurred_at FROM activity a WHERE %[4]s ORDER BY a.occurred_at DESC LIMIT 1)
		      ORDER BY a.created_at DESC, a.id DESC
		      LIMIT %[5]d),
		     %[7]s AS MATERIALIZED (%[8]s)
		SELECT a.id, `+activities.WriterSideSQL("a", "%[1]s")+`, a.occurred_at, a.occurred_precision = 'day', a.kind,
		       CASE WHEN %[1]s THEN a.subject END,
		       CASE WHEN %[1]s THEN left(a.body, %[2]d) END,
		       %[3]s
		FROM %[6]s newest
		JOIN activity a ON a.id = newest.id
		ORDER BY newest.created_at DESC, newest.id DESC`, contentReadable, excerptRunes, move, reached, activities.NewestTiedCap,
		newestMessageRows, newestMessageReadable, readable)
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return lastMessage{}, false, fmt.Errorf("read the account's newest message: %w", err)
	}
	found, err := pgx.CollectRows(rows, scanLastMessage)
	if err != nil || len(found) == 0 {
		return lastMessage{}, false, err
	}
	last := activities.LastWord(found, func(m lastMessage) (occurredday.Moment, bool) {
		return occurredday.Moment{At: m.At, DateOnly: m.DateOnly}, m.Direction == string(crmcontracts.ActivityDirectionInbound)
	})
	// Only our own mail can leave an earlier one owed, so an inbound newest
	// message costs no second read.
	if last.Direction == string(crmcontracts.ActivityDirectionOutbound) {
		if last.EarlierOwed, err = activities.EarlierMailOwed(ctx, tx, last.ID, now); err != nil {
			return lastMessage{}, false, err
		}
	}
	return last, true, nil
}

// The sets newestMessage reads: the rows at the newest instant, and the ids
// among them and their threads that the reader may read.
const (
	newestMessageRows     = "newest_message_rows"
	newestMessageReadable = "newest_message_readable"
)

func scanLastMessage(row pgx.CollectableRow) (lastMessage, error) {
	var found lastMessage
	var direction, subject, excerpt *string
	if err := row.Scan(&found.ID, &direction, &found.At, &found.DateOnly, &found.Kind, &subject, &excerpt, &found.Move); err != nil {
		return lastMessage{}, err
	}
	if direction != nil {
		found.Direction = *direction
	}
	if subject != nil {
		found.Subject = strings.TrimSpace(*subject)
	}
	if excerpt != nil {
		found.Excerpt = oneLine(*excerpt)
	}
	return found, nil
}

// oneLine folds a body excerpt into the one line a chip's receipt quotes:
// whitespace collapsed, because a mail body opens with a run of blank lines
// and a quote that starts with three of them reads as a quote of nothing.
func oneLine(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// hasOpenTask answers whether anything at all is scheduled on the account.
//
// The rule needs "is there one?", so that is what is asked. Reading the
// next-steps page instead would answer the same question correctly today —
// truncation only hides rows past the first 25 — while coupling the rules to a
// section, which is the coupling the whole file exists to remove.
//
// Reachability is activities.CompanyLinkedActivityExists, the same walk
// nextStepsSection uses.
func hasOpenTask(
	ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, now time.Time, opts AssembleOptions,
) (bool, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	companyPos := arg(companyID)
	activityScope, err := auth.ActivityDiscoverClause(ctx, "a", arg)
	if err != nil {
		return false, err
	}
	if activityScope == "" {
		activityScope = scopeAll
	}
	identities, err := storekit.MailSeatIdentitiesSQL(ctx, tx, arg)
	if err != nil {
		return false, err
	}
	var scheduled bool
	query := fmt.Sprintf(`
		SELECT EXISTS (
		  SELECT 1 FROM activity a
		  WHERE a.kind = 'task' AND NOT a.is_done AND a.archived_at IS NULL AND %[1]s
		    AND %[2]s AND %[3]s`+opts.projectScope(arg)+`)`,
		activityScope, activities.CompanyLinkedActivityExists(companyPos), activities.CurrentTaskClause("a", now, identities, arg))
	err = tx.QueryRow(ctx, query, args...).Scan(&scheduled)
	if err != nil {
		return false, fmt.Errorf("read whether anything is scheduled on the account: %w", err)
	}
	return scheduled, nil
}

// suggestionInputs is everything the rules read, gathered once.
//
// Both callers build from this same struct — the composite read that serves the
// card, and the dismissal that has to recognize what the card served. Two
// gatherers would let the two disagree about what a suggestion IS, and then a
// dismissal would silently match nothing.
type suggestionInputs struct {
	language textlang.Lang
	// loc is the installation zone the advice counts its days in.
	loc *time.Location
	// timeline and pipeline are the two grants that decide which rules run at
	// all. They are the object grants, which is exactly what makes a 360 section
	// absent — row scope narrows a section, it does not withhold it.
	timeline bool
	pipeline bool
	// contracts is gated INDEPENDENTLY of pipeline: a role may read deals and
	// not the agreements behind them, and folding the two would answer a
	// question this reader has no standing to ask.
	contracts bool

	newest    lastMessage
	hasNewest bool
	// lifecycle is the stage the record claims. It comes from the company
	// row the assembly already holds, not from a read of its own.
	lifecycle string
	// companyName is the account as its record names it, and it is only ever read
	// by the step a suggestion PREPARES: a task lands in a queue where this
	// page is not on screen, so "Agree the next step" alone would name nothing
	// its owner could place. It reaches the fingerprint through nothing.
	companyName string
	// contractEnded is whether the account's own correspondence says the
	// relationship is over. Filled from the shared signal read, so the
	// contradiction rule and the health section count one query between them.
	contractEnded bool
	// Current source evidence supports the conflict; legacy signals retain
	// a summary without claiming a source date or link.
	contractEndedSaid   string
	contractEndedAt     time.Time
	contractEndedSource ids.UUID
	open                pipeline
	contractStrip       contractStrip
	scheduled           bool
	dormancy            dormancyInputs
}

// advisable reports whether this caller can be advised at all. Neither input
// means nothing to derive advice from, so the section is omitted and named
// rather than answering empty.
func (in suggestionInputs) advisable() bool { return in.timeline || in.pipeline }

// gatherSuggestionInputs reads what the rules need, skipping whatever this
// caller has no grant for.
// facts and heading are passed in rather than read here, because the page
// already holds both and a 360 that re-read them would pay for the same rows
// twice.
//
// They are REQUIRED parameters, not optional fill-in: every input the
// contradiction rule reads must be supplied by every caller, or the page and
// the dismissal that answers it judge different suggestions and a dismissal
// stores nothing. Required, a caller that omits one does not compile.
// opts narrows the two activity reads below with the rest of the page. A
// no-reply suggestion on a page scoped to one project used to be able to cite
// another project's message, and an open task on other work could suppress the
// suggestion this page should have made.
func gatherSuggestionInputs(
	ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, now time.Time,
	facts signalFacts, heading companyHeading, baseCurrency string,
	opts AssembleOptions, language textlang.Lang, loc *time.Location,
) (suggestionInputs, error) {
	timeline := auth.ReadGranted(ctx, "activity")
	pipeline := auth.ReadGranted(ctx, "deal")
	contractsGranted := auth.ReadGranted(ctx, "contract")
	in := suggestionInputs{timeline: timeline, pipeline: pipeline, contracts: contractsGranted, language: language, loc: loc}
	if in.contracts {
		strip, err := readContractStrip(ctx, tx, companyID, now, baseCurrency, loc)
		if err != nil {
			return suggestionInputs{}, err
		}
		in.contractStrip = strip
	}
	if in.timeline {
		newest, found, err := newestMessage(ctx, tx, companyID, now, opts)
		if err != nil {
			return suggestionInputs{}, err
		}
		in.newest, in.hasNewest = newest, found
		scheduled, err := hasOpenTask(ctx, tx, companyID, now, opts)
		if err != nil {
			return suggestionInputs{}, err
		}
		in.scheduled = scheduled
	}
	if in.pipeline {
		open, err := openPipeline(ctx, tx, companyID, now, baseCurrency)
		if err != nil {
			return suggestionInputs{}, err
		}
		in.open = open
	}
	in.contractEnded = facts.ContractEnded
	in.contractEndedSaid = facts.ContractEndedSaid
	in.contractEndedAt = facts.ContractEndedAt
	in.contractEndedSource = facts.ContractEndedSource
	in.lifecycle = heading.lifecycle
	in.companyName = heading.name
	dormant, err := readDormancyInputs(ctx, tx, companyID, heading, now, loc)
	if err != nil {
		return suggestionInputs{}, err
	}
	in.dormancy = dormant
	return in, nil
}

// companyHeading is what the rules quote off the account's own row: the
// stage it claims, and the name it goes by. Together because both callers need
// both and a second read for the name would be a second instant.
type companyHeading struct {
	lifecycle string
	name      string
	// owner and lastActivity feed the dormancy ladder and its follow-up.
	owner        *ids.UUID
	lastActivity *time.Time
	// lastActivityDateOnly says lastActivity names only a date.
	lastActivityDateOnly bool
	// createdAt tells a new account from a stale one when neither has activity.
	createdAt time.Time
}

// readCompanyHeading takes it from the company row, for the caller
// that has no assembled page to read it off — so the contradiction rule and the
// step a suggestion prepares come out the same way for the page and for the
// dismissal that answers it.
func readCompanyHeading(
	ctx context.Context, tx pgx.Tx, companyID ids.CompanyID,
) (companyHeading, error) {
	var lifecycle *string
	out := companyHeading{}
	if err := tx.QueryRow(ctx,
		`SELECT status, display_name, owner_id, last_activity_at, `+contacts.LastActivityDaySQL("company")+
			`, created_at FROM company WHERE id = $1`, companyID,
	).Scan(&lifecycle, &out.name, &out.owner, &out.lastActivity, &out.lastActivityDateOnly, &out.createdAt); err != nil {
		return companyHeading{}, fmt.Errorf("read the account's stage and name: %w", err)
	}
	if lifecycle != nil {
		out.lifecycle = *lifecycle
	}
	return out, nil
}

// engagementState is PO-F-4: whose move is it, from the newest message that can
// answer that question.
//
// The order below IS the spec's evaluation order and the states are mutually
// exclusive — the first match wins, so a silent account reads as dormant rather
// than as whichever side happened to write last a year ago.
// Dormant is the dormancy ladder's cold rungs, and only while the newest
// message this reader sees is as old as the ladder's dormant day.
//
// waiting_on_them reuses noReplyDays rather than restating it, which is what
// makes the strip and the no_reply suggestion beneath it agree by construction
// instead of by coincidence.
func engagementState(in suggestionInputs, now time.Time) crmcontracts.Company360StateStripEngagementState {
	if !in.hasNewest {
		return "never_contacted"
	}
	age := now.Sub(in.newest.At)
	switch {
	case in.dormancy.quietSince(in.newest, now, in.loc):
		return "dormant"
	case in.newest.awaitsThem() && age >= noReplyDays*24*time.Hour:
		return "waiting_on_them"
	case in.newest.owedByUs() && age >= noReplyDays*24*time.Hour:
		return "waiting_on_us"
	}
	return "active"
}
