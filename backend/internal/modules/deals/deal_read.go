// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The deal read paths: single-row get, the filtered keyset list, and
// the one column list + scanner every deal read shares.

package deals

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/values"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// GetDeal reads one deal with its win chance, or ErrNotFound outside the caller's row scope.
func (s *Store) GetDeal(ctx context.Context, id ids.DealID, archived storekit.ArchivedFilter) (commonapi.Deal, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return commonapi.Deal{}, err
	}
	var out commonapi.Deal
	err := s.Tx(ctx, func(tx pgx.Tx) (err error) {
		active, err := s.activeColumnsIn(ctx, tx)
		if err != nil {
			return err
		}
		out, err = s.getDealWithChance(ctx, tx, id, archived, active)
		return err
	})
	return out, err
}

// GetDealTx is GetDeal inside a caller-opened transaction, with the catalog
// answer threaded in as ListDealsTx takes it.
func (s *Store) GetDealTx(ctx context.Context, tx pgx.Tx, id ids.DealID, archived storekit.ArchivedFilter, active CustomColumns) (commonapi.Deal, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return commonapi.Deal{}, err
	}
	return s.getDealWithChance(ctx, tx, id, archived, active.cols)
}

func getDealInTx(ctx context.Context, tx pgx.Tx, id ids.DealID, archived storekit.ArchivedFilter, active []fieldcatalog.Column) (commonapi.Deal, error) {
	if err := auth.EnsureVisible(ctx, tx, dealTable, id.UUID); err != nil {
		return commonapi.Deal{}, err
	}
	return readDealForCaller(ctx, tx, id, archived, active)
}

// readDealForCaller reads one deal and masks it — the spelling EVERY entry
// point that hands a deal back uses, a mutation response included. A response
// is a read: the row a PATCH echoes is the same row a GET withholds from, and
// the reference withholding cannot ride on write authority the way a role mask
// does — being allowed to change the DEAL says nothing about being allowed to
// read the COMPANY it names.
//
// readDeal itself stays unmasked on purpose. The update path builds its
// before-image from it, and an audit diff taken against a withheld null would
// record a change nobody made.
func readDealForCaller(ctx context.Context, tx pgx.Tx, id ids.DealID, archived storekit.ArchivedFilter, active []fieldcatalog.Column) (commonapi.Deal, error) {
	d, err := readDeal(ctx, tx, id, archived, active)
	if err != nil {
		return commonapi.Deal{}, err
	}
	// Which closing this deal is on, for the ONE-deal read only. It is a
	// second query, so it is deliberately absent from the list path: a
	// correlated subquery in dealColumns would run once per row on every page
	// of every deal list, to answer a question only a record page asks.
	if err := attachClosingOccurrence(ctx, tx, id, &d); err != nil {
		return commonapi.Deal{}, err
	}
	if err := attachModelWritten(ctx, tx, id, &d); err != nil {
		return commonapi.Deal{}, err
	}
	out, err := finishDealForCaller(ctx, tx, d)
	if err != nil {
		return commonapi.Deal{}, err
	}
	withholdModelWritten(&out)
	return out, nil
}

// dealTaggableType is the value taggable.entity_type stores for a deal. It
// reads the same as dealTable and means something else: one is the column's
// vocabulary, the other is a relation name.
const dealTaggableType = "deal"

