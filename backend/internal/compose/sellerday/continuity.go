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
	"strings"

	"github.com/jackc/pgx/v5"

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

func displayProof(in homereview.Input, passport ids.UUID, result homereview.Result) *continuity {
	proof := &continuity{Passport: passport, Items: make(map[string][]string)}
	for _, f := range in.Facts {
		refs := []string{f.ID}
		refs = append(refs, in.Dependencies[f.ID]...)
		if f.SourceActivity != "" {
			refs = append(refs, "activity:"+f.SourceActivity)
		}
		for _, entry := range f.Entries {
			if entry.Record != "" {
				refs = append(refs, "activity:"+entry.Record)
			}
		}
		proof.Items[f.ID] = refs
	}
	for _, d := range result.Decisions {
		if d.Evidence != "" && proof.Items[d.ID] != nil {
			proof.Items[d.ID] = append(proof.Items[d.ID], "activity:"+d.Evidence)
		}
	}
	if !result.UsedTools && len(result.Reads) == 0 && !result.Partial && !in.Partial && !result.Inherited && result.ActivitySources != nil {
		proof.Portfolio = portfolio(in)
	}
	return proof
}

// A new independent obligation need not prevent restoration of a dated
// review. A missing or changed input anywhere still withholds all prose.
func portfolio(in homereview.Input) map[string]string {
	if in.Subjects == nil || len(in.Facts) == 0 || len(in.Subjects.Addresses) > 0 || in.Subjects.NoContact != "" {
		return nil
	}
	out := make(map[string]string, len(in.Facts)+1)
	s := in.Subjects
	for kind, keys := range map[string][]ids.UUID{"contact": s.Contacts, "company": s.Companies, "activity": s.Activities, "lead": s.Leads, "deal": s.Deals, "project": s.Projects, "room": s.Rooms} {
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
		out[f.ID] = fmt.Sprintf("%x", sha256.Sum256(fmt.Appendf(body, "/%q/%q", in.QuietDeals[f.ID], in.Dependencies[f.ID])))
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

var previousPriority = langcopy.Phrase{
	En: "This was a priority in your last review. Check the latest activity before acting.",
	De: "Dies hatte bei deiner letzten Prüfung Priorität. Prüfe zuerst die neuesten Aktivitäten.",
	Vi: "Đây là mục ưu tiên trong lần đánh giá trước. Hãy kiểm tra hoạt động mới nhất trước khi xử lý.",
}

// Display is never an input to the reviewer, a forecast or an action.
func (r Read) Display(ctx context.Context, tx pgx.Tx) (homereview.Result, bool, error) {
	if !r.Granted() || len(r.body) == 0 || r.stamp.readable() {
		return r.Result()
	}
	var result homereview.Result
	var saved publication
	if err := json.Unmarshal(r.body, &saved); err != nil {
		return result, false, err
	}
	proof := saved.Continuity
	if !r.stamp.matches(saved) || proof == nil || proof.Passport != r.stamp.passport || !saved.SourcesKnown() {
		slog.DebugContext(ctx, "Home review withheld", "reason", "missing_proof")
		return result, false, nil
	}
	allowed, err := proof.visible(ctx, tx, r.stamp.reader)
	if err != nil {
		return result, false, err
	}
	why := previousPriority.In(identity.ReaderLanguageForRecord(ctx, tx))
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
		if !allowed[d.ID] || (d.Action != "act" && d.Action != "check") {
			continue
		}
		if out.First == "" || d.ID == p.First {
			out.First = d.ID
		}
		out.Decisions = append(out.Decisions, homereview.Decision{ID: d.ID, Action: "check", Why: why})
		if v := p.WorkVersions[d.ID]; v != "" {
			out.WorkVersions[d.ID] = v
		}
	}
	return out
}

func (p *continuity) visible(ctx context.Context, tx pgx.Tx, reader ids.UUID) (map[string]bool, error) {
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
			case "mail", "sent":
				kind = "activity"
			case "activity", "deal", "lead", "company", "contact", "project":
			default:
				continue
			}
			groups[kind] = append(groups[kind], id)
		}
	}
	visible := map[string]bool{}
	for kind, keys := range groups {
		admitted, err := visibleRecords(ctx, tx, kind, keys, reader)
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
			if kind == "activity" {
				visible["mail:"+id.String()] = true
				visible["sent:"+id.String()] = true
			}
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

func visibleRecords(ctx context.Context, tx pgx.Tx, kind string, keys []ids.UUID, reader ids.UUID) (map[ids.UUID]bool, error) {
	if err := auth.Require(ctx, kind, principal.ActionRead); err != nil {
		return nil, err
	}
	if kind == "activity" {
		return auth.ActivityContentSubset(ctx, tx, keys, true)
	}
	live, err := auth.PassingSubset(ctx, tx, kind, keys, auth.RuleVisibleLive)
	if err != nil || (kind != "deal" && kind != "lead") {
		return live, err
	}
	query := "SELECT id FROM lead WHERE id=ANY(@keys) AND owner_id=@reader"
	if kind == "deal" {
		query = "SELECT id FROM deal WHERE id=ANY(@keys) AND owner_id=@reader AND status='open' AND merged_into_id IS NULL"
	}
	rows, err := tx.Query(ctx, query, pgx.NamedArgs{"keys": keys, "reader": reader})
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
