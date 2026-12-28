// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// Captured mail and meetings share deal attribution. Existing links are kept.
// Meetings never follow a mail thread or ask a colleague to choose a deal.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// DealCandidates is what the rule chooses a deal by: the open deals, and
// whether the company also has a project in delivery. compose injects it from
// the deals and projects modules.
type DealCandidates interface {
	OpenDeals
	// CompanyHasDeliveringProject answers whether the company is on a project
	// in delivery that the deciding seat may read. Such mail can reach the one
	// open deal by mistake.
	CompanyHasDeliveringProject(ctx context.Context, tx pgx.Tx, companyID ids.UUID) (bool, error)
}

// OpenDeals reads the open deals the rule chooses among. Each read answers at
// most two ids, because the rule only asks "only one?". It takes the caller's
// transaction for the reason ProjectKeyMatcher does.
type OpenDeals interface {
	OpenDealsOfProject(ctx context.Context, tx pgx.Tx, projectID ids.UUID) ([]ids.UUID, error)
	OpenDealsOfCompany(ctx context.Context, tx pgx.Tx, companyID ids.UUID) ([]ids.UUID, error)
	// OpenDealsWithStakeholders is the company's open deals on which one of
	// contacts is a stakeholder.
	OpenDealsWithStakeholders(ctx context.Context, tx pgx.Tx, companyID ids.UUID, contacts []ids.UUID) ([]ids.UUID, error)
	// OpenDealsOfStakeholders is up to limit open deals, at any company, on
	// which one of contacts is a stakeholder.
	OpenDealsOfStakeholders(ctx context.Context, tx pgx.Tx, contacts []ids.UUID, limit int) ([]ids.UUID, error)
	// OpenDealsOfCompanyUpTo is up to limit open deals of one company, the
	// candidates a topic check weighs for an ambiguous mail.
	OpenDealsOfCompanyUpTo(ctx context.Context, tx pgx.Tx, companyID ids.UUID, limit int) ([]ids.UUID, error)
	// IsOpenDealOfCompanies and IsOpenDealOfProject answer membership, which
	// the two-id reads above cannot: a deal is open on the company whatever its id.
	IsOpenDealOfCompanies(ctx context.Context, tx pgx.Tx, deal ids.UUID, companies []ids.UUID) (bool, error)
	IsOpenDealOfProject(ctx context.Context, tx pgx.Tx, deal, project ids.UUID) (bool, error)
	// IsOpenDeal answers whether the deal is open and readable by the seat,
	// within the filing's admit scope, whatever company or project it is on.
	IsOpenDeal(ctx context.Context, tx pgx.Tx, deal ids.UUID) (bool, error)
}

// WhichDeal is a mail the rule could not place on one deal of the company or
// project it belongs to.
type WhichDeal struct {
	ActivityID ids.ActivityID
	// CompanyID is the one company the mail belongs to; zero when the question
	// came from a project with several open deals.
	CompanyID ids.UUID
	ProjectID ids.UUID
	// StakeholderIDs are the mail's contacts when the question came from their
	// seats on deals at other companies. Beside a CompanyID, they are the proven
	// participants whose seats elsewhere joined the company's deals.
	StakeholderIDs []ids.UUID
	// Deals is the eligible set the question offers, the one the topic check
	// weighs, less the deals a colleague declined. A question about a project
	// leaves it to the asker, which reads the project's deals.
	Deals []ids.UUID
}

// AskWhichDeal raises the one disambiguation for a mail, in the rule's
// transaction. It decides who may be asked and asks nobody when no one is
// evidenced.
type AskWhichDeal func(ctx context.Context, tx pgx.Tx, q WhichDeal) error

// DealAttribution is the rule's seams. A nil Candidates or Filer turns the
// rule off; a nil Ask places mail and asks nobody; a nil Check files no
// suggested deal.
type DealAttribution struct {
	Candidates DealCandidates
	Ask        AskWhichDeal
	Filer      DealFiler
	Check      DealTopicCheck
	// Hooks are the extension hooks. The zero value is none.
	Hooks MailHooks
}

// WithDealAttribution returns a copy that files captured mail under its deal.
func (s *Sink) WithDealAttribution(attribution DealAttribution) *Sink {
	c := *s
	c.deals = attribution
	return &c
}

// DealOutcome names what the rule concluded for one mail.
type DealOutcome string

// The outcomes, from "nothing to decide" to "linked".
const (
	DealNotMail          DealOutcome = "not_mail"
	DealAlreadyFiled     DealOutcome = "already_filed"
	DealLinked           DealOutcome = "linked"
	DealNotWritable      DealOutcome = "not_writable"
	DealNone             DealOutcome = "none"
	DealAmbiguous        DealOutcome = "ambiguous"
	DealConflictingFirms DealOutcome = "conflicting_companies"
	// DealHookFailed is a mail an extension hook failed on. It decided nothing,
	// so no link is written or taken back and a later pass asks again.
	DealHookFailed DealOutcome = "hook_failed"
)

// DealVerdict is the rule's answer. Deal is set only for DealLinked, and
// Question only for DealAmbiguous. Basis is the rung that decided, and
// Candidates the deals a topic check weighs for a suggestion. Relevance is the
// topic check's mark on a deal it confirmed, empty when no check answered.
type DealVerdict struct {
	Outcome    DealOutcome
	Deal       ids.UUID
	Question   WhichDeal
	Basis      DealBasis
	Candidates []ids.UUID
	// Hooks are the extension changes behind this verdict, for the record.
	Hooks     []HookChange
	Relevance string
	// SelfVerified is set only on a hook's answer. The unit found the deal
	// through a reference of its own, so core skips the company reach check.
	SelfVerified bool
}