type ListDealsInput struct {
	IDs          []ids.UUID
	WritableOnly bool
	// FactsOnly answers the deal's own columns under the reader's field masks,
	// without its creator, its probability setter, its last email and its tags.
	FactsOnly bool
	// TagIDs narrows to the deals carrying these tags, combined by TagMode.
	// The predicate is storekit's, shared with the contact and account lists.
	TagIDs      []ids.UUID
	TagMode     storekit.TagMode
	Cursor      *string
	Offset      *int
	Limit       *int
	Query       *string
	PipelineID  *ids.PipelineID
	StageID     *ids.StageID
	OwnerID     *ids.UserID
	ScopeOwners *storekit.OwnerSet
	// OwnerTeamID and Unassigned are the other two owner dials; with OwnerID
	// they are one predicate, storekit.OwnershipClause.
	OwnerTeamID      *ids.TeamID
	Unassigned       *bool
	CompanyID        *ids.CompanyID
	ProjectID        *ids.ProjectID
	PartnerCompanyID *ids.CompanyID
	PartnerSourced   *bool
	// PartnerAttribution narrows to what the partner did — "sourced" or
	// "influenced". Narrower than PartnerSourced, which only asks whether a
	// partner is named at all.
	PartnerAttribution *string
	Status             *string
	// The three commercial-context filters. Each also admits the sentinel
	// "unset", which no enum value can express: a caller asking for deals
	// nobody has classified is asking about the absence, not about a value.
	CommercialMotion  *string
	Priority          *string
	AcquisitionSource *string
	LinkType          *string
	// SourceSystem and SourceID narrow, together, to the deal holding that id
	// in the outside system.
	SourceSystem *string
	SourceID     *string
	Stalled      *bool
	// QuietForDays narrows to open deals idle at least this long, which is the
	// stalled rule at a caller-named window (QuietSQL). Separate from Stalled
	// because they answer different questions: Stalled is the product-wide
	// status, this is "notice it earlier". Set both and both apply.
	QuietForDays *int
	// CloseBefore filters calendar dates before the bound, before pagination.
	CloseBefore *time.Time
	// AtRisk narrows to the at-risk candidates, quiet or past their close.
	AtRisk *AtRiskWindow
	// positions, set by ListDealsPositioned, receives each row's resume cursor.
	positions *[]string
	// RangeFilters are the close-day, value, currency and country dials.
	RangeFilters
	IncludeArchived bool
	// Sort is the contract's sort spec, validated against the core
	// vocabulary below plus the workspace's active cf_ columns.
	Sort *string
	// CustomFilters carries the request's cf_* query parameters —
	// equality matches against active custom columns (storekit listquery).
	CustomFilters map[string]string
	// Membership narrows to one list's members (list_id).
	Membership storekit.ListMemberFilter
	// MemberOf is the list the caller narrowed to; narrowToList resolves it
	// into Membership before the read.
	MemberOf *ids.UUID
}

// dealNameColumn is the deal's display-name column and the quick-find
// match expression.
const dealNameColumn = "name"

// dealListFields is the deal list's sortable vocabulary; active cf_ columns
// join it per request.
//
// A COLUMN THE LIST SHOWS IS A COLUMN THE LIST SORTS BY. It used to be exactly
// the data-model §13.5 DM-VOCAB-3 set, and the deals list draws seven columns
// of which that set reached three — so four headers were dead controls a reader
// had to learn to ignore, and the frontend said so in a comment beside each one
// rather than being able to fix it. Lars ruled on 2026-08-21 that the rule is
// the columns, for every list in the product; where that and the older set
// disagree, this follows the rule.
//
// Three of the eight are not columns of `deal` at all: a stage and the two
// companies are references, so each carries the expression that orders it.
// Value's expression needs the base currency and today's date, so
// dealListVocabulary adds it per request.
var dealListFields = map[string]storekit.SortField{
	"created_at":            storekit.Column(storekit.KindTimestamp),
	"updated_at":            storekit.Column(storekit.KindTimestamp),
	"last_activity_at":      storekit.Column(storekit.KindTimestamp),
	"amount_minor":          storekit.Column(fieldcatalog.TypeCurrency),
	closeDateField:          storekit.Column(fieldcatalog.TypeDate),
	closeDayField:           {Kind: fieldcatalog.TypeDate, Expr: orderByCloseDay("UTC")},
	dealNameColumn:          storekit.Column(fieldcatalog.TypeText),
	"status":                storekit.Column(fieldcatalog.TypeText),
	filterOwnerID:           storekit.OwnerNameSort(dealTable),
	filterStageID:           {Kind: fieldcatalog.TypeNumber, Expr: orderByStagePosition},
	filterCompanyID:         {Kind: fieldcatalog.TypeText, Expr: orderByReadableCompanyName(filterCompanyID)},
	filterPartnerCompanyID:  {Kind: fieldcatalog.TypeText, Expr: orderByReadableCompanyName(filterPartnerCompanyID)},
	filterCommercialMotion:  storekit.Column(fieldcatalog.TypeText),
	filterAcquisitionSource: storekit.Column(fieldcatalog.TypeText),
	// The wire name is `priority`; the ORDER BY is the generated rank beside
	// it, so High → Medium → Low comes out in its business order rather than
	// the alphabetical one ('high' < 'low' < 'medium' interleaves them).
	filterPriority: {Kind: fieldcatalog.TypeNumber, Expr: orderByPriorityRank},
}

