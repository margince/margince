// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package collections

// The list answers in the contract's own shapes. The HTTP handlers and the
// agent tools both answer through these, so a caller gets the same list, the
// same count and the same reasons whichever door it asked through.

import (
	"context"
	"slices"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	listsapi "github.com/margince/margince/backend/internal/contracts/lists"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// ListsPage answers the list library read.
func (s *Store) ListsPage(ctx context.Context, filter ListFilter) (listsapi.ListListResponse, error) {
	lists, truncated, err := s.ListLists(ctx, filter)
	if err != nil {
		return listsapi.ListListResponse{}, err
	}
	// A list over a declared kind this reader may not read is left out, as the
	// kind is from the kind directory. A refusal would close the whole page.
	lists = slices.DeleteFunc(lists, func(l listRow) bool {
		return !kindRemoved(l.EntityType) && kindUnavailable(ctx, l.EntityType)
	})
	summaries, err := s.summarize(ctx, lists)
	if err != nil {
		return listsapi.ListListResponse{}, err
	}
	if err := s.observedFor(ctx, summaries); err != nil {
		return listsapi.ListListResponse{}, err
	}
	data := make([]commonapi.List, 0, len(summaries))
	for _, summary := range summaries {
		data = append(data, wireList(*summary))
	}
	return listsapi.ListListResponse{Data: data, Page: commonapi.PageInfo{HasMore: truncated}}, nil
}

// ListView answers one list with its count, health and dependencies.
func (s *Store) ListView(ctx context.Context, id ids.ListID) (commonapi.List, error) {
	l, err := s.GetList(ctx, id)
	if err != nil {
		return commonapi.List{}, err
	}
	return s.view(ctx, l)
}

// view summarizes a list row the caller just read or wrote.
func (s *Store) view(ctx context.Context, l listRow) (commonapi.List, error) {
	summaries, err := s.summarize(ctx, []listRow{l})
	if err != nil {
		return commonapi.List{}, err
	}
	summary := summaries[0]
	if err := s.observedFor(ctx, summaries); err != nil {
		return commonapi.List{}, err
	}
	if summary.Joined, err = s.joinedSinceVisit(ctx, l); err != nil {
		return commonapi.List{}, err
	}
	changes, found, err := s.changesSinceVisit(ctx, l)
	if err != nil {
		return commonapi.List{}, err
	}
	if found {
		summary.Changes = &changes
	}
	if summary.Dependencies, err = s.Dependencies(ctx, l.ID); err != nil {
		return commonapi.List{}, err
	}
	return wireList(*summary), nil
}

// CreateListView makes a list and answers it.
func (s *Store) CreateListView(ctx context.Context, in CreateListInput) (commonapi.List, error) {
	l, err := s.CreateList(ctx, in)
	if err != nil {
		return commonapi.List{}, err
	}
	return s.view(ctx, l)
}

// UpdateListView changes a list and answers it.
func (s *Store) UpdateListView(ctx context.Context, id ids.ListID, in UpdateListInput) (commonapi.List, error) {
	l, err := s.UpdateList(ctx, id, in)
	if err != nil {
		return commonapi.List{}, err
	}
	return s.view(ctx, l)
}

// SetArchivedView archives or restores a list and answers it.
func (s *Store) SetArchivedView(ctx context.Context, id ids.ListID, archive bool) (commonapi.List, error) {
	l, err := s.setArchived(ctx, id, archive)
	if err != nil {
		return commonapi.List{}, err
	}
	return s.view(ctx, l)
}

// MembersPage answers one members read, naming who added each Shortlist member.
func (s *Store) MembersPage(ctx context.Context, id ids.ListID, read MemberRead) (listsapi.ListMemberListResponse, error) {
	members, page, err := s.readMembers(ctx, id, read)
	if err != nil {
		return listsapi.ListMemberListResponse{}, err
	}
	actors := make([]string, 0, len(members))
	for _, m := range members {
		actors = append(actors, m.AddedBy)
	}
	names, err := s.actorNames(ctx, actors)
	if err != nil {
		return listsapi.ListMemberListResponse{}, err
	}
	data := make([]listsapi.ListMember, 0, len(members))
	for _, m := range members {
		member := wireMember(m)
		if name, ok := names[m.AddedBy]; ok {
			member.AddedByName = &name
		}
		data = append(data, member)
	}
	return listsapi.ListMemberListResponse{Data: data, Page: wirePage(page)}, nil
}

// AddMemberView adds one Shortlist member and answers it.
func (s *Store) AddMemberView(ctx context.Context, id ids.ListID, change MemberChange) (listsapi.ListMember, error) {
	m, err := s.AddMember(ctx, id, change)
	if err != nil {
		return listsapi.ListMember{}, err
	}
	return wireMember(m), nil
}

// VisitView records the caller's visit and answers it.
func (s *Store) VisitView(ctx context.Context, id ids.ListID) (listsapi.ListVisit, error) {
	visit, err := s.VisitList(ctx, id)
	if err != nil {
		return listsapi.ListVisit{}, err
	}
	return listsapi.ListVisit{
		ListId: openapi_types.UUID(id.UUID), VisitedAt: visit.VisitedAt, PreviousVisitAt: visit.Previous,
	}, nil
}

// ExplainView answers why a record is or is not on a list.
func (s *Store) ExplainView(ctx context.Context, id ids.ListID, entityID ids.UUID) (listsapi.ListMemberExplanation, error) {
	why, err := s.ExplainMember(ctx, id, entityID)
	if err != nil {
		return listsapi.ListMemberExplanation{}, err
	}
	out := listsapi.ListMemberExplanation{
		ListId: openapi_types.UUID(id.UUID), EntityId: openapi_types.UUID(entityID),
		ListType: listsapi.ListMemberExplanationListType(why.ListType), Member: why.Member,
		AddedBy: why.AddedBy, AddedAt: why.AddedAt, Note: why.Note,
	}
	if why.Clauses != nil {
		clauses := wireVerdict(*why.Clauses)
		out.Clauses, out.Eligible = &clauses, &why.Eligible
	}
	if why.AddedBy != nil {
		names, err := s.actorNames(ctx, []string{*why.AddedBy})
		if err != nil {
			return listsapi.ListMemberExplanation{}, err
		}
		if name, ok := names[*why.AddedBy]; ok {
			out.AddedByName = &name
		}
	}
	return out, nil
}

// HistoryPage answers one page of a list's history.
func (s *Store) HistoryPage(ctx context.Context, id ids.ListID, limit int, cursor string) (listsapi.ListHistoryResponse, error) {
	entries, page, err := s.History(ctx, id, limit, cursor)
	if err != nil {
		return listsapi.ListHistoryResponse{}, err
	}
	actors := make([]string, 0, len(entries))
	for _, e := range entries {
		actors = append(actors, e.Actor)
	}
	names, err := s.actorNames(ctx, actors)
	if err != nil {
		return listsapi.ListHistoryResponse{}, err
	}
	data := make([]listsapi.ListHistoryEntry, 0, len(entries))
	for _, e := range entries {
		data = append(data, wireHistory(e, names))
	}
	return listsapi.ListHistoryResponse{Data: data, Page: wirePage(page)}, nil
}

func wireList(l listSummary) commonapi.List {
	out := commonapi.List{
		Id: openapi_types.UUID(l.ID.UUID), Name: l.Name, Purpose: l.Purpose,
		EntityType: l.EntityType, ListType: commonapi.ListListType(l.ListType),
		Sharing: commonapi.ListSharing(l.Sharing), Version: l.Version,
		OwnerId: userUUID(l.OwnerID), StewardId: userUUID(l.StewardID), StewardName: l.StewardName,
		VisibleCount: l.VisibleCount, Health: commonapi.ListHealth(l.Health), CanEdit: l.CanEdit,
		CreatedAt: &l.CreatedAt, UpdatedAt: &l.UpdatedAt, ArchivedAt: l.ArchivedAt,
	}
	// A removed kind's filter names fields no reader can read any more.
	if len(l.Definition) > 0 && l.Health != healthUnavailable {
		out.Definition = &l.Definition
	}
	if len(l.RetiredFields) > 0 {
		out.RetiredFields = &l.RetiredFields
	}
	if len(l.RetiredTags) > 0 {
		out.RetiredTags = &[]openapi_types.UUID{}
		for _, id := range l.RetiredTags {
			*out.RetiredTags = append(*out.RetiredTags, openapi_types.UUID(id))
		}
	}
	if l.TeamID != nil {
		team := openapi_types.UUID(l.TeamID.UUID)
		out.TeamId = &team
	}
	if l.LastCheck != nil {
		out.LastCheck = &commonapi.ListCheck{
			CheckedAt: l.LastCheck.CheckedAt, Outcome: commonapi.ListCheckOutcome(l.LastCheck.Outcome),
		}
	}
	if l.Pulse != nil {
		out.SinceLastVisit = &commonapi.ListPulse{Since: l.Pulse.Since, Entered: l.Pulse.Entered, Left: l.Pulse.Left}
	}
	if l.Joined != nil {
		joined := make([]openapi_types.UUID, 0, len(l.Joined))
		for _, id := range l.Joined {
			joined = append(joined, openapi_types.UUID(id))
		}
		out.JoinedSinceVisit = &joined
	}
	if l.Dependencies != nil {
		deps := make([]commonapi.ListDependency, 0, len(l.Dependencies))
		for _, d := range l.Dependencies {
			deps = append(deps, wireDependency(d))
		}
		out.Dependencies = &deps
	}
	if l.Changes != nil {
		out.ChangesSinceVisit = &commonapi.ListChangeSummary{
			Since: l.Changes.Since, FilterChanges: l.Changes.FilterChanges,
			Joined: wireChangeGroup(l.Changes.Joined), Left: wireChangeGroup(l.Changes.Left),
		}
	}
	return out
}

func wireDependency(d listDependency) commonapi.ListDependency {
	out := commonapi.ListDependency{
		Kind: commonapi.ListDependencyKind(d.Kind), OccurredAt: d.OccurredAt, Actor: d.Actor,
	}
	if d.Rule == nil {
		return out
	}
	role := commonapi.ListDependencyRole(d.Rule.Role)
	out.Role = &role
	if d.Rule.Name != "" {
		id := openapi_types.UUID(d.Rule.ID)
		out.AutomationId, out.AutomationName = &id, &d.Rule.Name
	}
	return out
}

func wireChangeGroup(g changeGroup) commonapi.ListChangeGroup {
	records := make([]commonapi.ListChangedRecord, 0, len(g.Records))
	for _, r := range g.Records {
		records = append(records, commonapi.ListChangedRecord{EntityId: openapi_types.UUID(r.ID), Name: r.Name})
	}
	return commonapi.ListChangeGroup{Count: g.Count, Records: records}
}

func userUUID(id *ids.UserID) *openapi_types.UUID {
	if id == nil {
		return nil
	}
	u := openapi_types.UUID(id.UUID)
	return &u
}

func wireMember(m memberRow) listsapi.ListMember {
	out := listsapi.ListMember{
		Id: openapi_types.UUID(m.ID), ListId: openapi_types.UUID(m.ListID.UUID),
		EntityType: m.EntityType, EntityId: openapi_types.UUID(m.EntityID),
		AddedBy: &m.AddedBy, Note: m.Note,
	}
	// A computed Live List member carries no added-at instant; only a
	// Shortlist member row does.
	if !m.CreatedAt.IsZero() {
		out.CreatedAt = &m.CreatedAt
	}
	if m.Values != nil {
		values := make(map[string]listsapi.ListFieldValue, len(m.Values))
		for field, v := range m.Values {
			values[field] = listsapi.ListFieldValue{Value: v.Value, Hidden: v.Hidden, Label: v.Label, Linked: wireLinked(v.Linked), LinkedTruncated: wireTruncated(v.LinkedTruncated)}
		}
		out.Values = &values
	}
	return out
}

func wireVerdict(n storekit.ExplainNode) listsapi.ListClauseVerdict {
	out := listsapi.ListClauseVerdict{Result: n.Result, Value: n.Value, ValueLabel: n.ValueLabel}
	if n.Join != "" {
		join := listsapi.ListClauseVerdictJoin(n.Join)
		children := make([]listsapi.ListClauseVerdict, 0, len(n.Children))
		for _, child := range n.Children {
			children = append(children, wireVerdict(child))
		}
		out.Join, out.Children = &join, &children
		return out
	}
	field, op := n.Field, n.Op
	out.Field, out.Op, out.Operand = &field, &op, n.Operand
	if n.Hidden {
		hidden := true
		out.Hidden = &hidden
	}
	out.Linked = wireLinked(n.Linked)
	out.LinkedTruncated = wireTruncated(n.LinkedTruncated)
	return out
}

func wireHistory(e HistoryEntry, names map[string]string) listsapi.ListHistoryEntry {
	out := listsapi.ListHistoryEntry{
		Id: openapi_types.UUID(e.ID), Kind: listsapi.ListHistoryEntryKind(e.Kind),
		OccurredAt: e.OccurredAt, Actor: e.Actor, EntityType: e.EntityType, EntityName: e.EntityName, Note: e.Note,
		DefinitionVersion: e.DefinitionVersion, Version: e.Version, Name: e.Name, Sharing: e.Sharing,
		PreviousName: e.PreviousName,
	}
	if name, ok := names[e.Actor]; ok {
		out.ActorName = &name
	}
	if e.EntityID != nil {
		id := openapi_types.UUID(*e.EntityID)
		out.EntityId = &id
	}
	if e.Reason != nil {
		reason := listsapi.ListHistoryEntryReason(*e.Reason)
		out.Reason = &reason
	}
	if e.Definition != nil {
		out.Definition = &e.Definition
	}
	if e.PreviousDefinition != nil {
		out.PreviousDefinition = &e.PreviousDefinition
	}
	if e.Changes != nil {
		changes := make([]listsapi.ListHistoryEntryChanges, 0, len(e.Changes))
		for _, change := range e.Changes {
			changes = append(changes, listsapi.ListHistoryEntryChanges(change))
		}
		out.Changes = &changes
	}
	return out
}

func wirePage(page storekit.Page) commonapi.PageInfo {
	info := commonapi.PageInfo{HasMore: page.HasMore}
	if page.NextCursor != "" {
		info.NextCursor = &page.NextCursor
	}
	return info
}

// wireLinked maps the values behind a link field; nil where the field is not
// read back.
// The key is then absent, not an empty list.
func wireLinked(linked []storekit.LinkedValue) *[]listsapi.ListLinkedValue {
	if linked == nil {
		return nil
	}
	out := make([]listsapi.ListLinkedValue, 0, len(linked))
	for _, v := range linked {
		out = append(out, listsapi.ListLinkedValue{Value: v.Value, Label: v.Label, Hidden: v.Hidden})
	}
	return &out
}

// wireTruncated leaves the key absent unless the reading was cut.
func wireTruncated(cut bool) *bool {
	if !cut {
		return nil
	}
	return &cut
}
