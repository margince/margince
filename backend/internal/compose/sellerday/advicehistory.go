// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

const (
	offerEvidence      = "offer"
	contactEvidence    = "contact"
	companyEvidence    = "company"
	attachmentEvidence = "attachment"
	evidenceKeysArg    = "keys"
)

type sourceKey struct {
	kind string
	id   ids.UUID
}

func checkAdviceSources(ctx context.Context, tx pgx.Tx, line AdviceLine, sources []AdviceSource) error {
	visible, err := adviceVersions(ctx, tx, line, sources, true)
	if err != nil {
		return err
	}
	return visible.check(sources, true)
}

type sourceVersions map[sourceKey]int64

func (v sourceVersions) check(sources []AdviceSource, current bool) error {
	if len(sources) == 0 {
		return apperrors.ErrNotFound
	}
	for _, source := range sources {
		version, ok := v[sourceKey{source.Kind, source.ID}]
		if !ok {
			return apperrors.ErrNotFound
		}
		if current && version != source.Version {
			return apperrors.ErrConflict
		}
	}
	return nil
}

// Group the evidence across all versions so reading ten revisions costs the same
// number of queries as reading one with the same kinds of evidence.
func adviceVersions(ctx context.Context, tx pgx.Tx, line AdviceLine, sources []AdviceSource, write bool) (sourceVersions, error) {
	byKind, err := groupAdviceSources(sources)
	if err != nil {
		return nil, err
	}
	versions := sourceVersions{}
	for _, table := range []string{activityKind, dealKind, leadKind, companyEvidence, contactEvidence} {
		keys := byKind[table]
		if len(keys) == 0 {
			continue
		}
		if !auth.Allows(ctx, table, principal.ActionRead) {
			continue
		}
		lock := ""
		if write {
			lock = " FOR SHARE"
		}
		rows, err := tx.Query(ctx, `SELECT id,version FROM `+table+` WHERE id=ANY(@keys) AND archived_at IS NULL ORDER BY id`+lock, pgx.StrictNamedArgs{evidenceKeysArg: keys})
		if err != nil {
			return nil, err
		}
		var id ids.UUID
		var version int64
		if _, err := pgx.ForEachRow(rows, []any{&id, &version}, func() error { versions[sourceKey{table, id}] = version; return nil }); err != nil {
			return nil, err
		}
		allowed, err := visibleAdviceSources(ctx, tx, table, keys)
		if err != nil {
			return nil, err
		}
		for _, key := range keys {
			if !allowed[key] {
				delete(versions, sourceKey{table, key})
			}
		}
	}
	if len(byKind[offerEvidence])+len(byKind[attachmentEvidence]) > 0 {
		if line.SubjectType != dealKind || versions[sourceKey{dealKind, line.Subject}] == 0 {
			return versions, nil
		}
		if err := versions.documents(ctx, tx, line.Subject, byKind, write); err != nil {
			return nil, err
		}
	}
	return versions, nil
}

// AdviceHistory starts at the actual head. A hidden head cannot promote a predecessor.
func AdviceHistory(ctx context.Context, tx pgx.Tx, line AdviceLine, at AdviceRead) ([]AdviceVersion, error) {
	if !line.valid() {
		return nil, apperrors.ErrInvalidArgument
	}
	if err := line.requireRead(ctx); err != nil {
		return nil, err
	}
	seat, err := currentAdviceSeat(ctx, tx, false)
	if err != nil {
		return nil, err
	}
	args := line.args(seat.reader)
	args["limit"] = adviceDepth
	rows, err := tx.Query(ctx, `SELECT id,revision,generation,passport_id,schema_version,facts_key,ruleset,evidence,payload,judged_at,published_at,
 good_until,max_age_seconds,withdrawn_at IS NOT NULL,access_stamp FROM home_advice_revision WHERE `+adviceKey+` ORDER BY revision DESC LIMIT @limit`, args)
	if err != nil {
		return nil, err
	}
	records, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (adviceRecord, error) {
		var item adviceRecord
		v := &item.version
		var seconds int64
		err := row.Scan(&v.ID, &v.Revision, &v.Generation, &item.passport, &item.schema, &v.Facts, &v.Rules, &v.Evidence, &v.Summary, &v.Judged, &v.Published, &v.GoodUntil, &seconds, &item.withdrawn, &item.access)
		v.Line = line
		v.Expected = v.Revision - 1
		v.MaxAge = time.Duration(seconds) * time.Second
		return item, err
	})
	if err != nil {
		return nil, err
	}
	sources := historySources(records)
	versions, err := adviceVersions(ctx, tx, line, sources, false)
	if err != nil {
		return nil, err
	}
	access, err := currentAdviceAccess(ctx, tx, at.Now)
	if err != nil {
		return nil, err
	}
	var history []AdviceVersion
	for i, item := range records {
		v := item.version
		if item.withdrawn || item.schema != 2 {
			break
		}
		v.Validity = v.atRead(at, versions.check(v.Evidence, true) != nil)
		err := item.checkReader(seat, access)
		if err == nil {
			err = versions.check(v.Evidence, false)
		}
		if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrConflict) {
			if i == 0 {
				break
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		v.redact(at)
		history = append(history, v)
	}
	return history, nil
}

