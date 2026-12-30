// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package sellerday

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/attention"
	briefapi "github.com/margince/margince/backend/internal/contracts/brief"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/identity"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/homereview"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/langcopy"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// The ranking belongs to the reader. Free text can quote any other item
// in the same prompt, even if the model cited just one record.
type continuity struct {
	Passport  ids.UUID
	Items     map[string][]string
	Portfolio map[string]string
}

func selfContained(result homereview.Result) bool {
	return result.SourcesKnown() && result.ActivitySources != nil && !result.UsedTools && len(result.Reads) == 0 && !result.Partial && !result.Inherited
}

func displayProof(in homereview.Input, passport ids.UUID, result homereview.Result) *continuity {
	proof := &continuity{Passport: passport, Items: make(map[string][]string)}
	for _, f := range in.Facts {
		refs := []string{f.ID}
		refs = append(refs, in.Dependencies[f.ID]...)
		if f.SourceActivity != "" {
			refs = append(refs, "history:"+f.SourceActivity)
		}
		for _, entry := range f.Entries {
			if entry.Record != "" {
				refs = append(refs, "history:"+entry.Record)
			}
		}
		proof.Items[f.ID] = refs
	}
	for _, d := range result.Decisions {
		if d.Evidence != "" && proof.Items[d.ID] != nil {
			proof.Items[d.ID] = append(proof.Items[d.ID], "history:"+d.Evidence)
		}
	}
	if selfContained(result) && !in.Partial {
		proof.Portfolio = portfolio(in)
	}
	return proof
}

// A new independent obligation need not prevent restoration of a dated
// review. A missing or changed input anywhere still withholds all prose.
func portfolio(in homereview.Input) map[string]string {
	if in.Subjects == nil || len(in.Facts) == 0 || len(in.Subjects.Addresses)+len(in.Subjects.Rooms) > 0 || in.Subjects.NoContact != "" {
		return nil
	}
	out := make(map[string]string, len(in.Facts)+1)
	s := in.Subjects
	for kind, keys := range map[string][]ids.UUID{"contact": s.Contacts, "company": s.Companies, activityKind: s.Activities, leadKind: s.Leads, dealKind: s.Deals, projectKind: s.Projects} {
		for _, key := range keys {
			out["subject:"+kind+":"+key.String()] = "present"
		}
	}
	out["context"] = fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(nil, "%q/%q/%q", in.Language, in.Policy, in.RosterDigest())))
	for _, f := range in.Facts {
		if f.ID == "" || out[f.ID] != "" {
			return nil
		}
		body, err := json.Marshal(f)
		if err != nil {
			return nil
		}
		refs := slices.Clone(in.Dependencies[f.ID])
		slices.Sort(refs)
		out[f.ID] = fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(body, "/%q/%q", in.QuietDeals[f.ID], slices.Compact(refs))))
	}
	return out
}

func (p *continuity) covers(in homereview.Input, passport ids.UUID) bool {
	if p == nil || p.Passport != passport || p.Portfolio["context"] == "" || len(p.Portfolio) < 2 || in.Partial {
		return false
	}
	now := portfolio(in)
	for id, digest := range p.Portfolio {
		if digest == "" || now[id] != digest {
			return false
		}
	}
	return true
}

var datedWords = struct{ Priority langcopy.Phrase }{Priority: langcopy.Phrase{
	En: "This was a priority in your last review. Check the latest activity before acting.",
	De: "Dies hatte bei deiner letzten Prüfung Priorität. Prüfe zuerst die neuesten Aktivitäten.",
	Vi: "Đây là mục ưu tiên trong lần đánh giá trước. Hãy kiểm tra hoạt động mới nhất trước khi xử lý.",
}}

// Priorities keeps a pending review from deferring work on either Home or Leads.
func (r Read) Priorities(ctx context.Context, tx pgx.Tx) (attention.HomePriorities, error) {
	result, found, err := r.Result()
	if err == nil && !found {
		result, found, err = r.dated(ctx, tx)
		if err == nil && !found && r.Granted() && len(r.body) > 0 && !r.stamp.proof.Advice {
			result, err = savedOrder(ctx, tx)
			if errors.Is(err, pgx.ErrNoRows) {
				err = nil
			}
			found = !result.At.IsZero()
		}
	}
	priorities := attention.PersonalPriorities(result, found)
	if err == nil && r.Granted() && (!found || !r.Current()) {
		priorities.Review.Coverage = briefapi.HomeReviewCoveragePending
	}
	return priorities, err
}

func (r Read) dated(ctx context.Context, tx pgx.Tx) (homereview.Result, bool, error) {
	saved, ok, err := r.publication()
	proof := saved.Continuity
	if !ok || proof == nil || proof.Passport != r.stamp.passport {
		return homereview.Result{}, false, err
	}
	var result homereview.Result
	allowed, err := proof.visible(ctx, tx, r.stamp.reader, personalPriority)
	if err != nil {
		return result, false, err
	}
	why := datedWords.Priority.In(identity.ReaderLanguageForRecord(ctx, tx))
	result = saved.priorities(allowed, why)
	slog.DebugContext(ctx, "Home review checked", "reason", "access_changed", "retained", len(result.Decisions), "total", len(saved.Decisions))
	if len(result.Decisions) == 0 && len(saved.Decisions) == 0 && r.stamp.authorized() && saved.Access == r.stamp.proof.Access {
		return result, true, nil
	}
	return result, len(result.Decisions) > 0, nil
}

