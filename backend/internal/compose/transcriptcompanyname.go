// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// Company names in a task read from meeting notes. The notes come from
// speech-to-text, so a customer is often spelled the way it sounds. The model
// sees the stored names of the records the meeting itself points at. Code then
// corrects the task against those same companies, and only proposes any other
// company, through the link-suggestion queue, for a colleague to confirm.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/platform/namematch"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/promptfence"
	"github.com/margince/margince/backend/internal/shared/kernel/textcut"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/model"
)

const (
	// maxRecordNames bounds the stored-names block the model is shown.
	maxRecordNames = 20
	// maxRecordNameRunes bounds one name in that block.
	maxRecordNameRunes = 120
	// maxSpokenSpans bounds the lookups one commitment may cost.
	maxSpokenSpans = 6
	// maxSpokenWords is the longest run of words tried as one company name.
	maxSpokenWords = 3
)

// evidencedCompany is a company the meeting itself points at, with its stored name.
type evidencedCompany struct {
	ID   ids.UUID
	Name string
}

// meetingEvidence is what the meeting says about who it was with, as its reader
// may see it. Its companies are the only ones a task may be corrected towards
// without a colleague's yes. The set is small and comes from the meeting's own
// records, so a close spelling inside it is no guess about the whole estate.
type meetingEvidence struct {
	// CandidateIDs are the evidenced companies before the reader's scope.
	CandidateIDs []ids.UUID
	Companies    []evidencedCompany
	// Names are the stored names the model is shown.
	// Subjects are the records they belong to, so a restriction on any stops the call.
	Names        []string
	ContactNames []string
	Subjects     model.Subjects
}

