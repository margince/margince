// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"net/http"
	"time"

	openapi_types "github.com/oapi-codegen/runtime/types"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/deliveryreason"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/ports/commsauthz"
)

// WithScheduleTimer returns handlers that can defer a send. Compose calls this;
// without it a scheduling request refuses rather than accept a moment nothing
// will wake at.
func (h Handlers) WithScheduleTimer(timer ScheduleTimer) Handlers {
	h.timer = timer
	return h
}

// WithReviewCloser returns handlers whose store closes the review a cancelled
// message leaves behind. It lives on the STORE for the notifier's reason: the
// cancel is written there, and the handlers carry their own store instance.
func (h Handlers) WithReviewCloser(closer ReviewCloser) Handlers {
	h.store = h.store.WithReviewCloser(closer)
	return h
}

// WithReviewLookup returns handlers whose store can answer which review stands
// over a held message, so a scheduled row carries a route to it.
func (h Handlers) WithReviewLookup(lookup ReviewLookup) Handlers {
	h.store = h.store.WithReviewLookup(lookup)
	return h
}

// WithDeliveryLadder returns handlers whose scheduled rows report how many
// attempts a delivery gets.
func (h Handlers) WithDeliveryLadder(maxAttempts int) Handlers {
	h.store = h.store.WithDeliveryLadder(maxAttempts)
	return h
}

// WithHeldNotifier returns handlers whose store raises the inbox card when a
// message is stopped. The notifier lives on the STORE because that is where a
// hold is written, and the handlers carry their own store instance.
func (h Handlers) WithHeldNotifier(notifier HeldNotifier) Handlers {
	h.store = h.store.WithHeldNotifier(notifier)
	return h
}

// ListScheduledSends answers with the caller's own waiting messages.
func (h Handlers) ListScheduledSends(w http.ResponseWriter, r *http.Request, params activitiesapi.ListScheduledSendsParams) {
	var filter ScheduledSendFilter
	if params.Status != nil {
		filter.Status = string(*params.Status)
	}
	if params.Open != nil {
		filter.OpenOnly = *params.Open
	}
	if params.ActivityId != nil {
		filter.ActivityID = new(ids.UUID(*params.ActivityId))
	}
	rows, err := h.store.ListScheduledSends(r.Context(), filter)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, scheduledSendResponses(rows))
}

// ListScheduledSendHistory answers with one page of the caller's finished messages.
func (h Handlers) ListScheduledSendHistory(w http.ResponseWriter, r *http.Request, params activitiesapi.ListScheduledSendHistoryParams) {
	rows, page, err := h.store.ScheduledSendHistory(r.Context(), params.Cursor, params.Limit)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, activitiesapi.ScheduledSendHistoryResponse{
		Data: scheduledSendResponses(rows), Page: page.PageInfo(),
	})
}