func (p publication) priorities(allowed map[string]bool, why string) homereview.Result {
	out := homereview.Result{Reader: p.Reader, Revision: p.Revision, At: p.At, Day: p.Day, Partial: true, WorkVersions: map[string]string{}}
	for _, d := range p.Decisions {
		check, priority := d.DatedCheck(why)
		if !priority || !allowed[d.ID] {
			continue
		}
		if out.First == "" || d.ID == p.First {
			out.First = d.ID
		}
		out.Decisions = append(out.Decisions, check)
		if v := p.WorkVersions[d.ID]; v != "" {
			out.WorkVersions[d.ID] = v
		}
	}
	return out
}

type recordScope uint8

const (
	personalPriority recordScope = iota
	reviewerEvidence
)

// A matching fact can name a contact that the reader can no longer open.
// Recheck the entire original audience before showing any shared text.
func (p *continuity) allVisible(ctx context.Context, tx pgx.Tx, reader ids.UUID, scope recordScope) (bool, error) {
	items := make(map[string][]string, len(p.Items))
	maps.Copy(items, p.Items)
	for key := range p.Portfolio {
		if ref, ok := strings.CutPrefix(key, "subject:"); ok && items[ref] == nil {
			items[ref] = []string{ref}
		}
	}
	all := continuity{Items: items}
	allowed, err := all.visible(ctx, tx, reader, scope)
	if err != nil || len(allowed) == 0 {
		return false, err
	}
	for _, ok := range allowed {
		if !ok {
			return false, nil
		}
	}
	return true, nil
}

func (p *continuity) recordGroups() map[string][]ids.UUID {
	groups := map[string][]ids.UUID{}
	seen := map[string]bool{}
	for _, refs := range p.Items {
		for _, ref := range refs {
			if seen[ref] {
				continue
			}
			seen[ref] = true
			kind, raw, _ := strings.Cut(ref, ":")
			id, err := ids.Parse(raw)
			if err != nil {
				continue
			}
			switch kind {
			case "mail", sentKind, "history":
				kind = activityKind
			case activityKind, dealKind, leadKind, "company", "contact", projectKind:
			default:
				continue
			}
			groups[kind] = append(groups[kind], id)
		}
	}
	return groups
}

func admitActivities(ctx context.Context, tx pgx.Tx, keys []ids.UUID, visible map[string]bool) error {
	if !auth.Allows(ctx, activityKind, principal.ActionRead) {
		return nil
	}
	access, err := auth.ActivityAccessOf(ctx, tx, keys)
	if err != nil {
		return err
	}
	for id, a := range access {
		if !a.Content {
			continue
		}
		// An archive ends the action on the message. It can still support
		// a dated priority on an open deal while the reader has access.
		visible["history:"+id.String()] = true
		if a.Live {
			for _, prefix := range []string{"mail:", "sent:", "activity:"} {
				visible[prefix+id.String()] = true
			}
		}
	}
	return nil
}

func (p *continuity) visible(ctx context.Context, tx pgx.Tx, reader ids.UUID, scope recordScope) (map[string]bool, error) {
	visible := map[string]bool{}
	for kind, keys := range p.recordGroups() {
		if kind == activityKind {
			if err := admitActivities(ctx, tx, keys, visible); err != nil {
				return nil, err
			}
			continue
		}
		admitted, err := visibleRecords(ctx, tx, kind, keys, reader, scope)
		if errors.Is(err, apperrors.ErrPermissionDenied) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for id, ok := range admitted {
			if !ok {
				continue
			}
			visible[kind+":"+id.String()] = true
		}
	}
	return p.admitted(visible), nil
}

func (p *continuity) admitted(visible map[string]bool) map[string]bool {
	allowed := map[string]bool{}
	for key, refs := range p.Items {
		ok := len(refs) > 0 && visible[key]
		for _, ref := range refs {
			ok = ok && visible[ref]
		}
		allowed[key] = ok
	}
	return allowed
}

// Only dated priorities require ownership. The original portfolio can also
// cite a pool lead or a task linked to a teammate's deal.
func visibleRecords(ctx context.Context, tx pgx.Tx, kind string, keys []ids.UUID, reader ids.UUID, scope recordScope) (map[ids.UUID]bool, error) {
	var query string
	switch kind {
	case leadKind:
		if err := auth.Require(ctx, "lead", principal.ActionRead); err != nil {
			return nil, err
		}
		query = "SELECT id FROM lead WHERE id=ANY(@keys) AND (@review OR owner_id=@seller) AND " + contacts.OpenHomeLeadSQL
	case dealKind:
		if err := auth.Require(ctx, "deal", principal.ActionRead); err != nil {
			return nil, err
		}
		query = "SELECT id FROM deal WHERE id=ANY(@keys) AND (@review OR owner_id=@seller) AND status='open' AND merged_into_id IS NULL"
	default:
		if err := auth.Require(ctx, kind, principal.ActionRead); err != nil {
			return nil, err
		}
	}
	live, err := auth.PassingSubset(ctx, tx, kind, keys, auth.RuleVisibleLive)
	if err != nil || query == "" {
		return live, err
	}
	rows, err := tx.Query(ctx, query, pgx.NamedArgs{"keys": keys, "seller": reader, "review": scope == reviewerEvidence})
	if err != nil {
		return nil, err
	}
	owned, err := pgx.CollectRows(rows, pgx.RowTo[ids.UUID])
	if err != nil {
		return nil, err
	}
	allowed := make(map[ids.UUID]bool, len(owned))
	for _, id := range owned {
		allowed[id] = live[id]
	}
	return allowed, nil
}

func depend(in *homereview.Input, key, kind string, id ids.UUID) {
	if in.Dependencies == nil {
		in.Dependencies = map[string][]string{}
	}
	in.Dependencies[key] = append(in.Dependencies[key], kind+":"+id.String())
}
