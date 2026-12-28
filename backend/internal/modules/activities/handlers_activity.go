// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"net/http"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/datasource"
)

// ListActivities implements GET /activities.
func (h Handlers) ListActivities(w http.ResponseWriter, r *http.Request, params activitiesapi.ListActivitiesParams) {
	in, err := listActivitiesInput(r, params)
	if err != nil {
		httperr.Write(w, r, err)
		return
	}
	activities, page, err := h.store.ListActivities(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	out := commonapi.ActivityListResponse{Data: activities, Page: page.PageInfo()}
	if h.listCalendar != nil {
		calendar, owed, err := h.listCalendar(r.Context(), datasource.ActivityListScope{
			Kinds:    in.Kinds,
			Windowed: in.OccurredAfter != nil || in.OccurredBefore != nil,
			Narrowed: in.EntityID != nil || in.AssigneeID != nil || in.WithinProjectID != nil,
		})
		if err != nil {
			httperr.Write(w, r, err)
			return
		}
		if owed {
			out.Calendar = &calendar
		}
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// listActivitiesInput reads the list's query parameters into the store's
// input. An entity filter names both its type and its id, or neither.
func listActivitiesInput(r *http.Request, params activitiesapi.ListActivitiesParams) (ListActivitiesInput, error) {
	in := ListActivitiesInput{
		Cursor:           params.Cursor,
		Limit:            params.Limit,
		Sort:             params.Sort,
		Query:            params.Q,
		ThreadKey:        params.ThreadKey,
		SourceActivityID: idArg[ids.ActivityKind](params.SourceActivityId),
		IncludeArchived:  params.IncludeArchived != nil && *params.IncludeArchived,
		AssigneeID:       idArg[ids.UserKind](params.AssigneeId),
		WithinProjectID:  idArg[ids.ProjectKind](params.ProjectId),
		OccurredAfter:    params.OccurredAfter,
		OccurredBefore:   params.OccurredBefore,
		MyMeetings:       params.MyMeetings != nil && *params.MyMeetings,
		CustomFilters:    httperr.CustomFieldFilters(r),
	}
	if params.Kind != nil {
		for _, kind := range *params.Kind {
			in.Kinds = append(in.Kinds, string(kind))
		}
	}
	if params.WebsiteFormId != nil {
		id := ids.UUID(*params.WebsiteFormId)
		in.WebsiteFormID = &id
	}
	in.ChatProvider = (*string)(params.ChatProvider)
	in.ChannelProvider = params.ChannelProvider
	if params.CallOutcome != nil {
		outcome := string(*params.CallOutcome)
		in.CallOutcome = &outcome
	}
	if err := httperr.RequirePair("entity_type", params.EntityType,
		"entity_id", params.EntityId); err != nil {
		return ListActivitiesInput{}, err
	}
	if params.EntityType != nil && params.EntityId != nil {
		et := string(*params.EntityType)
		// The entity filter targets the polymorphic activity_link seam, so
		// the id stays untyped (rule 6) — the paired entity_type names it.
		id := ids.UUID(*params.EntityId)
		in.EntityType = &et
		in.EntityID = &id
	}
	in.WaitingReply = params.WaitingReply != nil && *params.WaitingReply
	in.RemindersDue = params.ReminderDue != nil && *params.ReminderDue
	in.CollapseSeatCopies = params.CollapseCopies != nil && *params.CollapseCopies
	// A switch for one human screen: an agent asking for it is served the ordinary list.
	in.IncludeHidden = hiddenMailAsked(r.Context(), params.IncludeHidden)
	return in, nil
}

// LogActivity implements POST /activities.
func (h Handlers) LogActivity(w http.ResponseWriter, r *http.Request, _ activitiesapi.LogActivityParams) {
	var req activitiesapi.CreateActivityRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	// A declared importer (auth.DeclaredImporter) may stamp the reserved
	// mirror: namespace, so its rows replay idempotently and rank as
	// captured history rather than as first-party testimony. Everyone else gets
	// the client door, an agent carrying that human's own grants included.
	mapInput := LogActivityInputFrom
	if auth.DeclaredImporter(r.Context()) {
		mapInput = LogActivityInputFromImporter
	}
	in, err := mapInput(req)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	// A caller who NAMES an invited colleague as a new task's assignee is
	// allowed to; automatic writers never pass through here.
	in.invitedAssignee = req.AssigneeId != nil
	in.LinksFromRequest = true
	if in.FollowUpTask != nil {
		in.FollowUpTask.invitedAssignee = req.FollowUpTask.AssigneeId != nil
	}

	activity, created, err := h.store.LogActivity(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	status := http.StatusCreated
	if !created {
		status = http.StatusOK // idempotent capture replay
	}
	w.Header().Set("Location", "/v1/activities/"+activity.Id.String())
	httperr.WriteJSON(w, status, activity)
}

// GetActivity implements GET /activities/{id}.
func (h Handlers) GetActivity(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	activity, err := h.store.GetActivity(r.Context(), pathID[ids.ActivityKind](id), storekit.IncludeArchived)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, activity)
}

// ListLatestInbound serves a record page what it leads its Next bar with.
func (h Handlers) ListLatestInbound(w http.ResponseWriter, r *http.Request, params activitiesapi.ListLatestInboundParams) {
	list, err := h.store.LatestInbound(r.Context(), string(params.EntityType), ids.UUID(params.EntityId))
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, list)
}