// wireRowTags renders one deal row's tag chips. A twin of the contacts module's:
// a module never imports a sibling, and the shape is the contract's.
func wireRowTags(tags []storekit.RowTag) *[]commonapi.RowTag {
	out := make([]commonapi.RowTag, 0, len(tags))
	for _, t := range tags {
		var color *commonapi.RowTagColor
		if t.Color != nil {
			c := commonapi.RowTagColor(*t.Color)
			color = &c
		}
		out = append(out, commonapi.RowTag{
			TagId: openapi_types.UUID(t.TagID), Name: t.Name, Color: color,
		})
	}
	return &out
}

// ListDeals pages the deals the caller may see, filtered and sorted as the input asks.
func (s *Store) ListDeals(ctx context.Context, in ListDealsInput) ([]commonapi.Deal, storekit.Page, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, storekit.Page{}, err
	}
	var out []commonapi.Deal
	var page storekit.Page
	err := s.Tx(ctx, func(tx pgx.Tx) error {
		active, err := s.activeColumnsIn(ctx, tx)
		if err != nil {
			return err
		}
		pre, where, terms, base, err := s.dealListQuery(ctx, tx, in, active)
		if err != nil {
			return err
		}
		if err := pre.Skip(in.Offset); err != nil {
			return err
		}
		pre.Count(terms)
		out, page, err = storekit.RunListPageTx(ctx, tx, pre, dealTable, base.selectList(), active, where, base.scan,
			func(d commonapi.Deal) (time.Time, ids.UUID) { return d.CreatedAt, ids.UUID(d.Id) },
			func(tx pgx.Tx, page []commonapi.Deal) error {
				if in.FactsOnly {
					if err := maskDeals(ctx, tx, page); err != nil {
						return err
					}
					return s.stampWinChances(ctx, tx, page)
				}
				if err := finishDealPage(ctx, tx, page); err != nil {
					return err
				}
				if err := s.stampWinChances(ctx, tx, page); err != nil {
					return err
				}
				return storekit.AttachRowTags(ctx, tx, dealTaggableType, page,
					func(d commonapi.Deal) ids.UUID { return ids.UUID(d.Id) },
					func(d *commonapi.Deal, tags []storekit.RowTag) { d.Tags = wireRowTags(tags) })
			})
		return err
	})
	return out, page, err
}

// ListDealsTx is ListDeals inside a caller-opened transaction — the composite
// record reads, whose deal section must describe the same instant as its
// siblings. Same gate, same filters, same field-mask pass; the catalog answer
// is threaded in because a caller-opened read cannot fetch it without a
// second connection (ActiveDealColumns).
func (s *Store) ListDealsTx(ctx context.Context, tx pgx.Tx, in ListDealsInput, active CustomColumns) ([]commonapi.Deal, storekit.Page, error) {
	if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
		return nil, storekit.Page{}, err
	}
	// The composite reads page by cursor alone; an offset here is refused rather than dropped.
	if in.Offset != nil {
		return nil, storekit.Page{}, &datasource.OffsetUnsupportedError{Type: datasource.EntityDeal}
	}
	pre, where, _, base, err := s.dealListQuery(ctx, tx, in, active.cols)
	if err != nil {
		return nil, storekit.Page{}, err
	}
	return storekit.RunListPageTx(ctx, tx, pre, dealTable, base.selectList(), active.cols, where, base.scan,
		func(d commonapi.Deal) (time.Time, ids.UUID) { return d.CreatedAt, ids.UUID(d.Id) },
		func(tx pgx.Tx, page []commonapi.Deal) error {
			if in.FactsOnly {
				if err := maskDeals(ctx, tx, page); err != nil {
					return err
				}
				return s.stampWinChances(ctx, tx, page)
			}
			if err := finishDealPage(ctx, tx, page); err != nil {
				return err
			}
			return s.stampWinChances(ctx, tx, page)
		})
}

