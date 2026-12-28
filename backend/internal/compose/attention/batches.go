// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// Routine decisions, as ONE row each kind.
//
// A hundred and fifty "is this address a contact?" questions are one kind of
// work. Asking them one at a time is what buried the customers on the page this
// replaces — and it is not a ranking problem, because no ordering saves a
// reader who must scroll past a hundred and fifty rows to reach the next thing.
//
// So the pile becomes a row. The reader answers the group, or opens it to
// answer the exceptions, and the ordering compares one hygiene row against one
// customer rather than a hundred against one.
//
// A decision that BLOCKS a customer is never folded: it is not routine, whatever
// it has in common with the rest.

import (
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/compose/worklistsnap"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
)

// batchFloor is how many alike decisions it takes before a group reads better
// than the rows themselves.
//
// Three, not two: a reader meeting two similar questions answers both faster
// than they would open a group, and a "batch of 2" is a row that costs more
// than it saves. It is the pile that needs collapsing, not the pair.
const batchFloor = 3

// The two approval kinds that are a message the product WROTE and is holding.
//
// Constants rather than literals at each site: the classifier and the grouper
// both ask about them, and a typo in either would put the same decision in two
// places while both halves still compiled.
const (
	// categorySystem is the badge a broken pipe wears. A constant because the
	// grouper asks about it three times and a typo would silently stop an
	// incident grouping while every half still compiled.
	categorySystem = briefapi.WorklistItemCategory("system")

	kindHeldDraft     = "held_draft"
	kindScheduledSend = "scheduled_send_held"
)

// foldRoutineDecisions replaces alike routine decisions with one row each.
//
// The members are kept in the fold's order, so the sample names the ones the
// reader would have met first. Everything that is not routine passes through
// untouched.
const domainQuestionsBatchKey = "domain_questions"

func foldRoutineDecisions(rows []ranked) []ranked {
	return foldRoutineDecisionsBounded(rows, nil)
}

// foldRoutineDecisionsBounded is the same fold, told which sources stopped
// short of their exact total. A group drawn from such a source states its count
// as a floor. A group whose sources were read whole states it as a total.
// keySystemIncident groups repeated failures of ONE broken thing. It is the one
// batch key whose members are system trouble rather than routine tidying, and
// several rules read it to tell the two apart.
const keySystemIncident = briefapi.WorklistBatchKey("system_incident")

func foldRoutineDecisionsBounded(rows []ranked, bounds map[briefapi.WorklistItemSource]bool) []ranked {
	// Keyed by the group AND its cause: every contact question shares one cause
	// (there is none to name), while two failing rules are two incidents that
	// must not read as one.
	type groupKey struct {
		key   briefapi.WorklistBatchKey
		cause string
	}
	groups := map[groupKey][]ranked{}
	order := []groupKey{}
	kept := make([]ranked, 0, len(rows))
	for _, row := range rows {
		key, groupable := batchKeyOf(row)
		if !groupable {
			kept = append(kept, row)
			continue
		}
		cause, _ := systemCause(row)
		at := groupKey{key: key, cause: cause}
		if _, seen := groups[at]; !seen {
			order = append(order, at)
		}
		groups[at] = append(groups[at], row)
	}
	// A group under the floor is not a pile; its rows go back as themselves.
	// Walked in the order the groups were met, so one read's answer is the
	// next read's answer rather than whatever the map iterated.
	for _, at := range order {
		members := groups[at]
		if len(members) < batchFloor {
			kept = append(kept, members...)
			continue
		}
		// A group belongs to ONE screen. Rows that would sit on different ones
		// are not one pile however alike they read, and folding them would take
		// a judgement somebody owes off the review screen and count it as
		// something else — with nothing left on the page to notice it went.
		// They go back as themselves, which costs rows and loses nothing.
		if !sameDestination(members) {
			kept = append(kept, members...)
			continue
		}
		// The bound belongs to the sources the members CAME from: one lane
		// filling up says nothing about a group read from another. An incident
		// counts failures already in hand, so it never states a floor.
		kept = append(kept, batchRow(at.key, at.cause, members, at.key != keySystemIncident && anyBounded(members, bounds)))
	}
	return kept
}

// anyBounded reports whether any member came from a source read short of its
// total.
func anyBounded(members []ranked, bounds map[briefapi.WorklistItemSource]bool) bool {
	for _, member := range members {
		if bounds[member.item.Source] {
			return true
		}
	}
	return false
}

