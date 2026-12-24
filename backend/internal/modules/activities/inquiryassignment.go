// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"net/http"

	activitiesapi "github.com/margince/margince/backend/internal/contracts/activities"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// InquiryAssignment plans and writes the hand-on of a website inquiry task.
// Compose wires it, because the work spans leads and contacts.
type InquiryAssignment interface {
	Preview(context.Context, ids.ActivityID, activitiesapi.WebsiteInquiryAssignmentRequest) (activitiesapi.WebsiteInquiryAssignment, error)
	Apply(context.Context, ids.ActivityID, int64, activitiesapi.WebsiteInquiryAssignmentRequest) (activitiesapi.WebsiteInquiryAssignment, error)
}

// WithInquiryAssignment wires the inquiry hand-on into the store.
func (s *Store) WithInquiryAssignment(assignment InquiryAssignment) *Store {
	s.inquiryAssignment = assignment
	return s
}

// WithInquiryAssignment hands assignment to the handlers' store.
func (h Handlers) WithInquiryAssignment(assignment InquiryAssignment) Handlers {
	h.store.WithInquiryAssignment(assignment)
	return h
}

func (s *Store) checkInquiryAssignment(ctx context.Context, in activitiesapi.WebsiteInquiryAssignmentRequest) error {
	if err := auth.Require(ctx, "activity", principal.ActionRead); err != nil {
		return err
	}
	if err := auth.Require(ctx, "activity", principal.ActionUpdate); err != nil {
		return err
	}
	if err := auth.RequireHumanOrItsAgent(ctx); err != nil {
		return err
	}
	if (in.Mode != activitiesapi.WebsiteInquiryAssignmentRequestModeTake && in.Mode != activitiesapi.WebsiteInquiryAssignmentRequestModeAssignAndFollowUp) || ids.UUID(in.RecipientId).IsZero() {
		return apperrors.ErrInvalidArgument
	}
	if s.inquiryAssignment == nil {
		return errors.New("activities: inquiry assignment is not configured")
	}
	return nil
}

// PreviewInquiryAssignment plans a hand-on and writes nothing.
func (s *Store) PreviewInquiryAssignment(ctx context.Context, id ids.ActivityID, in activitiesapi.WebsiteInquiryAssignmentRequest) (activitiesapi.WebsiteInquiryAssignment, error) {
	if err := s.checkInquiryAssignment(ctx, in); err != nil {
		return activitiesapi.WebsiteInquiryAssignment{}, err
	}
	return s.inquiryAssignment.Preview(ctx, id, in)
}

// AssignInquiry writes a hand-on. The request must name the record and the
// versions the caller previewed.
func (s *Store) AssignInquiry(ctx context.Context, id ids.ActivityID, version int64, in activitiesapi.WebsiteInquiryAssignmentRequest) (activitiesapi.WebsiteInquiryAssignment, error) {
	if err := s.checkInquiryAssignment(ctx, in); err != nil {
		return activitiesapi.WebsiteInquiryAssignment{}, err
	}
	if version < 1 || in.RecordVersion == nil || in.RecordId == nil || in.RecordType == nil {
		return activitiesapi.WebsiteInquiryAssignment{}, apperrors.ErrInvalidArgument
	}
	if *in.RecordVersion < 1 || ids.UUID(*in.RecordId).IsZero() || (*in.RecordType != activitiesapi.WebsiteInquiryAssignmentRequestRecordTypeLead && *in.RecordType != activitiesapi.WebsiteInquiryAssignmentRequestRecordTypeContact) {
		return activitiesapi.WebsiteInquiryAssignment{}, apperrors.ErrInvalidArgument
	}
	return s.inquiryAssignment.Apply(ctx, id, version, in)
}

// PreviewWebsiteInquiryAssignment serves the assignment preview of an inquiry task.
func (h Handlers) PreviewWebsiteInquiryAssignment(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var in activitiesapi.WebsiteInquiryAssignmentRequest
	if !httperr.Decode(w, r, &in) {
		return
	}
	out, err := h.store.PreviewInquiryAssignment(r.Context(), pathID[ids.ActivityKind](id), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// AssignWebsiteInquiry serves an inquiry task's hand-on. It needs If-Match.
func (h Handlers) AssignWebsiteInquiry(w http.ResponseWriter, r *http.Request, id commonapi.Id, _ activitiesapi.AssignWebsiteInquiryParams) {
	version, ok := httperr.IfMatchVersion(w, r)
	if !ok {
		return
	}
	if version == nil {
		writeStoreErr(w, r, apperrors.ErrInvalidArgument)
		return
	}
	var in activitiesapi.WebsiteInquiryAssignmentRequest
	if !httperr.Decode(w, r, &in) {
		return
	}
	out, err := h.store.AssignInquiry(r.Context(), pathID[ids.ActivityKind](id), *version, in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}
