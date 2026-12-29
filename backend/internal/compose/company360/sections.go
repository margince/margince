// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

// The vocabulary every section read shares — the per-section row cap, the
// truncation flag, and the two row-scope predicates — plus the next-steps
// section itself. The larger sections live one concept per file
// (contacts.go, deals.go, collections.go).
//
// Every section prunes to the caller's row scope with the same
// platform/auth predicates the module lists use, so a section can never
// out-see the dedicated endpoint it summarizes.

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	companiesapi "github.com/margince/margince/backend/internal/contracts/companies"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/systemtext"
	"github.com/margince/margince/backend/internal/shared/kernel/textlang"
)

// sectionLimit is how many rows of a nested collection one 360 carries.
// The section is a summary with a "there is more" flag, not a paging
// surface: follow-up pages come from the dedicated endpoint for that
// collection, which owns the cursor vocabulary.
const sectionLimit = 25

// truncate cuts a section to sectionLimit and reports whether it had to.
func truncate[T any](rows []T) ([]T, commonapi.PageInfo) {
	if len(rows) > sectionLimit {
		return rows[:sectionLimit], commonapi.PageInfo{HasMore: true}
	}
	return rows, commonapi.PageInfo{HasMore: false}
}

// scopeAll is the predicate an unbounded (admin) caller gets: the SQL
// that embeds a row-scope clause then needs only one spelling.
const scopeAll = "TRUE"

// scopeClause resolves one object's row-scope predicate for the caller,
// answering scopeAll for an unbounded caller.
func scopeClause(ctx context.Context, object, alias string, arg func(any) int) (string, error) {
	clause, err := auth.ScopeClauseFor(ctx, object, alias, arg)
	if err != nil {
		return "", err
	}
	if clause == "" {
		return scopeAll, nil
	}
	return clause, nil
}

// companyDealScope is scopeClause for the deals read under one company, as
// alias d. Such a read pairs each deal with the account through
// deal.company_id. A caller whose role masks that reference reads no deal
// through the account, because the pairing is what the mask withholds.
func companyDealScope(ctx context.Context, tx pgx.Tx, arg func(any) int) (string, error) {
	scope, err := scopeClause(ctx, "deal", "d", arg)
	if err != nil {
		return "", err
	}
	paired, masked, err := auth.MaskExcludedClause(ctx, tx, "deal", "company_id", "d", arg)
	if err != nil || !masked {
		return scope, err
	}
	return "(" + scope + ") AND (" + paired + ")", nil
}

// edgeAlias is the alias every statement in this package gives the
// relationship table. Named rather than passed, because it is a property of how
// these statements are written and not a choice a caller makes — and a caller
// free to pass a different one could bound the wrong table.
const edgeAlias = "r"

// edgeScope resolves the relationship edge's READ admission and its row bound
// together, in the one spelling platform/auth owns, answering scopeAll for an
// unbounded caller.
//
// It is the edge's own gate and not a second reading of its endpoints': an edge
// discloses the two records it names AS A PAIR, so a caller holding both
// endpoint grants may still be refused the edge. A denial returns
// apperrors.ErrPermissionDenied unchanged, which is what lets the graph's group
// loop NAME the omission in groups_omitted rather than fail the whole card.
func edgeScope(ctx context.Context, arg func(any) int) (string, error) {
	clause, err := auth.EdgeReadScope(ctx, edgeAlias, arg)
	if err != nil {
		return "", err
	}
	if clause == "" {
		return scopeAll, nil
	}
	return clause, nil
}

// linkScope resolves "this activity_link row points at a record the caller
// can read" for one table alias, answering scopeAll for an unbounded caller.
func linkScope(ctx context.Context, alias string, arg func(any) int) (string, error) {
	clause, err := auth.LinkTargetReadableClause(ctx, alias, arg)
	if err != nil {
		return "", err
	}
	if clause == "" {
		return scopeAll, nil
	}
	return clause, nil
}

// nextStepsSection reads the account's open tasks in the order a rep works
// them: overdue first, then dated, then undated, and among tasks sharing a
// date the one that has waited longest. That last tie-break is what makes
// this list agree with the contact page's (contact360's byUrgency): the same
// two promises must not swap places depending on which record you opened
// them from, and without it each list fell back to its own id order. A task reaches the
// account through any of its links — the task itself, its deal, or the
// contact it is about — which is why the reachability test is an EXISTS
// over all three arms rather than one join.
//
// The two linked ids it reports carry their OWN row scope. Task visibility
// is an any-link rule, so a task reachable through a visible contact would
// otherwise hand back the id of a deal the caller may not read — the task
// is theirs to see, the colleague's deal is not.
func nextStepsSection(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, now time.Time, opts AssembleOptions) ([]companiesapi.Company360NextStep, commonapi.PageInfo, []taskSource, error) {
	steps, page, _, sources, err := readNextSteps(ctx, tx, companyID, now, opts, sectionLimit, false)
	return steps, page, sources, err
}

