// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// identityOf names the external identity a create states, if it states one.
//
// Email states its Message-ID; a meeting states its calendar occurrence. Both
// are optional — most activities are neither imported nor synced — and an
// activity that states nothing simply has no identity to resolve.
func identityOf(in LogActivityInput) (kind, key string) {
	switch {
	case in.RFCMessageID != "":
		return IdentityKindMail, in.RFCMessageID
	case in.ICalUID != "" && in.ICalInstance != "":
		return IdentityKindMeeting, MeetingIdentityKey(in.ICalUID, in.ICalInstance)
	default:
		return "", ""
	}
}

// boundToKnownMessage answers the activity this message already is, when the
// other door filed it first.
//
// Four refusals, and each one falls through to an ordinary create rather than
// failing the write. A duplicate row is a visible annoyance; the alternatives
// here are worse:
//
//   - The incumbent is out of this caller's scope → they must not learn it
//     exists, so nothing is disclosed and their own row is created.
//   - A different seat wrote the incumbent, or it is no longer live → both are
//     ResolveBindableIdentity's refusals, and both answer not-found. That
//     function is where the rule about who may bind is stated, for this door and
//     the capture door alike, so neither can drift from the other.
//   - The kinds disagree → a Message-ID on a note and the same one on an email
//     are not one message.
//   - The create files it under records the incumbent is not on, and the
//     importer may not change the incumbent. Filing it there would widen who
//     reads a message they could only read.
func boundToKnownMessage(ctx context.Context, tx pgx.Tx, in LogActivityInput) (commonapi.Activity, bool, error) {
	kind, key := identityOf(in)
	if key == "" {
		return commonapi.Activity{}, false, nil
	}
	stated := append([]string{in.EmailFrom}, in.EmailTo...)
	stated = append(stated, in.EmailCc...)
	incumbent, found, err := bindableIdentityUnder(ctx, tx, kind, key, in.identityProver, stated, in.Author.AuthorID)
	if err != nil || !found {
		return commonapi.Activity{}, false, err
	}
	same, err := sameKindAs(ctx, tx, incumbent, in.Kind)
	if err != nil || !same {
		return commonapi.Activity{}, false, err
	}
	// LIVE rows only. An archived one is a message that was erased, redacted as
	// noise, or folded into another row, and handing it back would serve a
	// tombstone as though it were the message — and, for an erasure, disclose
	// that the message was erased. The arrival files its own copy instead.
	out, err := readActivityAt(ctx, tx, incumbent, storekit.LiveOnly, orWallClock(in.recordedAt))
	if errors.Is(err, apperrors.ErrNotFound) {
		// Out of scope, or no longer live. The message stays hidden and this
		// caller files their own copy, which is the answer capture reaches for
		// an incumbent it may not see.
		return commonapi.Activity{}, false, nil
	}
	if err != nil {
		return commonapi.Activity{}, false, err
	}
	if len(unfiledLinks(out, in.Links)) > 0 {
		may, err := importerMayChange(ctx, tx, incumbent)
		if err != nil || !may {
			return commonapi.Activity{}, false, err
		}
	}
	return out, true, nil
}

// unfiledLinks are the links a create asks for that bound does not carry.
func unfiledLinks(bound commonapi.Activity, asked []ActivityLinkInput) []ActivityLinkInput {
	var missing []ActivityLinkInput
	for _, link := range asked {
		if bound.Links == nil || !slices.ContainsFunc(*bound.Links, func(existing commonapi.ActivityLink) bool {
			return string(existing.EntityType) == link.EntityType && ids.UUID(existing.EntityId) == link.EntityID
		}) {
			missing = append(missing, link)
		}
	}
	return missing
}

// replayLanding is the row a log lands on when its source key is already
// here, with the meeting status the replay moved.
func replayLanding(ctx context.Context, tx pgx.Tx, in LogActivityInput) (commonapi.Activity, bool, error) {
	replay, err := replayedActivity(ctx, tx, in)
	if err != nil || replay == nil {
		return commonapi.Activity{}, false, err
	}
	moved, err := replayMovedTheMeeting(ctx, tx, *replay, in)
	return moved, true, err
}

// recognizedMessage answers the activity this message already is, when the
// other door filed it first.
//
// It is the same question the source-key replay asks, over a wider net: that
// one recognises this caller's OWN key, this one recognises the message itself
// however the other door filed it. A recognised meeting takes its new status
// the way a replayed one does — a cancellation arriving through the second door
// is still a cancellation, and dropping it would leave a meeting reading booked
// after it was called off.
func recognizedMessage(ctx context.Context, tx pgx.Tx, in LogActivityInput) (commonapi.Activity, bool, error) {
	bound, found, err := boundToKnownMessage(ctx, tx, in)
	if err != nil || !found {
		return commonapi.Activity{}, false, err
	}
	if err := attachImportedIdentityLinks(ctx, tx, bound, in); err != nil {
		return commonapi.Activity{}, false, err
	}
	bound, err = readActivityAt(ctx, tx, ids.From[ids.ActivityKind](ids.UUID(bound.Id)), storekit.LiveOnly, orWallClock(in.recordedAt))
	if err != nil {
		return commonapi.Activity{}, false, err
	}
	moved, err := replayMovedTheMeeting(ctx, tx, bound, in)
	return moved, true, err
}

