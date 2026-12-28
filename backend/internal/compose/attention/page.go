// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

import (
	"cmp"
	"slices"
	"sort"

	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
)

// pageFrom cuts the candidates to what one read carries, starting at the offset
// a cursor names, and says whether anything is left behind it.
//
// It runs BEFORE the ranking is drawn, so the comparison each row publishes is
// against a row the caller actually received. The cut itself is by score, so
// this sorts first and then slices — taking the best `limit`, never the first
// `limit` the producers happened to return.
//
// The sort happens before the resume, not after, and the order matters: the
// cursor names a position in the RANKING, so the set has to be in ranked order
// before that offset means anything.
//
// It also reports `reached`: where in the ranked set the cut landed, which is
// the offset the next cursor is minted at. That is a position in THIS read's
// ranking, not a running total of rows handed out. The two differ as soon as the
// day moves between pages, and a running total would push the offset past the
// work still owed.
func pageFrom(
	rows []ranked, limit int, cursor worklistCursor,
) (shown []ranked, more bool, reached int) {
	sortByRank(rows)
	from := resumeAt(rows, cursor)
	rows = rows[from:]
	if len(rows) > limit {
		return rows[:limit], true, from + limit
	}
	return rows, false, from + len(rows)
}

// The steps before review settle which rows may still trade places.
// A personal lead order can only exchange lead slots inside that tie.
func sortByRank(rows []ranked) bool {
	sort.SliceStable(rows, func(i, j int) bool { return less(&rows[i], &rows[j]) })
	reviewed := false
	var slots []int
	for start := 0; start < len(rows); {
		// Review ranks descend within each tie. Unranked work before
		// its first lead cannot affect either the lead order or review credit.
		if rows[start].reviewRank == 0 && rows[start].leadPosition == 0 {
			start++
			continue
		}
		slots = slots[:0]
		end := start
		for {
			if rows[end].leadPosition > 0 {
				slots = append(slots, end)
			}
			end++
			if end == len(rows) {
				break
			}
			if _, step := rankDecision(&rows[start], &rows[end], beforeReview); step != nil {
				break
			}
		}
		// A review rank between leads alone disappears when their own order returns.
		if len(slots) < end-start && rows[start].reviewRank != rows[end-1].reviewRank {
			reviewed = true
		}
		if len(slots) > 1 {
			restoreLeadOrder(rows, slots)
		}
		start = end
	}
	return reviewed
}

func restoreLeadOrder(rows []ranked, slots []int) {
	leads := make([]ranked, len(slots))
	for i, slot := range slots {
		leads[i] = rows[slot]
	}
	slices.SortFunc(leads, func(a, b ranked) int {
		return cmp.Compare(a.leadPosition, b.leadPosition)
	})
	for i, slot := range slots {
		rows[slot] = leads[i]
	}
}

// The two filter values that are not a category.
//
// Both were added because a Brief surface counted a population this vocabulary
// could not then ask for, so its "N more" link went to a bare queue showing a
// different N. A count and its door now read the same rule.
const (
	// filterExceptDecisions is the complement of `decisions`: what a surface
	// drawing its own decisions deck has not already answered.
	filterExceptDecisions = briefapi.WorklistFilter("except_decisions")
	// filterChangedSinceBrief is the rows the overnight run did not see.
	filterChangedSinceBrief = briefapi.WorklistFilter("changed_since_brief")
	// filterUrgent is the population `summary.urgent` counts: somebody waiting
	// or a promise breaking. It exists because the strip's first figure had no
	// door of its own and opened the WHOLE queue — a count of 4 landing a
	// reader in a list of 30, which is the reading this filter closes.
	filterUrgent = briefapi.WorklistFilter("urgent")
)

// opensTheDeck says whether a filter is a request to see inside a folded group.
//
// A narrowing onto a FOLDABLE CATEGORY is. Answering "show me decisions" with
// the group a reader was trying to open is a door back to itself, which is the
// rule foldAndRepin states — and `system` folds too, so the Review verb on a
// broken automation lands here for exactly the same reason. That verb already
// had this bug once: it used to send every group to `decisions`, which filtered
// a system group's own failures out of view.
//
// The two link-only values are NOT that request, which is why this is a set
// rather than `narrowed`. Answering "what changed overnight" with a hundred
// alike rows the unfiltered page draws as one makes the door hold more than the
// count that sent the reader — the same disagreement in the other direction.
func opensTheDeck(filter string) bool {
	return foldableCategories[briefapi.WorklistItemCategory(filter)]
}