// openTaskPromises reads the account's open tasks for the moment card, up to a
// bound wide enough that the ranking is not decided by where the read stopped,
// each paired with when it was filed.
//
// Held by: TestATaskCarriesTheMomentItWasFiled (moment_test.go), which fails
// when a task reaches the ranking without its filing moment.
//
// A SEPARATE CALL, not the section's rows. The section shows a PAGE — the
// twenty-five earliest deadlines — and the moment card RANKS over the set,
// asking which promise slipped most recently. Those two disagree exactly where
// it matters: on an account with twenty-six overdue tasks the page holds the
// oldest twenty-five, and the one that slipped yesterday, which is the one
// still worth rescuing, is the row that fell off.
//
// The filing moment travels because it breaks ties between two promises sharing
// a due date. The wire contract does not carry it — the account's task list does
// not show when a task was filed — so it rides beside the rows rather than
// widening a payload with a field no client renders.
//
// SYSTEM-MINTED TASKS ARE NOT PROMISES, so this read excludes them and the
// task list keeps them. A check-in or renewal reminder the clock minted is
// the product nudging the reader; rendering it as "You owe them" tells the
// reader they made a promise nobody made. Excluded in the statement rather
// than after it, so that a page of overdue reminders cannot crowd a genuine
// promise out of the bound. The contact page's promise rungs and the
// review_commitments sweep hold the same line (contact360's owedPromises,
// activities' ExcludeSystemMinted), so no two surfaces disagree about what
// is owed.
func openTaskPromises(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, now time.Time, opts AssembleOptions, limit int) ([]companiesapi.Company360NextStep, []time.Time, error) {
	steps, _, filed, _, err := readNextSteps(ctx, tx, companyID, now, opts, limit, true)
	return steps, filed, err
}

// hiddenNextStepsExist reports whether an open task of the account lies outside
// the caller's activity row scope. The section's statement filters on that
// scope. Without this check a hidden task reads as no task. Then "what is
// open" would answer from a list that looks whole.
func hiddenNextStepsExist(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, now time.Time, opts AssembleOptions) (bool, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	companyPos := arg(companyID)
	activityScope, err := activities.CompanyActivityContentClause(ctx, tx, companyID, arg)
	if err != nil {
		return false, err
	}
	if activityScope == "" {
		return false, nil
	}
	identities, err := storekit.MailSeatIdentitiesSQL(ctx, tx, arg)
	if err != nil {
		return false, err
	}
	current := activities.CurrentTaskClause("a", now, identities, arg)
	var hidden bool
	query := fmt.Sprintf(`
		SELECT EXISTS (
		  SELECT 1 FROM activity a
		  WHERE a.kind = 'task' AND NOT a.is_done AND a.archived_at IS NULL
		    AND NOT coalesce((%s), false) AND %s AND %s%s)`,
		activityScope, activities.CompanyLinkedActivityExists(companyPos), current,
		opts.projectScope(arg))
	err = tx.QueryRow(ctx, query, args...).Scan(&hidden)
	return hidden, err
}

