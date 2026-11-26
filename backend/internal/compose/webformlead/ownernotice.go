// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webformlead

import (
	"context"
	"errors"
	"fmt"

	openapi_types "github.com/oapi-codegen/runtime/types"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/modules/activities"
	"github.com/margince/margince/backend/internal/modules/webforms"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// Post is one landed post whose record's owner is to be told. It names the form
// and the record, never what the visitor wrote.
type Post struct {
	Owner      ids.UserID
	RecordType string
	RecordID   ids.UUID
	FormName   string
	SourceKey  string
}

// OwnerTeller raises a post's notice for its owner. compose supplies it, where
// the notice and its mail are written.
type OwnerTeller func(ctx context.Context, post Post) error

// tellOwner tells the owner of the record the post landed on. A record nobody
// owns tells nobody: the unassigned queue is where it is seen.
func (l Lander) tellOwner(ctx context.Context, landing webforms.Landing, target activities.ActivityLinkInput) error {
	owner, owned, err := l.ownerOf(ctx, target)
	if err != nil || !owned {
		return err
	}
	return l.tell(ctx, Post{
		Owner: ids.From[ids.UserKind](owner), RecordType: target.EntityType, RecordID: target.EntityID,
		FormName: landing.FormName, SourceKey: landing.SourceKey,
	})
}

// ownerOf reads who owns the record now, after the lead writer's own fallbacks.
func (l Lander) ownerOf(ctx context.Context, target activities.ActivityLinkInput) (ids.UUID, bool, error) {
	var owner *openapi_types.UUID
	var err error
	switch target.EntityType {
	case (ids.LeadID{}).EntityType():
		var lead crmcontracts.Lead
		lead, err = l.leads.GetLead(ctx, ids.From[ids.LeadKind](target.EntityID), storekit.LiveOnly)
		owner = lead.OwnerId
	case (ids.ContactID{}).EntityType():
		var contact crmcontracts.Contact
		contact, err = l.leads.GetContact(ctx, ids.From[ids.ContactKind](target.EntityID), storekit.LiveOnly)
		owner = contact.OwnerId
	default:
		return ids.Nil, false, nil
	}
	// A record gone since the note, or one the intake may not read, has nobody
	// it can name; the visitor's post is not refused over who hears of it.
	if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrPermissionDenied) {
		return ids.Nil, false, nil
	}
	if err != nil {
		return ids.Nil, false, fmt.Errorf("compose: reading the owner of the post's record: %w", err)
	}
	if owner == nil {
		return ids.Nil, false, nil
	}
	return ids.UUID(*owner), true, nil
}