// scanDealRows drains one list query's rows: each deal plus, under a non-default
// sort, the row's cursor key (the trailing __cursor_key column). A page may also
// have selected the columns baseValueColumns rendered.
func scanDealRows(rows pgx.Rows, active []fieldcatalog.Column, sorted *storekit.ListSort, base *listBaseValue) ([]commonapi.Deal, []*string, error) {
	var deals []commonapi.Deal
	var cursorKeys []*string
	for rows.Next() {
		var key *string
		extra := []any{}
		if sorted != nil {
			extra = append(extra, &key)
		}
		var figure baseFigure
		var lead []any
		if base != nil {
			lead = figure.dests()
		}
		d, err := scanDealColumns(rows, active, lead, extra...)
		if err != nil {
			return nil, nil, err
		}
		if base != nil {
			figure.applyTo(&d, base.currency)
		}
		deals = append(deals, d)
		cursorKeys = append(cursorKeys, key)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	return deals, cursorKeys, nil
}

// appendDealFilters translates the caller's list filters — archived
// visibility, full-text query, the column equality filters, and the
// stalled predicate — into WHERE clauses (the cf_ filters and the keyset
// cursor, which depends on the validated sort, stay in ListDeals).
func appendDealFilters(ctx context.Context, where []string, in ListDealsInput, arg func(any) int) ([]string, error) {
	var err error
	where, err = appendDealWriteScope(ctx, where, in, arg)
	if err != nil {
		return nil, err
	}
	if len(in.IDs) > 0 {
		where = append(where, fmt.Sprintf("id = ANY($%d)", arg(in.IDs)))
	}
	if !in.IncludeArchived {
		where = append(where, "archived_at IS NULL")
	}
	if q, ok := storekit.QuickFindQuery(in.Query); ok {
		where = append(where, storekit.QuickFindClause(arg(q), dealNameColumn))
	}
	if in.PipelineID != nil {
		where = append(where, storekit.SQLf("pipeline_id = $%d", arg(*in.PipelineID)))
	}
	if in.StageID != nil {
		where = append(where, storekit.SQLf("stage_id = $%d", arg(*in.StageID)))
	}
	if scoped := storekit.OwnerSetClause("owner_id", in.ScopeOwners, arg); scoped != "" {
		where = append(where, scoped)
	}
	ownership, err := storekit.OwnershipClause(in.OwnerID, in.OwnerTeamID, in.Unassigned, arg)
	if err != nil {
		return nil, err
	}
	if ownership != "" {
		where = append(where, ownership)
	}
	if clause := storekit.TagFilterClause(ctx, dealTaggableType, "deal.id", in.TagIDs, in.TagMode, arg); clause != "" {
		where = append(where, clause)
	}
	if in.Membership != nil {
		member, err := in.Membership("deal.id", arg)
		if err != nil {
			return nil, err
		}
		where = append(where, member)
	}
	for _, ref := range []struct {
		column, table string
		id            *ids.UUID
	}{
		{filterCompanyID, "company", uuidOfFilter(in.CompanyID)},
		{filterProjectID, "project", uuidOfFilter(in.ProjectID)},
		{filterPartnerCompanyID, "company", uuidOfFilter(in.PartnerCompanyID)},
	} {
		if ref.id == nil {
			continue
		}
		clause, err := referenceFilterClause(ctx, ref.column, ref.table, *ref.id, arg)
		if err != nil {
			return nil, err
		}
		where = append(where, clause)
	}
	where, err = appendPartnerFilters(ctx, where, in, arg)
	if err != nil {
		return nil, err
	}
	if in.Status != nil {
		where = append(where, storekit.SQLf("status = $%d", arg(*in.Status)))
	}
	if in.CloseBefore != nil {
		where = append(where, storekit.SQLf("expected_close_date < $%d", arg(in.CloseBefore.Format(time.DateOnly))))
	}
	where = appendCommercialFilters(where, in, arg)
	sourceKey, err := storekit.SourceKeyClauses(in.SourceSystem, in.SourceID, arg)
	if err != nil {
		return nil, err
	}
	return appendRangeFilters(ctx, appendIdleFilters(append(where, sourceKey...), in), in.RangeFilters, arg)
}

// appendIdleFilters adds the two activity-clock filters: the product-wide
// stalled status and the caller's own quiet window.
func appendIdleFilters(where []string, in ListDealsInput) []string {
	if in.Stalled != nil {
		if *in.Stalled {
			where = append(where, StalledSQL(""))
		} else {
			where = append(where, "NOT "+StalledSQL(""))
		}
	}
	if in.QuietForDays != nil {
		where = append(where, QuietSQL("", *in.QuietForDays))
	}
	return where
}

// referenceFilterClause narrows a filter on a column that NAMES another record
// to the rows whose target the caller may read.
//
// Filtering by an id is asking whether it is there. A bare
// `company_id = $1` answers that question for a company the caller
// cannot open — the same existence oracle the projection now withholds — so
// the arm carries the target's own visibility predicate. An empty page is the
// honest answer, and it is indistinguishable from a visible company that has
// no deals, which is what existence-hiding wants.
//
// An empty scope clause means a caller who reads every row of that table;
// there is nothing to narrow and the EXISTS would only confirm what the
// composite foreign key already guarantees.
func referenceFilterClause(ctx context.Context, column, table string, id ids.UUID, arg func(any) int) (string, error) {
	if err := refuseReferenceFilter(ctx, column, table); err != nil {
		return "", err
	}
	pos := arg(id)
	scope, err := auth.ScopeClauseFor(ctx, table, "ref", arg)
	if err != nil {
		return "", err
	}
	clause := storekit.SQLf("%s = $%d", column, pos)
	if scope == "" {
		return clause, nil
	}
	return clause + storekit.SQLf(
		" AND EXISTS (SELECT 1 FROM %s ref WHERE ref.id = $%d AND %s)", table, pos, scope), nil
}

// refuseReferenceFilter refuses, rather than narrows, a reference filter the
// role may not ask. A masked column would answer with the reference the mask
// declined to name. A role with no read grant on the target would see what its
// row scope cannot hide, since every seat reads every company and project.
func refuseReferenceFilter(ctx context.Context, column, table string) error {
	if err := auth.RefuseUnreadableReferenceFilter(ctx, column, table); err != nil {
		return err
	}
	return auth.RefuseMaskedFilter(ctx, maskObject, column, column)
}

// CompanyFilterAllowed says whether the deals list accepts a filter by
// company for this caller. A page links to that list only when it does.
func CompanyFilterAllowed(ctx context.Context) (bool, error) {
	err := refuseReferenceFilter(ctx, filterCompanyID, "company")
	if _, refused := errors.AsType[*values.ParseError](err); refused {
		return false, nil
	}
	return err == nil, err
}

func appendDealWriteScope(ctx context.Context, where []string, in ListDealsInput, arg func(any) int) ([]string, error) {
	if in.WritableOnly {
		if err := auth.Require(ctx, dealListEntity, principal.ActionUpdate); err != nil {
			return nil, err
		}
		clause, err := auth.WriteAuthorityClauseFor(ctx, dealTable, "deal", arg)
		if err != nil {
			return nil, err
		}
		if clause != "" {
			where = append(where, clause)
		}
	}
	return where, nil
}