// readNextSteps is the read both callers share: same statement, same gates,
// same scan. Two things move per caller: the bound, which the cut honours —
// the promise read's wide cap and the section's page are different bounds,
// and cutting both at the page's is how the row that mattered falls off —
// and whether system-minted rows are excluded. The filing moments come back
// for the caller that ranks on them.
func readNextSteps(ctx context.Context, tx pgx.Tx, companyID ids.CompanyID, now time.Time, opts AssembleOptions, limit int, promisesOnly bool) ([]companiesapi.Company360NextStep, commonapi.PageInfo, []time.Time, []taskSource, error) {
	var args []any
	arg := func(v any) int { args = append(args, v); return len(args) }
	companyPos := arg(companyID)
	activityScope, err := activities.CompanyActivityContentClause(ctx, tx, companyID, arg)
	if err != nil {
		return nil, commonapi.PageInfo{}, nil, nil, err
	}
	if activityScope == "" {
		activityScope = scopeAll
	}
	// Two renderings of the same predicate, one per sub-select alias. Each
	// registers its own bind positions through arg(), which is why they are
	// built rather than string-substituted from one another.
	linkVisible, err := linkScope(ctx, "dl", arg)
	if err != nil {
		return nil, commonapi.PageInfo{}, nil, nil, err
	}
	contactVisible, err := linkScope(ctx, "pl", arg)
	if err != nil {
		return nil, commonapi.PageInfo{}, nil, nil, err
	}
	identities, err := storekit.MailSeatIdentitiesSQL(ctx, tx, arg)
	if err != nil {
		return nil, commonapi.PageInfo{}, nil, nil, err
	}
	extra := " AND " + activities.CurrentTaskClause("a", now, identities, arg)
	if promisesOnly {
		extra += " AND " + activities.NotSystemMinted("a")
	}
	nowPos := arg(now)
	query := fmt.Sprintf(`
		SELECT a.id, coalesce(a.subject, ''), a.system_text, a.body, `+storekit.TaskDueSQL("a")+`, a.due_has_time, a.assignee_id, coalesce(u.display_name, ''), a.occurred_at, a.version,
		       a.source_activity_id, coalesce(a.source_system, ''),
		       (SELECT dl.deal_id FROM activity_link dl
		         WHERE dl.activity_id = a.id AND dl.entity_type = 'deal' AND %[3]s
		         ORDER BY dl.id LIMIT 1),
		       (SELECT pl.contact_id FROM activity_link pl
		         WHERE pl.activity_id = a.id AND pl.entity_type = 'contact' AND %[4]s
		         ORDER BY pl.id LIMIT 1), `+storekit.IntentWireSQL("a", "due")+`,
		       coalesce(`+storekit.TaskDueBeforeSQL("a", "$%[9]d")+`, false), `+storekit.TaskTypeSQL("a")+`
		FROM activity a
		LEFT JOIN app_user u ON u.id = a.assignee_id AND %[8]s
		WHERE a.kind = 'task' AND NOT a.is_done AND a.archived_at IS NULL AND %[1]s
		  AND %[2]s%[6]s%[7]s
		ORDER BY (`+storekit.TaskDueSQL("a")+` IS NULL), `+storekit.TaskDueOrderSQL("a")+`, a.occurred_at, a.id
		LIMIT %[5]d`,
		activityScope, activities.CompanyLinkedActivityExists(companyPos), linkVisible, contactVisible, limit+1,
		opts.projectScope(arg)+opts.recipientTaskScope(arg), extra, identity.LiveMemberSQL("u"), nowPos)
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, commonapi.PageInfo{}, nil, nil, err
	}
	reader := systemtext.Locale(ctx)
	var filed []time.Time
	var sources []taskSource
	steps, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (companiesapi.Company360NextStep, error) {
		step, occurredAt, source, err := scanNextStep(row, reader)
		filed = append(filed, occurredAt)
		sources = append(sources, source)
		return step, err
	})
	if err != nil {
		return nil, commonapi.PageInfo{}, nil, nil, err
	}
	// Overdue leads by construction: the SQL orders dated before undated and
	// earliest first, and overdue is exactly "dated before now".
	page := commonapi.PageInfo{HasMore: len(steps) > limit}
	if len(steps) > limit {
		// Drop the sentinel row the +1 fetched; the filing moments and sources
		// have to lose the same one or the slices stop lining up.
		steps = steps[:limit]
		filed = filed[:limit]
		sources = sources[:limit]
	}
	if steps == nil {
		steps = []companiesapi.Company360NextStep{}
	}
	return steps, page, filed, sources, nil
}

// scanNextStep reads one task row of the account's next steps: the row the wire
// carries, when it was filed, and where its promise came from.
func scanNextStep(row pgx.CollectableRow, reader textlang.Lang) (companiesapi.Company360NextStep, time.Time, taskSource, error) {
	var step companiesapi.Company360NextStep
	var written *systemtext.Message
	var id ids.UUID
	var assignee, dealID, contactID *ids.UUID
	var assigneeName string
	// Read only to order by. The account's task list does not show when a task
	// was filed. Two tasks due the same day still rank as on the contact page,
	// where the older one leads.
	var occurredAt time.Time
	// The version the row's own tick and snooze write with, read here rather
	// than fetched per press. Fetching it first would be two round trips for one
	// click, and the version found could already be the wrong one.
	var version int64
	var source taskSource
	var dueHasTime bool
	var taskType string
	if err := row.Scan(&id, &step.Subject, &written, &step.Body, &step.DueAt, &dueHasTime, &assignee, &assigneeName, &occurredAt, &version,
		&source.activity, &source.system, &dealID, &contactID, &step.DueIntent, &step.Overdue, &taskType); err != nil {
		return step, occurredAt, source, err
	}
	step.Subject = written.SubjectIn(step.Subject, reader)
	step.ActivityId = openapi_types.UUID(id)
	step.DueHasTime = new(dueHasTime && step.DueAt != nil)
	step.Version = &version
	step.AssigneeId = (*openapi_types.UUID)(assignee)
	// Null for an unknown name, so a client leaves the name out and draws no gap.
	step.AssigneeName = optional.NonEmpty(assigneeName)
	step.LinkedDealId = (*openapi_types.UUID)(dealID)
	step.LinkedContactId = (*openapi_types.UUID)(contactID)
	step.TaskType = new(commonapi.TaskType(taskType))
	return step, occurredAt, source, nil
}