// systemCause is the CONDITION a broken-system row reports: the rule that
// fails, the mailbox that stopped, the AI task that broke.
//
// It reads one field, `cause_ref`, which each producer sets to its own real
// identity — a rule id, a task kind, a condition-and-mailbox pair — and which
// is namespaced by source, because the condition words are not unique across
// producers: capture and overlay sync both say `sync_failing`, and one heading
// covering both would tell a reader two things are broken and name neither.
//
// Nothing here reads a display field. An automation's NAME is mutable and not
// unique, so two rules sharing one would merge and a rename would split a
// rule's own history. An AI run's TITLE is its own per-run summary, so it draws
// one incident per failure rather than one per broken task. Both were tried.
//
// A row with no `cause_ref` reports no shared condition and never groups. That
// is the safe direction: an ungrouped row is one row too many on the page,
// while a wrongly grouped one hides a failure the reader never learns about —
// which is why a BOUNCE sets none. A bounce is a customer consequence, not a
// system condition: this named contact did not get this message, and folding
// three of them behind one row hides two customers.
func systemCause(row ranked) (string, bool) {
	if row.item.Category != categorySystem {
		return "", false
	}
	if row.item.CauseRef == nil || *row.item.CauseRef == "" {
		return "", false
	}
	return *row.item.CauseRef, true
}

// causeLabelOf is the words for the condition a group was formed on.
//
// The members share one cause, so they carry one label, and the first that has
// it answers for all. It walks rather than reading members[0] because a lane can
// name the condition on some of its rows and not others — an automation run
// whose rule was deleted between firings has the id and no name — and taking the
// first row's absence for the group's would leave a named condition unnamed.
//
// An empty answer is a group with no name of its own, which the client draws by
// its kind. It never falls back to the cause: that is an identity, and putting
// it on screen is the defect this pair of fields exists to prevent.
func causeLabelOf(members []ranked) string {
	for _, member := range members {
		if member.item.CauseLabel != nil && *member.item.CauseLabel != "" {
			return *member.item.CauseLabel
		}
	}
	return ""
}

// batchKeyOf says which group a row belongs to, and whether it may be grouped
// at all.
//
// Only LEVEL 6 decisions are foldable. A decision that blocks a customer sits
// at level 5 and stays its own row however many of it there are: the reader has
// to see each one, because each holds up somebody different.
func batchKeyOf(row ranked) (briefapi.WorklistBatchKey, bool) {
	if row.item.Category == categorySystem {
		if _, ok := systemCause(row); ok {
			return keySystemIncident, true
		}
		return "", false
	}
	if row.item.Category != "decisions" || row.item.Level != levelRoutine {
		return "", false
	}
	if row.item.Source == sourceDuplicate || row.item.Source == sourceContactCase {
		return "duplicates", true
	}
	if row.item.Source == briefapi.WorklistItemSource(sourceDomainQuestion) {
		return domainQuestionsBatchKey, true
	}
	if row.item.Kind == nil {
		return "", false
	}
	switch *row.item.Kind {
	case "capture_counterparty":
		return contactBatchKey(row), true
	case kindHeldDraft:
		return kindHeldDraft, true
	default:
		return "", false
	}
}

// contactBatchKey splits the contact questions into the three the concept names.
//
// The split matters because the three are answered differently: a machine
// sender is rejected without thought, an address whose company we already know
// is usually accepted, and the remainder is the part that actually needs a
// contact. One group of a hundred and fifty would still be a pile.
func contactBatchKey(row ranked) briefapi.WorklistBatchKey {
	switch {
	case row.machineSender:
		return "likely_automated"
	case row.knownCompany:
		return "company_match"
	default:
		return "uncertain_contact"
	}
}

// batchID names one group. Two causes under one key are two groups, so the
// cause is part of the identity rather than only its description.
func batchID(key briefapi.WorklistBatchKey, cause string) string {
	if cause == "" {
		return string(key)
	}
	return string(key) + ":" + cause
}

// batchSample is how many members a batch names.
//
// Enough to recognise the kind, few enough to stay one line. A reader who
// cannot see what is in a group has to trust it, and a group nobody trusts is
// worse than the pile it replaced.
const batchSample = 3

