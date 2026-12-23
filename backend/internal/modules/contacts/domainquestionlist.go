// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/freemail"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// DomainQuestionLimit bounds the attention projection; the review route remains paged.
const DomainQuestionLimit = 100

type DomainQuestion struct {
	ID         ids.UUID
	Domain     string
	Reason     string
	ReasonCode string
	AskedAt    time.Time
	EvidenceAt *time.Time
	Deferred   bool
	Forward    *DomainForwardEvidence
	// Note is the site triage's own sentence on a vendor question, so the
	// reader sees why the machine called the domain a vendor.
	Note    string
	Context DomainQuestionContext
}

func (s *Store) OpenDomainQuestionsForOwner(ctx context.Context) ([]DomainQuestion, error) {
	rows, _, err := s.listReaderDomainQuestions(ctx, "", DomainQuestionLimit, false, "")
	return rows, err
}

// DomainQuestionsForOwner includes deferred questions so readers can restore them.
// A non-empty domain narrows the page to that one question.
func (s *Store) DomainQuestionsForOwner(ctx context.Context, cursor string, limit int, domain string) ([]DomainQuestion, storekit.Page, error) {
	// A value that is no domain matches no question, so the reply is the same
	// empty page a domain the reader does not hold gets.
	if base, ok := freemail.Hostname(domain); ok {
		domain = base
	}
	return s.listReaderDomainQuestions(ctx, cursor, limit, true, domain)
}

func (s *Store) listReaderDomainQuestions(ctx context.Context, cursor string, limit int, includeDeferred bool, domain string) ([]DomainQuestion, storekit.Page, error) {
	if err := auth.Require(ctx, entityCompany, principal.ActionRead); err != nil {
		return nil, storekit.Page{}, err
	}
	owner := actingHuman(ctx)
	if owner == nil {
		return nil, storekit.Page{}, apperrors.ErrPermissionDenied
	}
	limit = storekit.ClampLimit(&limit)
	var out []DomainQuestion
	err := s.db.Tx(ctx, func(tx pgx.Tx) error {
		var args []any
		bind := func(value any) int { args = append(args, value); return len(args) }
		arg := func(value any) string { return fmt.Sprintf("$%d", bind(value)) }
		ownerArg := arg(*owner) + "::uuid"
		identities, err := storekit.MailSeatIdentitiesSQL(ctx, tx, bind)
		if err != nil {
			return err
		}
		// One instant for the whole read, so the decider and the freshness
		// below agree on which mail is inside the horizon.
		asOf := s.clock()
		open, err := openQuestionForReaderSQL(ctx, "d.domain", ownerArg, identities, "newest.at", asOf, bind)
		if err != nil {
			return err
		}
		cutoff := arg(asOf) + "::timestamptz - make_interval(days => " + storekit.WaitingHorizonSQL(asOf, bind) + ")"
		candidates := readerQuestionDomainsSQL(storekit.RecentDirectMailSQL(identities, ownerArg, cutoff)) + `, questions AS MATERIALIZED (
 SELECT q.id,q.domain,q.pending_reason,q.created_at,q.evidence,q.candidate_company_id,q.site_unreadable FROM company_domain_disposition q
 WHERE q.pending_reason IS NOT NULL AND q.domain IN (
  SELECT array_to_string(labels[i:], '.') FROM hosts CROSS JOIN LATERAL generate_subscripts(labels, 1) i
 )
) `
		latest := newestVendorMailSQL(asOf, bind)
		deferred := `EXISTS (SELECT 1 FROM worklist_done wd WHERE wd.reader_id = ` + ownerArg + ` AND wd.source = 'domain_question' AND wd.row_id = d.domain AND newest.at <= wd.done_at)`
		// A literal: the reserved reason never varies, so it takes no bind.
		where := `d.pending_reason <> '` + PendingReservedDomain + `' AND ` + open + `
	  AND NOT EXISTS (SELECT 1 FROM capture_exclusion e WHERE e.kind = 'domain' AND e.value = d.domain
	   AND (e.scope = 'workspace' OR e.user_id = ` + ownerArg + `))`
		if !includeDeferred {
			where += ` AND NOT ` + deferred
		}
		if domain != "" {
			where += ` AND d.domain = ` + arg(domain)
		}
		if cursor != "" {
			after, err := storekit.DecodeCursor("domain_questions", cursor)
			if err != nil {
				return err
			}
			where += ` AND (d.created_at, d.id) > (` + arg(after.CreatedAt) + `, ` + arg(after.ID) + `)`
		}
		query := candidates + `SELECT d.id, d.domain, ` + domainPendingReason + `, d.pending_reason,
	  d.created_at, newest.at, COALESCE(d.evidence, ''), ` + deferred + `,
	  d.candidate_company_id, d.site_unreadable
	  FROM questions d ` + latest + ` WHERE ` + where + `
	  ORDER BY d.created_at, d.id LIMIT ` + arg(limit+1)
		var known map[string]domainQuestionEvidence
		out, known, err = scanDomainQuestionsTx(ctx, tx, query, args)
		if err != nil {
			return err
		}
		contexts, err := domainQuestionContextTx(ctx, tx, known, asOf)
		if err != nil {
			return err
		}
		for i := range out {
			out[i].Context = contexts[out[i].Domain]
		}
		return nil
	})
	if err != nil {
		return nil, storekit.Page{}, err
	}
	page := storekit.Page{HasMore: len(out) > limit}
	if page.HasMore {
		out = out[:limit]
		last := out[len(out)-1]
		page.NextCursor, err = storekit.EncodeCursor("domain_questions", last.AskedAt, last.ID)
	}
	return out, page, err
}

// scanDomainQuestionsTx reads the listed questions and, beside them, the
// stored evidence their context read needs.
func scanDomainQuestionsTx(ctx context.Context, tx pgx.Tx, query string, args []any) ([]DomainQuestion, map[string]domainQuestionEvidence, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var out []DomainQuestion
	known := map[string]domainQuestionEvidence{}
	for rows.Next() {
		var q DomainQuestion
		var evidence string
		var row domainQuestionEvidence
		if err := rows.Scan(&q.ID, &q.Domain, &q.Reason, &q.ReasonCode, &q.AskedAt, &q.EvidenceAt, &evidence, &q.Deferred,
			&row.nameTwin, &row.siteUnreadable); err != nil {
			return nil, nil, err
		}
		if q.ReasonCode == PendingVendorVerdict {
			q.Note = evidence
		}
		if q.ReasonCode == PendingForwardedIdentity {
			q.Forward = &DomainForwardEvidence{}
			if err := json.Unmarshal([]byte(evidence), q.Forward); err != nil {
				slog.WarnContext(ctx, "domain forwarding evidence could not be decoded", "domain", q.Domain, "err", err)
				q.Forward = nil
			}
		}
		row.reasonCode, row.redirectTarget = q.ReasonCode, redirectTargetOf(q.Forward)
		known[q.Domain] = row
		out = append(out, q)
	}
	return out, known, rows.Err()
}

// Match every parent of a sender host before testing who may decide. The
// materialized set keeps the correlated access checks after this reduction.
func readerQuestionDomainsSQL(recipientMail string) string {
	return `WITH direct_mail AS MATERIALIZED (` + recipientMail + `), hosts AS MATERIALIZED (
 SELECT DISTINCT string_to_array(sender.address_domain_folded, '.') AS labels
 FROM direct_mail
 JOIN activity_participant sender ON sender.activity_id = direct_mail.activity_id
 WHERE sender.role = 'from' AND sender.address_domain_folded IS NOT NULL
) `
}