// ListScheduledSendChecks answers what the engine would decide now about each
// of the caller's waiting messages.
func (h Handlers) ListScheduledSendChecks(w http.ResponseWriter, r *http.Request) {
	checks, err := h.store.CheckWaitingSends(r.Context(), h.preview, sendCheckBudget)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	out := activitiesapi.ScheduledSendChecksResponse{Data: make([]activitiesapi.ScheduledSendCheck, 0, len(checks))}
	for _, check := range checks {
		entry := activitiesapi.ScheduledSendCheck{Id: openapi_types.UUID(check.ID), Version: check.Version}
		if check.Preview != nil {
			entry.Preview = new(previewResponse(*check.Preview))
		}
		out.Data = append(out.Data, entry)
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

func scheduledSendResponses(rows []ScheduledSend) []commonapi.ScheduledSend {
	out := make([]commonapi.ScheduledSend, 0, len(rows))
	for _, row := range rows {
		out = append(out, ScheduledSendResponse(row))
	}
	return out
}

// GetScheduledSend answers with one of the caller's waiting messages. Its files
// resolve here and not on the list, which every page polls.
func (h Handlers) GetScheduledSend(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	row, err := h.store.GetScheduledSend(r.Context(), ids.UUID(id))
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	files, err := h.store.scheduledFilesOf(r.Context(), row)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	out := ScheduledSendResponse(row)
	withScheduledFiles(&out, files)
	httperr.WriteJSON(w, http.StatusOK, out)
}

// RescheduleScheduledSend moves a waiting message to a different moment.
func (h Handlers) RescheduleScheduledSend(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ activitiesapi.RescheduleScheduledSendParams) {
	var req activitiesapi.RescheduleSendRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	version, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	if version == nil {
		// Required rather than optional: two surfaces moving one message must
		// not silently resolve to whichever wrote last.
		httperr.Write(w, r, httperr.Validation("If-Match",
			"missing_if_match", "moving a scheduled send needs the version you last read"))
		return
	}
	schedule, err := ParseSendSchedule(&req.ScheduledAt, &req.ScheduledTz, req.ScheduledIntent)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	if schedule == nil {
		writeStoreErr(w, r, &InvalidScheduleError{Field: FieldScheduledAt, Reason: "is required when rescheduling"})
		return
	}
	row, err := h.store.RescheduleScheduledSend(r.Context(), ids.UUID(id), *schedule, *version, h.timer, h.consent, h.delivery)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, ScheduledSendResponse(row))
}

// CancelScheduledSend withdraws a waiting message.
func (h Handlers) CancelScheduledSend(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if err := h.store.CancelScheduledSend(r.Context(), ids.UUID(id)); err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ScheduledSendResponse renders one row onto the wire, without its files.
func ScheduledSendResponse(row ScheduledSend) commonapi.ScheduledSend {
	out := commonapi.ScheduledSend{
		Id:              openapi_types.UUID(row.ID),
		Status:          commonapi.ScheduledSendStatus(row.Status),
		ScheduledAt:     row.ScheduledAt,
		ScheduledIntent: row.IntentWire(),
		ScheduledTz:     row.ScheduledTZ,
		Subject:         row.Subject,
		// The To LINE, derived the way the send derives it. row.Recipients is
		// the merged consent superset — every To, Cc AND Bcc — so rendering it
		// raw would put blind copies in a field the rep reads as visible.
		To:        emailList(ToRecipients(row.Recipients, row.Cc, row.Bcc)),
		Version:   row.Version,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
		Timed:     new(!row.BornHeld),
	}
	out.RecipientContacts = recipientContactsOnWire(row)
	// The route back to the work that would unstop a held message. Omitted
	// rather than sent as a zero uuid when no review stands over it: a caller
	// reading an id of nobody would follow it and be told it does not exist.
	if !row.ReviewID.IsZero() {
		review := openapi_types.UUID(row.ReviewID)
		out.ReviewId = &review
		if len(row.ReviewActions) > 0 {
			actions := row.ReviewActions
			out.ReviewActions = &actions
		}
	}
	if cc := emailList(row.Cc); len(cc) > 0 {
		out.Cc = &cc
	}
	if bcc := emailList(row.Bcc); len(bcc) > 0 {
		out.Bcc = &bcc
	}
	if row.Body != "" {
		body := row.Body
		out.Body = &body
	}
	out.HtmlBody = optional.NonEmpty(row.frozen.HTMLBody)
	out.DraftRef = optional.NonEmpty(row.frozen.DraftRef)
	out.OperatorReason = optional.NonEmpty(row.frozen.OperatorReason)
	out.ChannelProvider = optional.NonEmpty(row.frozen.ChannelProvider)
	if row.Anchor.UUID != (ids.UUID{}) {
		anchor := openapi_types.UUID(row.Anchor.UUID)
		out.AnchorActivityId = &anchor
	}
	// The caller's own frozen input, echoed to its author and nobody else: the
	// read is scoped to scheduled_by, and every door that ACTS on these links —
	// the preview, the fire — re-probes each one through the caller's row scope
	// before the engine sees it. A record the scheduler can no longer read is
	// refused there, not hidden here, because a list that silently dropped one
	// would have the preview ask a narrower question than the fire.
	if len(row.Links) > 0 {
		links := linksOnWire(row.Links)
		out.Links = &links
	}
	// Only a category the wire's enum publishes. The store type also names the
	// five controller-only categories, which the door refuses and the fire
	// refuses again; a row that carried one anyway must not reach a client as
	// a value outside its own contract.
	if row.Context.Valid() && !row.Context.ServesTheSubject() {
		claimed := commonapi.CommunicationContext(row.Context)
		out.CommunicationContext = &claimed
	}
	if row.MarketingPurpose != "" {
		purpose := row.MarketingPurpose
		out.MarketingPurpose = &purpose
	}
	if row.ConsentPurpose != "" {
		purpose := row.ConsentPurpose
		out.ConsentPurpose = &purpose
	}
	if evidence, named := evidenceOnWire(row.Evidence); named {
		out.Evidence = &evidence
	}
	out.RecipientCountries = countriesOnWire(row.Evidence.RecipientCountries)
	if row.ActivityID != (ids.UUID{}) {
		activityID := openapi_types.UUID(row.ActivityID)
		out.ActivityId = &activityID
	}
	if row.HeldReason != "" {
		reason := commonapi.ScheduledSendHeldReason(row.HeldReason)
		out.HeldReason = &reason
	}
	withDelivery(&out, row)
	return out
}

// withDelivery puts the fired message's delivery on the wire: its state, why
// it parked and when it was sent. It also says which delivery verbs the
// sender may use.
func withDelivery(out *commonapi.ScheduledSend, row ScheduledSend) {
	if row.DeliveryStatus != "" {
		state := commonapi.ScheduledSendDeliveryStatus(row.DeliveryStatus)
		out.DeliveryStatus = &state
	}
	out.DeliveryOutcome = optional.NonEmpty(row.DeliveryOutcome)
	if row.DeliveryStatus == "parked" {
		out.DeliveryReasonCode = optional.NonEmpty(deliveryreason.Code(row.DeliveryOutcome))
	}
	out.SentAt = row.SentAt
	out.CanSendAgain = &row.CanSendAgain
	out.CanRetryDelivery = new(waitingRefusal(row) == nil)
	out.CanCancelDelivery = new(stopRefusal(row) == nil)
	if !row.DeliveryHasState {
		return
	}
	out.DeliveryAttempts = &row.DeliveryAttempts
	out.DeliveryHandoverStarted = &row.DeliveryHandoverStarted
	if row.DeliveryMaxAttempts > 0 {
		out.DeliveryMaxAttempts = &row.DeliveryMaxAttempts
	}
	if row.DeliveryStatus == "in_progress" {
		out.DeliveryLastFault = optional.NonEmpty(row.DeliveryLastFault)
	}
}

func withScheduledFiles(out *commonapi.ScheduledSend, files resolvedFiles) {
	if len(files.attachable) > 0 {
		attachments := ApprovalPreviewFiles(files.attachable)
		out.Attachments = &attachments
	}
	if files.unavailable > 0 {
		unavailable := files.unavailable
		out.AttachmentsUnavailable = &unavailable
	}
}

// ApprovalPreviewFiles renders files a send would carry as a reader sees them,
// without the checksum the delivery keeps.
func ApprovalPreviewFiles(files []OutboundFile) []commonapi.ApprovalPreviewFile {
	out := make([]commonapi.ApprovalPreviewFile, 0, len(files))
	for _, file := range files {
		out = append(out, commonapi.ApprovalPreviewFile{
			Id:          openapi_types.UUID(file.AttachmentID),
			Filename:    file.Filename,
			ContentType: file.ContentType,
			ByteSize:    file.ByteSize,
		})
	}
	return out
}

// linksOnWire is linkInputsOf read backwards: the frozen records a scheduled
// message names, in the shape a caller supplied them.
func linksOnWire(links []ActivityLinkInput) []commonapi.ActivityLinkInput {
	out := make([]commonapi.ActivityLinkInput, 0, len(links))
	for _, l := range links {
		out = append(out, commonapi.ActivityLinkInput{
			EntityType: commonapi.ActivityLinkInputEntityType(l.EntityType),
			EntityId:   openapi_types.UUID(l.EntityID),
		})
	}
	return out
}

// evidenceOnWire is evidenceFrom read backwards. The second value says whether
// anything was named, so a message with no evidence omits the block rather than
// sending six nulls a client would have to read as "none".
func evidenceOnWire(e commsauthz.Evidence) (commonapi.CommunicationEvidence, bool) {
	var out commonapi.CommunicationEvidence
	named := false
	name := func(into **openapi_types.UUID, id ids.UUID) {
		if id == (ids.UUID{}) {
			return
		}
		wire := openapi_types.UUID(id)
		*into = &wire
		named = true
	}
	name(&out.ActivityId, e.ActivityID)
	name(&out.DealId, e.DealID)
	name(&out.InvoiceId, e.InvoiceID)
	name(&out.ContractId, e.ContractID)
	name(&out.ConsentEventId, e.ConsentEventID)
	name(&out.BasisId, e.BasisID)
	return out, named
}

// emailList renders stored addresses onto the wire's email type.
func emailList(addresses []string) []openapi_types.Email {
	out := make([]openapi_types.Email, 0, len(addresses))
	for _, addr := range addresses {
		out = append(out, openapi_types.Email(addr))
	}
	return out
}

// ParseToolSchedule reads a tool call's optional scheduling fields, where a
// left-out field arrives as "". The instant is parsed here, before anything is
// staged, so an approver never sees a message whose moment cannot be read.
func ParseToolSchedule(at, tz string, intent *commonapi.IntentTime) (*SendSchedule, error) {
	var instant *time.Time
	if at != "" && intent == nil {
		parsed, err := time.Parse(time.RFC3339, at)
		if err != nil {
			return nil, &InvalidScheduleError{Field: FieldScheduledAt, Reason: "is not an RFC3339 instant"}
		}
		instant = &parsed
	}
	var zone *string
	if tz != "" {
		zone = &tz
	}
	return ParseSendSchedule(instant, zone, intent)
}

// ParseSendSchedule reads the optional scheduling fields both send requests carry.
// Nil means send now, which is what every caller before ADR-0104 meant.
//
// One spelling for both surfaces, for the same reason sendInputFrom is: a
// second copy would eventually validate one of them differently, and "send
// later" would mean something subtly different depending on which button the
// rep pressed.
func ParseSendSchedule(at *time.Time, tz *string, intent *commonapi.IntentTime) (*SendSchedule, error) {
	if intent != nil {
		return scheduleFromIntent(intent)
	}
	if at == nil && tz == nil {
		// Neither field sent: send now, which is what every caller before
		// ADR-0104 meant and what a composer that never shows the control
		// still means. A nil schedule is the ANSWER here, not a missing one.
		return nil, nil //nolint:nilnil // "send now" IS the answer for an optional schedule, not a missing value.
	}
	if at == nil {
		return nil, &InvalidScheduleError{Field: FieldScheduledAt, Reason: "is required when a zone is given"}
	}
	if tz == nil {
		return nil, &InvalidScheduleError{Field: FieldScheduledTZ, Reason: "is required when a moment is given"}
	}
	return &SendSchedule{At: *at, TZ: *tz}, nil
}