// WithdrawAdvice prevents older generations from becoming current again.
func WithdrawAdvice(ctx context.Context, tx pgx.Tx, line AdviceLine, expected int64, now time.Time) error {
	if !line.valid() || expected < 1 {
		return apperrors.ErrInvalidArgument
	}
	if err := line.requireRead(ctx); err != nil {
		return err
	}
	seat, err := currentAdviceSeat(ctx, tx, true)
	if err != nil {
		return err
	}
	args := line.args(seat.reader)
	args["now"], args["expected"] = now, expected
	var id ids.UUID
	err = tx.QueryRow(ctx, `UPDATE home_advice_revision SET withdrawn_at=@now,payload='{}',evidence='[]'
 WHERE `+adviceKey+` AND revision=@expected AND withdrawn_at IS NULL
 AND revision=(SELECT max(revision) FROM home_advice_revision WHERE `+adviceKey+`) RETURNING id`, args).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperrors.ErrConflict
	}
	if err != nil {
		return err
	}
	return recordAdvice(ctx, tx, seat.reader, id, "withdrawn", expected)
}

const eraseAdviceSQL = `UPDATE home_advice_revision AS r
 SET withdrawn_at=statement_timestamp(),evidence='[]',payload='{}',facts_key=''`

// EraseAdviceCopiesTx runs inside the source's erasure transaction. Keep the
// revision and generation so delayed work cannot restore a forgotten answer.
// Prose can name a contact or lead it does not cite, so those clear every answer.
func EraseAdviceCopiesTx(ctx context.Context, tx pgx.Tx, kind string, records []ids.UUID) error {
	if len(records) == 0 {
		return nil
	}
	query, args := eraseAdviceSQL+` FROM unnest(@records::uuid[]) AS erased(id)
 WHERE r.withdrawn_at IS NULL AND r.evidence @> jsonb_build_array(jsonb_build_object('kind',@kind::text,'id',erased.id))`,
		pgx.StrictNamedArgs{"records": records, "kind": kind}
	if kind == contactEvidence || kind == leadKind {
		if _, err := tx.Exec(ctx, `LOCK TABLE home_review IN SHARE ROW EXCLUSIVE MODE`); err != nil {
			return err
		}
		query, args = eraseAdviceSQL+` WHERE r.withdrawn_at IS NULL`, pgx.StrictNamedArgs{}
	}
	rows, err := tx.Query(ctx, query+` RETURNING r.reader_id,r.id,r.revision`, args)
	if err != nil {
		return err
	}
	type cleared struct {
		reader   ids.UUID
		id       ids.UUID
		revision int64
	}
	changed, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (cleared, error) {
		var v cleared
		err := r.Scan(&v.reader, &v.id, &v.revision)
		return v, err
	})
	if err != nil {
		return err
	}
	for _, v := range changed {
		if err := recordAdvice(ctx, tx, v.reader, v.id, "withdrawn", v.revision); err != nil {
			return err
		}
	}
	return nil
}

func (v sourceVersions) documents(ctx context.Context, tx pgx.Tx, deal ids.UUID, byKind map[string][]ids.UUID, write bool) error {
	lock := ""
	if write {
		lock = " FOR SHARE"
	}
	for _, kind := range []string{offerEvidence, attachmentEvidence} {
		keys := byKind[kind]
		if len(keys) == 0 {
			continue
		}
		query := `SELECT id,version FROM offer WHERE deal_id=@deal AND id=ANY(@ids) AND archived_at IS NULL ORDER BY id`
		if kind == attachmentEvidence {
			query = `SELECT id,(extract(epoch FROM updated_at)*1000000)::bigint FROM attachment WHERE entity_type='deal' AND entity_id=@deal AND id=ANY(@ids) AND archived_at IS NULL ORDER BY id`
		} else if !auth.Allows(ctx, offerEvidence, principal.ActionRead) {
			continue
		}
		rows, err := tx.Query(ctx, query+lock, pgx.StrictNamedArgs{dealKind: deal, "ids": keys})
		if err != nil {
			return err
		}
		var id ids.UUID
		var version int64
		if _, err := pgx.ForEachRow(rows, []any{&id, &version}, func() error { v[sourceKey{kind, id}] = version; return nil }); err != nil {
			return err
		}
	}
	if len(byKind[attachmentEvidence]) == 0 {
		return nil
	}
	files, err := activities.DealDocumentsTx(ctx, tx, []ids.UUID{deal})
	if err != nil {
		return err
	}
	allowed := map[ids.UUID]bool{}
	for _, file := range files[deal] {
		allowed[file.Version] = true
	}
	for _, id := range byKind[attachmentEvidence] {
		if !allowed[id] {
			delete(v, sourceKey{attachmentEvidence, id})
		}
	}
	return nil
}

func groupAdviceSources(sources []AdviceSource) (map[string][]ids.UUID, error) {
	byKind := map[string][]ids.UUID{}
	for _, src := range sources {
		switch src.Kind {
		case activityKind, dealKind, leadKind, companyEvidence, contactEvidence, offerEvidence, attachmentEvidence:
			byKind[src.Kind] = append(byKind[src.Kind], src.ID)
		default:
			return nil, apperrors.ErrInvalidArgument
		}
	}
	return byKind, nil
}

type adviceRecord struct {
	version   AdviceVersion
	passport  ids.UUID
	access    []byte
	schema    int
	withdrawn bool
}

func historySources(records []adviceRecord) []AdviceSource {
	var sources []AdviceSource
	for _, item := range records {
		if item.withdrawn || item.schema != 2 {
			break
		}
		sources = append(sources, item.version.Evidence...)
	}
	return sources
}

func visibleAdviceSources(ctx context.Context, tx pgx.Tx, table string, keys []ids.UUID) (map[ids.UUID]bool, error) {
	if table == activityKind {
		return activities.ReadableActivityContent(ctx, tx, keys)
	}
	return auth.PassingSubset(ctx, tx, table, keys, auth.RuleVisibleLive)
}