// recordImportedProvenance writes what an importer stated about a message it
// handed over: who was on it, and which message it is.
//
// The address rows sit beside the contact-link rows the caller already stamped.
// Both belong: one names who this workspace knows, the other names everyone the
// message was actually addressed to.
//
// The identity claim is in THIS transaction on purpose. Two arrivals racing on
// one Message-ID both reach here, the primary key lets one through, and the
// loser is told rather than left to file a second copy of the same message.
func recordImportedProvenance(ctx context.Context, tx pgx.Tx, id ids.ActivityID, in LogActivityInput, by string) error {
	if err := stampSuppliedEmailParticipants(ctx, tx, id, in); err != nil {
		return err
	}
	kind, key := identityOf(in)
	if key == "" {
		return nil
	}
	// A lost claim is not a failure: somebody else's row holds the identity and
	// this one still stands on its own key. Whether we won is deliberately not
	// reported to the caller — see ClaimIdentity.
	_, err := ClaimIdentity(ctx, tx, id, kind, key, by)
	return err
}

// sameKindAs reports whether the incumbent is the same sort of thing as the
// arrival. A Message-ID on a note and the same one on an email are not one
// message, whatever the header says.
func sameKindAs(ctx context.Context, tx pgx.Tx, incumbent ids.ActivityID, kind string) (bool, error) {
	var have string
	if err := tx.QueryRow(ctx, `SELECT kind FROM activity WHERE id = $1`, incumbent).Scan(&have); err != nil {
		return false, err
	}
	return have == kind, nil
}

func attachImportedIdentityLinks(ctx context.Context, tx pgx.Tx, bound commonapi.Activity, in LogActivityInput) error {
	missing := unfiledLinks(bound, in.Links)
	for _, link := range missing {
		if err := mayAttach(ctx, tx, link); err != nil {
			return err
		}
		if err := CheckActivityLinkKind(in.Kind, link); err != nil {
			return err
		}
	}
	// The importer's authority over the message was checked before binding; each destination needs its attach authority.
	binding := principal.SystemActing(ctx, "system:import-identity-links")
	for _, link := range projectLinksFirst(missing) {
		if _, err := RelinkActivityInTx(binding, tx, ids.From[ids.ActivityKind](ids.UUID(bound.Id)), RelinkActivityInput{EntityType: link.EntityType, EntityID: link.EntityID}); err != nil {
			return err
		}
	}
	return nil
}

func importNamesIncumbentSeat(ctx context.Context, tx pgx.Tx, incumbent ids.ActivityID, proved AddressProver, incoming []string) (bool, error) {
	if proved == nil {
		return false, nil
	}
	var stamp string
	args := schedulingArgs{}
	if err := tx.QueryRow(ctx, `SELECT captured_by FROM activity WHERE archived_at IS NULL AND restricted_at IS NULL AND id=`+args.add(incumbent), args...).Scan(&stamp); errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	human := actingHumanOf(stamp)
	if human == "" {
		return false, nil
	}
	seat, err := ids.Parse(human)
	if err != nil {
		return false, err
	}
	for _, address := range incoming {
		owned, err := proved(ctx, tx, seat, address)
		if err != nil {
			return false, err
		}
		if owned {
			return true, nil
		}
	}
	return false, nil
}

// importAuthorHoldsMeeting answers whether the incumbent meeting came from the
// calendar or the hand of the seat a declared importer names as the author.
// Only a declared importer may state an author (provenance.AdmitSourceAuthor),
// and the importer must already be able to change the meeting. So the bind,
// which may move its status and file it under more records, grants nothing new.
func importAuthorHoldsMeeting(ctx context.Context, tx pgx.Tx, incumbent ids.ActivityID, author ids.UUID) (bool, error) {
	var stamp string
	args := schedulingArgs{}
	err := tx.QueryRow(ctx, `SELECT captured_by FROM activity WHERE archived_at IS NULL AND restricted_at IS NULL AND id=`+args.add(incumbent), args...).Scan(&stamp)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("activities: reading who holds a meeting: %w", err)
	}
	if actingHumanOf(stamp) != author.String() {
		return false, nil
	}
	return importerMayChange(ctx, tx, incumbent)
}

// importerMayChange is the one check an import passes before it moves or files a
// row it did not create. The importer acting in ctx must be able to change
// it: a seat that writes, a role that updates activities, and the row in scope.
// The live bind and the imported-copies task both ask it.
func importerMayChange(ctx context.Context, tx pgx.Tx, incumbent ids.ActivityID) (bool, error) {
	if !auth.AllowsWrite(ctx, "activity", principal.ActionUpdate) {
		return false, nil
	}
	err := auth.EnsureActivityWritableIn(ctx, tx, incumbent.UUID, true)
	if errors.Is(err, apperrors.ErrNotFound) || errors.Is(err, apperrors.ErrArchived) || errors.Is(err, apperrors.ErrPermissionDenied) {
		return false, nil
	}
	return err == nil, err
}
