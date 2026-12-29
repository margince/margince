// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build !integration

package compose

// Two answers the task's lifecycle reaches without a database. Was a refusal
// about the SEAT rather than the task? Does a task still name its subject?

import (
	"errors"
	"fmt"
	"testing"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// A refusal about WHO the task was aimed at is retried unassigned; anything
// else is a real failure. Retrying the wrong one would mint a task nobody is
// asked to do out of an error that had nothing to do with the assignee.
func TestOnlyASeatRefusalIsRetriedUnassigned(t *testing.T) {
	t.Parallel()

	// A seat that is missing, inactive, archived or an agent: one error.
	if !unassignableSeat(fmt.Errorf("wrapped: %w", &auth.AssigneeNotAllowedError{Field: "assignee_id"})) {
		t.Error("a refused seat did not read as a seat refusal, so the deals of " +
			"everyone who has left stop being checked")
	}
	if unassignableSeat(apperrors.ErrNotFound) {
		t.Error("a missing record read as a seat refusal")
	}
	if unassignableSeat(apperrors.ErrPermissionDenied) {
		t.Error("a permission refusal read as a seat refusal — it would be retried into a " +
			"task nobody was asked to do, out of an error about something else")
	}
	if unassignableSeat(errors.New("the database went away")) {
		t.Error("an ordinary failure read as a seat refusal")
	}
}

// A task relinked to another record is not this subject's any more, and
// adopting it would hang one deal's findings off another's row.
func TestATaskNamesTheSubjectOrItIsNotAdopted(t *testing.T) {
	t.Parallel()

	deal := ids.NewV7()
	subject := subjectFindings{kind: "deal", id: deal}
	linked := func(kind string, id ids.UUID) commonapi.Activity {
		links := []commonapi.ActivityLink{{
			EntityType: commonapi.ActivityLinkEntityType(kind),
			EntityId:   openapi_types.UUID(id),
		}}
		return commonapi.Activity{Links: &links}
	}

	if !linksToSubject(linked("deal", deal), subject) {
		t.Error("a task linked to its own deal did not read as the subject's")
	}
	if linksToSubject(linked("deal", ids.NewV7()), subject) {
		t.Error("a task relinked to ANOTHER deal read as this subject's — adopting it would " +
			"hang one deal's findings off the other's row")
	}
	if linksToSubject(linked("company", deal), subject) {
		t.Error("a link of a different kind carrying the same id read as the subject's")
	}
	// A task with no links at all: nothing says it is still about this deal.
	if linksToSubject(commonapi.Activity{}, subject) {
		t.Error("a task naming nothing read as the subject's")
	}
}