// The categories batchKeyOf can fold, and therefore the ones a reader can ask
// to see inside.
//
// A DELIBERATE SELECTION over the category enum, not a set that fell short of
// it: the other five carry no fold, so a filter naming one has no group to open
// and unfolding for it would skip a fold the unfiltered page applies.
//
// Spelled with the generated constants so the closed-vocabulary gate can read
// it. Written with this package's own short aliases the set was INVISIBLE to
// that gate — it recognises a vocabulary by its keys being contract constants —
// which is the quiet half of this kind of drift: the map is checked by nothing
// and reports no shortfall because nobody is counting.
var foldableCategories = map[briefapi.WorklistItemCategory]bool{
	briefapi.WorklistItemCategoryDecisions: true,
	briefapi.WorklistItemCategorySystem:    true,
}

// keepFiltered narrows the candidates to what one filter value asks for.
//
// Most values name a category and are a plain equality. Some are not, and they
// are here rather than in the caller because a filter that lives in two places
// is a filter that answers two things: the surface counting a population and the
// door narrowing to it must read ONE rule, which is the whole reason these two
// values exist.
//
// `changedSinceBrief` decides this one, and it may be absent. A row carries no
// flag when there was no run to compare against or when the row has no material
// moment to date, and absent is refused rather than kept: "the night saw this"
// and "there was no night" are different facts, and answering the whole queue to
// a reader who asked what changed would report a quiet morning as a busy one.
func keepFiltered(rows []ranked, want briefapi.WorklistFilter) []ranked {
	kept := make([]ranked, 0, len(rows))
	for _, row := range rows {
		if keepsRow(row, want) {
			kept = append(kept, row)
		}
	}
	return kept
}

func keepsRow(row ranked, want briefapi.WorklistFilter) bool {
	switch want {
	case briefapi.WorklistFilter("website_inquiries"):
		return websiteInquiry(row.item)
	case briefapi.WorklistFilterProspecting:
		return buildsPipeline(row.item) || row.item.Source == briefapi.WorklistItemSourceMeeting || row.item.Source == briefapi.WorklistItemSourceMeetingOutcome || row.item.Source == sourceMeetingFollowUp
	case briefapi.WorklistFilterLeads:
		return prospectingWork(row.item)
	case filterUrgent:
		// The row's OWN level, through the same predicate the summary counts
		// through. A pin is a reader's ordering preference and makes nothing
		// urgent, so pinning hygiene to the top of a morning must not grow the
		// figure OR the list it opens — and the two cannot drift, because there
		// is one spelling of "urgent" and this is a call to it.
		return urgentWork(row)
	case filterExceptDecisions:
		return !alreadyACard(row)
	case filterChangedSinceBrief:
		// The deck's own rows excluded, and not as a convenience: the strip that
		// counts this population counts it over the rows a decisions-drawing
		// surface is answerable for, so a row already on screen as a card is not
		// also named as news. A filter admitting them would open a longer queue
		// than the number that sent the reader — the defect, one layer down.
		return !alreadyACard(row) &&
			row.item.ChangedSinceBrief != nil && *row.item.ChangedSinceBrief
	default:
		return string(row.item.Category) == string(want)
	}
}

// alreadyACard says whether a decisions-drawing surface has already answered a
// row, so the complement above must leave it out.
//
// ONE test on the row's OWN source, matching the client exactly. The browser's
// spelling is `item.source !== "approval"` (frontend/src/features/brief/brief.sentence.ts),
// and the two obvious server-side readings are both wider:
//
//   - Category `decisions` includes an introduction request, which is not an
//     approval, so a category test dropped from the door a row the count kept.
//   - Walking a folded group's members drops a batch of approvals, whose own
//     source is `batch` — so the client keeps it and a members-walking server
//     would not. "Contains an approval" and "is an approval" are different
//     predicates, and only the second is the rule both sides run.
//
// A batch is therefore its own row here, which is also the honest reading: the
// deck draws approvals, and a group of them is a different row than the ones it
// stands for.
func alreadyACard(row ranked) bool {
	return row.item.Source == deckAnswers
}

// deckAnswers is the source a brief's decisions deck draws as cards.
//
// The client names the same constant beside its own filter, and the gate below
// holds the pair: two spellings of one exclusion drift the first time either
// side learns a new source.
const deckAnswers = briefapi.WorklistItemSource("approval")

func prospectingWork(item briefapi.WorklistItem) bool {
	return item.Source == sourceLeadResponse || item.Source == sourceTask && buildsPipeline(item)
}