// batchRow draws one group as a queue item.
//
// It carries no subject: a batch is about no single record, and offering `open`
// would send the reader to whichever member happened to be first. Its verb is
// the batch screen, which the client routes from the source alone.
// groupReason says why these rows are one row. An incident is not tidying: it
// reports that one thing broke repeatedly, and calling that "routine" tells the
// reader to leave a dead mailbox for later.
func groupReason(key briefapi.WorklistBatchKey) briefapi.WorklistReasonKind {
	if key == keySystemIncident {
		return "repeated_failure"
	}
	return "routine"
}

func batchMemberName(item briefapi.WorklistItem) string {
	if item.Title != nil && strings.TrimSpace(*item.Title) != "" {
		return *item.Title
	}
	if pair := item.Pair; pair != nil && pair.Left.Label != "" && pair.Right.Label != "" {
		return pair.Left.Label + " / " + pair.Right.Label
	}
	if group := item.ContactCase; group != nil {
		names := make([]string, 0, batchSample)
		for _, member := range group.Members {
			if member.Label == "" {
				continue
			}
			if len(names) == batchSample {
				return strings.Join(names, " / ") + " …"
			}
			names = append(names, member.Label)
		}
		return strings.Join(names, " / ")
	}
	return ""
}

func batchSampleTitles(members []ranked) []string {
	sample := make([]string, 0, batchSample)
	for _, member := range members {
		if len(sample) == batchSample {
			break
		}
		if name := batchMemberName(member.item); name != "" {
			sample = append(sample, name)
		}
	}
	return sample
}

func batchRow(key briefapi.WorklistBatchKey, cause string, members []ranked, bounded bool) ranked {
	sample := batchSampleTitles(members)
	// An incident is not hygiene. It says something is BROKEN, and while it is
	// broken every quiet claim on this page is suspect — a mailbox that stopped
	// makes "nobody is waiting" a sentence the product cannot support. So it
	// keeps its members' own band and their own consequence rather than being
	// filed with the routine tidying.
	level, category, consequence := levelRoutine,
		briefapi.WorklistItemCategory("decisions"),
		briefapi.WorklistItemConsequence("data_drifts")
	if key == keySystemIncident {
		// The MOST urgent member's band, not the first one read. The members
		// arrive in the lane's own order, which is not urgency, so taking the
		// first would rank an incident by whichever failure happened to be
		// read first and could file an urgent one below a routine row.
		//
		// Read through semanticLevelOf, so a PIN cannot mint an urgent group.
		// A pin writes level 0 into `item.Level`, and this row is synthetic: it
		// carries no pin of its own for a later reader to see through, so a
		// member's ordering preference taken literally here became the whole
		// group's band — and three routine failures reached a lane that counts
		// only somebody waiting or a promise breaking.
		level, consequence = semanticLevelOf(members[0]), members[0].item.Consequence
		for _, member := range members[1:] {
			if semanticLevelOf(member) < level {
				level, consequence = semanticLevelOf(member), member.item.Consequence
			}
		}
		category = categorySystem
	}
	count := len(members)
	from := make([]briefapi.WorklistItemSource, 0, count)
	for _, member := range members {
		from = append(from, member.item.Source)
	}
	row := briefapi.WorklistItem{
		// The key and its cause ARE the id: one row per kind per cause per read,
		// so a client that re-reads finds the same row rather than a new one,
		// and two failing rules stay two rows.
		Id:          batchID(key, cause),
		Source:      "batch",
		AiTask:      members[0].item.AiTask,
		Category:    category,
		Level:       level,
		Consequence: consequence,
		Because:     []briefapi.WorklistReason{reason(groupReason(key), nil)},
		Batch: &briefapi.WorklistBatch{
			Key:    key,
			Count:  count,
			Sample: &sample,
		},
		Actions: []briefapi.WorklistItemActions{},
		// The members' own screen, carried onto the row that stands for them.
		// Deriving it from the word `batch` instead would put a pile of
		// approvals wherever `batch` was mapped rather than where its members
		// belong.
		//
		// Read the same way the OWNER below is read — from the members, and only
		// where they agree. The fold refuses to group rows bound for different
		// screens, so today this can only be the one they share; asking the
		// members rather than trusting that keeps the two answers from drifting
		// apart if a second caller ever reaches this function without the
		// guard in front of it.
		Destination: new(destinationOfGroup(members)),
	}
	if cause != "" {
		row.Batch.Cause = &cause
		// And the words for it. The members of a group share their condition, so
		// they share its name — this is a lookup among rows already in hand, not
		// a second read, and NOT the sampled member's own title: the members are
		// alike rather than identical, and one member's subject describes that
		// member instead of the thing they have in common.
		if label := causeLabelOf(members); label != "" {
			row.Batch.Label = &label
		}
	}
	if bounded {
		atLeast := true
		row.Batch.AtLeast = &atLeast
	}
	// The oldest member's moment, so a batch sorts where its work would have.
	occurred := members[0].occurredAt
	var newest time.Time
	for _, member := range members {
		if member.occurredAt.Before(occurred) {
			occurred = member.occurredAt
		}
		if member.item.OccurredAt != nil && member.item.OccurredAt.After(newest) {
			newest = *member.item.OccurredAt
		}
	}
	// Whether the night had seen this group, from the members it stands for.
	//
	// NOT from `occurred` above, which is the OLDEST member's moment: a group
	// whose third failure arrived this morning would be judged by its first and
	// reported as old news. A group is new when any member is, because that is
	// what a reader means by a group appearing in the overnight notice.
	//
	// Carried explicitly because the fold MINTS a row: the members were stamped
	// before the fold ran, and a synthetic row inherits none of their fields
	// unless it is told to. Left out, an incident group reached the changed
	// strip with an absent flag and was silently dropped from it.
	row.ChangedSinceBrief = groupChangedSinceBrief(members)
	return ranked{
		item:       row,
		foldedFrom: from,
		// The members' own identities, so a walk freezes THEM rather than the
		// synthetic id above: this row exists only while the fold produces it.
		members:      memberIdentities(members),
		occurredAt:   occurred,
		newestMember: newest,
		// The group's own answer, from the members it stands for. A fold is one
		// row in place of many, so it can only name an owner where the many
		// AGREE — a pile of duplicate pairs nobody holds is unassigned, and a
		// pile whose members answer differently names nobody rather than
		// picking one member's owner and reporting it as the group's.
		ownerRef: ownerOfTheGroup(members),
	}
}