// dealFiling is who decides and who writes. Live capture is both. The repair
// decides with the capturing mailbox's scope and writes as its own actor. The
// reason goes in evidence, so the audit row names who really wrote.
type dealFiling struct {
	decider, writer context.Context
	evidence        map[string]any
	filer           DealFiler
	hooks           MailHooks
	topic           *dealTopicState
	// admit is one closed deal the filing may still write to; zero for none.
	admit ids.UUID
}

// fileOnDeal locks the activity row first, as the human relink locks it
// (activities.relinkActivityRow). Deal links have no one-per-activity index.
// Without the lock, a relink between the guard and the insert leaves two.
//
// A suggested deal still to be checked comes back as a question and writes
// nothing; the caller asks it and files again (checkedFiling).
func fileOnDeal(f dealFiling, tx pgx.Tx, activityID ids.ActivityID, candidates DealCandidates, ask AskWhichDeal) (DealVerdict, *topicQuestion, error) {
	verdict, question, err := fileOnDealRule(f, tx, activityID, candidates, ask)
	if err == nil && question == nil {
		err = recordFiling(f.writer, tx, activityID, verdict, "")
	}
	return verdict, question, err
}

func fileOnDealRule(f dealFiling, tx pgx.Tx, activityID ids.ActivityID, candidates DealCandidates, ask AskWhichDeal) (DealVerdict, *topicQuestion, error) {
	if live, err := lockForDeal(f.writer, tx, activityID); err != nil || !live {
		return DealVerdict{Outcome: DealNone}, nil, err
	}
	facts, err := readDealFacts(f.decider, tx, activityID, false, f.hooks)
	if err != nil || facts.outcome != "" {
		return DealVerdict{Outcome: facts.outcome, Hooks: facts.hooks}, nil, err
	}
	verdict, question, err := decideFiling(f, tx, facts, candidates)
	if err != nil || question != nil {
		return verdict, question, err
	}
	switch verdict.Outcome {
	case DealLinked:
		written, err := linkActivityToDeal(f, tx, activityID, verdict.Deal, candidates)
		if err != nil || written != DealLinked {
			return DealVerdict{Outcome: written, Basis: verdict.Basis}, nil, err
		}
	case DealAmbiguous:
		verdict.Question.ActivityID = activityID
		if verdict.Question.ProjectID.IsZero() {
			verdict.Question.Deals = verdict.Candidates
		}
		if ask != nil && !facts.meeting {
			if err := ask(f.decider, tx, verdict.Question); err != nil {
				return DealVerdict{}, nil, err
			}
		}
	}
	return verdict, nil, rememberTopicAnswer(f, tx, activityID)
}

// rememberTopicAnswer stamps the memo once the check has answered, so the
// hourly passes do not ask the same question again. An abstention is not
// remembered: the next pass asks.
func rememberTopicAnswer(f dealFiling, tx pgx.Tx, activityID ids.ActivityID) error {
	if f.topic == nil || f.topic.answer == nil || !f.topic.answer.answered {
		return nil
	}
	return f.filer.StampDealTopic(f.writer, tx, activityID, f.topic.answer.digest)
}

func lockForDeal(ctx context.Context, tx pgx.Tx, activityID ids.ActivityID) (bool, error) {
	if _, err := storekit.LockRow(ctx, tx, "activity", activityID.UUID, storekit.LiveOnly); err != nil {
		if errors.Is(err, apperrors.ErrNotFound) {
			return false, nil
		}
		return false, fmt.Errorf("capture: locking the activity to file under a deal: %w", err)
	}
	return true, nil
}

// attributeDeal runs the rule after the capture committed, on attributeProject's
// terms. It runs in its own transactions, with any topic check between them,
// on every capture, so the next one retries a fault. A fault is logged.
func (s *Sink) attributeDeal(ctx context.Context, rec connector.NormalizedRecord, ref datasource.EntityRef) {
	if s.deals.Candidates == nil || s.deals.Filer == nil || ref.Type != datasource.EntityActivity {
		return
	}
	if fields, ok := rec.Fields.(ActivityFields); !ok || !dealActivityKind(fields.Kind) {
		return
	}
	if _, err := FileOnDealChecked(ctx, s.db, ids.From[ids.ActivityKind](ref.ID), s.deals); err != nil {
		s.logDealAttributionFault(ctx, rec, err)
	}
}

// logDealAttributionFault records a failed deal step in system_log, on its own
// transaction because the step's own one rolled back.
func (s *Sink) logDealAttributionFault(ctx context.Context, rec connector.NormalizedRecord, cause error) {
	detail := map[string]any{
		fieldReason:       "deal_attribution_failed",
		fieldSourceSystem: rec.NaturalKey.SourceSystem,
		fieldSourceID:     rec.NaturalKey.SourceID,
		fieldError:        cause.Error(),
	}
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		_, logErr := storekit.LogSystem(ctx, tx, "capture_deal_attribution_fault", detail)
		return logErr
	})
	if err != nil {
		slog.ErrorContext(ctx, "capture: recording the deal-attribution fault", "err", err, "cause", cause)
	}
}