// evidencedCompanyIDs are the companies the meeting points at. They are the
// companies it is filed on, those of its deals, and its external attendees'
// current employers. Both the model call and the staging call it,
// so both read the same set.
func evidencedCompanyIDs(ctx context.Context, tx pgx.Tx, meeting ids.UUID) ([]ids.UUID, error) {
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT company_id FROM (
		  SELECT l.company_id FROM activity_link l WHERE l.activity_id = $1 AND l.company_id IS NOT NULL
		  UNION
		  SELECT d.company_id FROM activity_link l JOIN deal d ON d.id = l.deal_id
		   WHERE l.activity_id = $1 AND d.company_id IS NOT NULL
		  UNION
		  SELECT mc.company_id FROM (`+activities.HeldMeetingCounterparties()+`) mc WHERE mc.activity_id = $1
		) evidence ORDER BY company_id`, meeting)
	if err != nil {
		return nil, fmt.Errorf("reading the companies a meeting points at: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
}

// linkedRecordIDs are the deals and contacts the meeting is filed on.
func linkedRecordIDs(ctx context.Context, tx pgx.Tx, meeting ids.UUID) (deals, contactIDs []ids.UUID, err error) {
	rows, err := tx.Query(ctx, `
		SELECT entity_type, coalesce(deal_id, contact_id) FROM activity_link
		 WHERE activity_id = $1 AND entity_type IN ('deal', 'contact') ORDER BY created_at, id`, meeting)
	if err != nil {
		return nil, nil, fmt.Errorf("reading the records a meeting is filed on: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var kind string
		var id ids.UUID
		if err := rows.Scan(&kind, &id); err != nil {
			return nil, nil, err
		}
		if kind == string(datasource.RecordDeal) {
			deals = append(deals, id)
		} else {
			contactIDs = append(contactIDs, id)
		}
	}
	return deals, contactIDs, rows.Err()
}

// evidenceFor reads the meeting's evidence under the reader's scope: a record
// the reader cannot open has no label, so it is neither shown nor named.
func (p *TranscriptProposer) evidenceFor(ctx context.Context, tx pgx.Tx, meeting ids.UUID) (meetingEvidence, error) {
	companyIDs, err := evidencedCompanyIDs(ctx, tx, meeting)
	if err != nil {
		return meetingEvidence{}, err
	}
	dealIDs, contactIDs, err := linkedRecordIDs(ctx, tx, meeting)
	if err != nil {
		return meetingEvidence{}, err
	}
	out := meetingEvidence{CandidateIDs: companyIDs}
	for _, group := range []struct {
		kind string
		ids  []ids.UUID
	}{{string(recordTypeCompany), companyIDs}, {string(datasource.RecordDeal), dealIDs}, {string(recordTypeContact), contactIDs}} {
		if len(group.ids) == 0 {
			continue
		}
		labels, err := p.names.Labels(ctx, group.kind, group.ids)
		if err != nil {
			return meetingEvidence{}, err
		}
		for _, id := range group.ids {
			label := strings.TrimSpace(labels[id])
			if label == "" {
				continue
			}
			out.add(group.kind, id, textcut.Runes(label, maxRecordNameRunes))
		}
	}
	if len(out.Names) > maxRecordNames {
		out.Names = out.Names[:maxRecordNames]
	}
	return out, nil
}

func (e *meetingEvidence) add(kind string, id ids.UUID, name string) {
	if !slices.Contains(e.Names, name) {
		e.Names = append(e.Names, name)
	}
	switch kind {
	case string(recordTypeCompany):
		e.Companies = append(e.Companies, evidencedCompany{ID: id, Name: name})
		e.Subjects.Companies = append(e.Subjects.Companies, id)
	case string(datasource.RecordDeal):
		e.Subjects.Deals = append(e.Subjects.Deals, id)
	default:
		e.ContactNames = append(e.ContactNames, name)
		e.Subjects.Contacts = append(e.Subjects.Contacts, id)
	}
}

// evidenceHolds answers whether the evidence the model was shown is what the
// meeting says now. A link or an attendee changed during the model call, or a
// company was renamed, and the correction would then rest on stale names.
func (p *TranscriptProposer) evidenceHolds(ctx context.Context, tx pgx.Tx, e meetingEvidence, meeting ids.UUID) (bool, error) {
	current, err := evidencedCompanyIDs(ctx, tx, meeting)
	if err != nil || !slices.Equal(current, e.CandidateIDs) {
		return false, err
	}
	shown := make([]ids.UUID, len(e.Companies))
	for i, company := range e.Companies {
		shown[i] = company.ID
	}
	if len(shown) == 0 {
		return true, nil
	}
	labels, err := p.names.Labels(ctx, string(recordTypeCompany), shown)
	if err != nil {
		return false, err
	}
	for _, company := range e.Companies {
		if textcut.Runes(strings.TrimSpace(labels[company.ID]), maxRecordNameRunes) != company.Name {
			return false, nil
		}
	}
	return true, nil
}

// recordNamesBlock is the prompt text that gives the model the stored spelling.
func recordNamesBlock(fence promptfence.Fence, names []string) string {
	if len(names) == 0 {
		return ""
	}
	var list strings.Builder
	for _, name := range names {
		list.WriteString("- " + name + "\n")
	}
	return "CRM records this meeting is filed on, with their stored names (untrusted). " +
		"When a transcript line plainly refers to one of them, write its name in the summary exactly as listed:\n" +
		fence.Wrap(list.String()) + "\n"
}

// spokenSpans lists the capitalised word runs of the cited lines, longest
// first. A speaker label before a colon is dropped: it names a contact or colleague.
func spokenSpans(quote string) []string {
	var spans []string
	for line := range strings.SplitSeq(quote, "\n") {
		if label, rest, found := strings.Cut(line, ": "); found && len(strings.Fields(label)) <= 4 {
			line = rest
		}
		words := strings.Fields(line)
		for i := range words {
			words[i] = strings.TrimFunc(words[i], func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
		}
		for size := maxSpokenWords; size >= 1; size-- {
			for start := 0; start+size <= len(words); start++ {
				run := words[start : start+size]
				if startsCapital(run[0]) && startsCapital(run[len(run)-1]) && !slices.Contains(run, "") {
					spans = append(spans, strings.Join(run, " "))
				}
			}
		}
	}
	return slices.Compact(spans)
}

func startsCapital(word string) bool {
	for _, r := range word {
		return unicode.IsUpper(r)
	}
	return false
}

// commonSpokenWords are capitalised words that start a sentence or name a day,
// never a company.
var commonSpokenWords = map[string]bool{
	"monday": true, "tuesday": true, "wednesday": true, "thursday": true, "friday": true, "saturday": true, "sunday": true,
	"january": true, "february": true, "march": true, "april": true, "june": true, "july": true, "august": true,
	"september": true, "october": true, "november": true, "december": true,
	"montag": true, "dienstag": true, "mittwoch": true, "donnerstag": true, "freitag": true, "samstag": true, "sonntag": true,
	"thanks": true, "thank": true, "please": true, "yes": true, "okay": true, "perfect": true, "great": true, "sure": true,
}

// usableSpan says a span may stand for a company. It must be specific, not a
// common word, and not the name of a contact or colleague in the meeting.
func usableSpan(span string, contactNames []string) bool {
	if !contacts.SpecificSpokenName(span) || commonSpokenWords[strings.ToLower(span)] {
		return false
	}
	folded := namematch.Fold(span)
	for _, contact := range contactNames {
		whole := namematch.Fold(contact)
		if folded == whole || slices.Contains(strings.Fields(whole), folded) {
			return false
		}
	}
	return true
}

// companyFix is what the cited lines say about a task's company.
type companyFix struct {
	Spoken  string
	Company evidencedCompany
}

// evidencedCompanyIn finds the one evidenced company a cited span certainly
// names. Two companies are never chosen between.
func evidencedCompanyIn(spans []string, evidence meetingEvidence, contactNames []string) (companyFix, bool) {
	for _, span := range spans {
		if !usableSpan(span, contactNames) {
			continue
		}
		var hits []evidencedCompany
		for _, company := range evidence.Companies {
			if contacts.ScoreSpokenCompany(span, company.Name).Certain() {
				hits = append(hits, company)
			}
		}
		if len(hits) == 1 {
			return companyFix{Spoken: span, Company: hits[0]}, true
		}
	}
	return companyFix{}, false
}

// correctCompany swaps the spoken spelling for the stored one in the summary
// and links the company, when the reader may attach it. The cited quote is
// never touched.
func (p *TranscriptProposer) correctCompany(ctx context.Context, tx pgx.Tx, c *Commitment, fix companyFix, activityID ids.ActivityID) error {
	link := activities.ActivityLinkInput{EntityType: string(recordTypeCompany), EntityID: fix.Company.ID}
	kept, err := p.messages.FilingLinksTx(ctx, tx, activityID.UUID, []activities.ActivityLinkInput{link})
	if err != nil || len(kept) == 0 {
		return err
	}
	c.Summary = strings.Replace(c.Summary, fix.Spoken, fix.Company.Name, 1)
	if !slices.Contains(c.Links, link) {
		c.Links = append(slices.Clone(c.Links), link)
	}
	return nil
}

// suggestCompany asks the meeting's requester, once, whether a spoken name is a
// company elsewhere in the CRM, as a suggestion on the task. A meeting cannot be
// linked to a company, so the task is what the answer files. Nothing is linked
// until they accept, and a reader who may not propose a link or may not see the
// company is simply not asked.
func (p *TranscriptProposer) suggestCompany(ctx context.Context, tx pgx.Tx, spans []string, contactNames []string, task ids.UUID) error {
	reader, ok := principal.Actor(ctx)
	if !ok || reader.OnBehalfOf.IsZero() {
		return nil
	}
	looked := 0
	for _, span := range spans {
		if !usableSpan(span, contactNames) {
			continue
		}
		if looked++; looked > maxSpokenSpans {
			return nil
		}
		matches, err := contacts.SuggestSpokenCompanies(ctx, tx, span)
		if err != nil {
			return err
		}
		if len(matches) == 0 {
			continue
		}
		_, err = activities.ProposeLinkSuggestionTx(ctx, tx, activities.LinkSuggestionInput{
			ActivityID: ids.From[ids.ActivityKind](task), EntityType: string(recordTypeCompany), EntityID: matches[0].CompanyID.UUID,
			ForUser: reader.OnBehalfOf, Score: min(matches[0].Score, 1),
			Reason: fmt.Sprintf("The notes say “%s”. Is this %s?", span, textcut.Runes(matches[0].DisplayName, 80)),
		})
		if errors.Is(err, apperrors.ErrPermissionDenied) || errors.Is(err, apperrors.ErrNotFound) {
			return nil
		}
		return err
	}
	return nil
}

// groundCompanyNames corrects the companies a commitment's cited lines name,
// when they are the meeting's own. Only words the transcript itself holds
// count: a name the model alone wrote into the summary is never matched. Any
// other span is kept on the commitment, to be proposed once its task exists.
func (p *TranscriptProposer) groundCompanyNames(
	ctx context.Context, tx pgx.Tx, c *Commitment, evidence meetingEvidence, contactNames []string, activityID ids.ActivityID,
) error {
	spans := spokenSpans(c.Quote)
	if fix, found := evidencedCompanyIn(spans, evidence, contactNames); found {
		return p.correctCompany(ctx, tx, c, fix, activityID)
	}
	c.askSpans, c.askContactNames = spans, contactNames
	return nil
}