// groupChangedSinceBrief says whether the night had seen a folded group.
//
// TRUE IF ANY MEMBER IS NEW. A group stands for its members, and one arriving
// after the run makes the group something the reader has not read — judging it
// by the oldest member would report a fresh failure as old news.
//
// Absent when NO member carries the flag, which keeps the three states the wire
// distinguishes: a run that saw everything answers false, and a morning with no
// run at all answers nothing. A group of unflagged members has no answer to
// give, and false would claim a night that never happened had seen them.
func groupChangedSinceBrief(members []ranked) *bool {
	answer := false
	answered := false
	for _, member := range members {
		if member.item.ChangedSinceBrief == nil {
			continue
		}
		answered = true
		if *member.item.ChangedSinceBrief {
			answer = true
			break
		}
	}
	if !answered {
		return nil
	}
	return &answer
}

// ownerOfTheGroup is the one answer a folded row may give.
//
// A batch is not a record and has no owner of its own; it stands for members
// that do. Where they agree the group says what they say. Where they disagree
// it says nothing — not the first member's answer, which would report one
// contact as holding a pile most of which is somebody else's, and not
// `unassigned`, which would claim nobody holds work several contacts do.
//
// Silence here is the honest answer AND a visible one: the row reaches the wire
// with no owner, which the contract already means as "nothing is being said
// about this", rather than as a claim a reader would act on.
func ownerOfTheGroup(members []ranked) ownerRef {
	if len(members) == 0 {
		return ownerRef{}
	}
	first := members[0].ownerRef
	for _, member := range members[1:] {
		if member.ownerRef.kind != first.kind || member.ownerRef.user != first.user {
			return ownerRef{}
		}
	}
	return first
}

// memberIdentities names the rows a group stands for.
//
// A walk freezes these rather than the group's own id, which is minted from the
// key and cause and therefore exists only while the fold produces this group.
// Freezing the synthetic id lost the whole group the moment one member was
// dealt with and the rest fell below the floor.
func memberIdentities(members []ranked) []worklistsnap.Row {
	out := make([]worklistsnap.Row, 0, len(members))
	for _, member := range members {
		out = append(out, rowIdentity(member))
	}
	return out
}
