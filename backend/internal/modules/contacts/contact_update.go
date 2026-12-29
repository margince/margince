// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// Editing a contact: the partial write, the patch it builds, and the images its
// audit row records.

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	eventsapi "github.com/margince/margince/backend/internal/contracts/events"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/greetingregister"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/optional"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
	"github.com/margince/margince/backend/internal/shared/kernel/relationshipmark"
	"github.com/margince/margince/backend/internal/shared/ports/fieldcatalog"
)

// UpdateContactInput is a partial write; Clear below says "set this to NULL".
type UpdateContactInput struct {
	// Clear names the wire fields to set to NULL. A JSON null cannot say so —
	// it decodes to a nil pointer and reads as "not supplied" — so the
	// reversal path names them here instead.
	Clear []string
	// Trail names what the audit trail calls this write; zero is an update.
	Trail     storekit.AuditTrail
	FullName  *string
	FirstName *string
	LastName  *string
	Title     *string
	OwnerID   *ids.UserID
	// Visibility moves a contact between 'workspace' and 'owner', in either
	// direction, for anybody the write gate admits. Narrowing stays open because
	// the sender classifier publishes contacts with no human approving it, and
	// its owner must be able to take that back.
	Visibility *string
	// RelationshipMark marks the contact; clearing it goes through Clear. The
	// setter is read from the signed-in principal, never from the caller.
	RelationshipMark *relationshipmark.Mark
	// GreetingRegister is how a message to the contact opens; clearing it goes
	// through Clear.
	GreetingRegister *greetingregister.Register
	Salutation       *commonapi.Salutation
	Social           map[string]any
	// LinkedInURL is the top-level spelling of Social's linkedin key; a
	// cleared linkedin_url in Clear removes the link.
	LinkedInURL *string
	Address     *commonapi.Address
	// Emails replaces the contact's live addresses when non-nil. nil is "not
	// supplied" and leaves the stored rows standing, exactly as Social is —
	// the distinction matters for an import whose file carried no email
	// column at all, which must not read as "this contact now has none".
	Emails []ContactEmailInput
	// Phones replaces the contact's live numbers when non-nil, with the same
	// nil-vs-empty distinction Emails carries.
	Phones    []ContactPhoneInput
	IfVersion *int64
	Source    string
	// CustomFields carries the request body's cf_* keys. A key no active catalog
	// column takes is refused (storekit.CheckCustomValues).
	CustomFields map[string]any
	// ConvertLeadIDs are the live leads that hold an address or profile this
	// edit gives the contact, which the user chose to convert into it.
	ConvertLeadIDs []ids.LeadID
	// converting is ConvertLeadIDs once checked against the holders under the
	// identity locks; only that check sets it.
	converting []ids.LeadID
}

// UpdateContact applies a partial write under the caller's If-Match version,
// replacing the child rows the input names and leaving the ones it does not.
func (s *Store) UpdateContact(ctx context.Context, id ids.ContactID, in UpdateContactInput) (commonapi.Contact, error) {
	if err := auth.Require(ctx, "contact", principal.ActionUpdate); err != nil {
		return commonapi.Contact{}, err
	}
	var out commonapi.Contact
	err := s.tx(ctx, func(tx pgx.Tx) error {
		active, err := s.activeColumnsIn(ctx, tx, "contact")
		if err != nil {
			return err
		}
		out, err = s.updateContactInTx(ctx, tx, id, in, active)
		return err
	})
	return out, s.AskHolderToShare(ctx, err)
}

// updateContactInTx is the edit on the caller's transaction, then the contact
// as it now stands.
func (s *Store) updateContactInTx(
	ctx context.Context, tx pgx.Tx, id ids.ContactID, in UpdateContactInput, active []fieldcatalog.Column,
) (commonapi.Contact, error) {
	edit, err := s.writeContactInTx(ctx, tx, id, in, active)
	if err != nil {
		return commonapi.Contact{}, err
	}
	if !edit.changed {
		return withContactCreator(ctx, tx, edit.current)
	}
	out, err := readContact(ctx, tx, id, storekit.LiveOnly, active)
	if err != nil {
		return out, fmt.Errorf("read updated contact: %w", err)
	}
	return out, nil
}

// writeContactInTx is the edit itself, on the caller's transaction. It runs the
// write check and the patch, replaces the child rows and records what it did.
// It reads nothing back for a caller.
//
//nolint:cyclop // one edit applies each optional field in turn; splitting it would scatter the single write it records.
//gate:parent-version-door
func (s *Store) writeContactInTx(
	ctx context.Context, tx pgx.Tx, id ids.ContactID, in UpdateContactInput, active []fieldcatalog.Column,
) (recordEdit[commonapi.Contact], error) {
	var out recordEdit[commonapi.Contact]
	// The replace-sets ask the write check again, so they take the same answer
	// on whether an open task counts.
	editCtx := auth.ContentEdit(ctx, in.OwnerID != nil, in.Clear)
	if err := ensureContactUpdateAuthority(editCtx, tx, id, in); err != nil {
		return out, err
	}
	in, err := linkedInURLFolded(in)
	if err != nil {
		return out, err
	}
	if err := s.lockConvertStops(ctx, tx, id, in.ConvertLeadIDs); err != nil {
		return out, err
	}
	current, err := readContactToEdit(ctx, tx, id, in, active)
	if err != nil {
		return out, fmt.Errorf("read contact before update: %w", err)
	}

	if err := refuseUnreadableResult(current, in); err != nil {
		return out, err
	}
	if err := ensureContactHandOn(ctx, tx, (*ids.UUID)(current.OwnerId), in.OwnerID); err != nil {
		return out, err
	}
	// Before the patch and the lane locks, so a rename through the parts is
	// patched, locked and re-checked as a full_name edit is.
	in, p, err := contactEditPatch(ctx, current, in, active)
	if err != nil {
		return out, err
	}
	// The If-Match check comes first. The replace-sets write child rows before the
	// guarded write could refuse a stale version. A stale version also answers 409
	// before a refused custom field answers 422.
	if err := storekit.EnsureVersionMatches(current.Version, in.IfVersion); err != nil {
		return out, err
	}
	if err := storekit.SetCustomFieldPatchIn(ctx, tx, p, active, in.CustomFields, current.AdditionalProperties); err != nil {
		return out, err
	}
	if err := admitEditLeadHolders(ctx, tx, id, current, &in); err != nil {
		return out, err
	}
	if err := lockEditedContactLanes(ctx, tx, id, current, in); err != nil {
		return out, err
	}
	setsChanged, err := applyContactReplaceSets(editCtx, tx, id, current, in, active)
	if err != nil {
		return out, err
	}
	if setsChanged.any {
		// A replace-set changes no column on the row, so this bump carries the
		// version guard and the audit row.
		p.Set("updated_at", current.UpdatedAt, time.Now().UTC())
	}
	if p.Empty() {
		return recordEdit[commonapi.Contact]{current: current}, nil
	}

	if err := guardVisibilityWrite(ctx, tx, p, id, current, in.Visibility); err != nil {
		return out, err
	}
	if err := p.ApplyGuarded(ctx, tx, "contact", id.UUID, in.IfVersion); err != nil {
		if constraint, ok := storekit.CheckViolation(err); ok && constraint == "contact_owner_private_names_its_owner" {
			return out, &RequiredFieldError{Field: filterOwnerID}
		}
		return out, fmt.Errorf("apply contact patch: %w", err)
	}
	// AFTER the addresses are replaced, never before: the cohort pass
	// selects the correspondence to attach by reading this contact's live
	// contact_email rows, so running it first would file mail from an
	// address the same patch is removing — and the replacement archives
	// the address without retracting the links.
	if err := s.carryHistoryIfPublished(ctx, tx, id, current, in); err != nil {
		return out, err
	}
	if err := recordContactUpdate(ctx, tx, id, p, current, in, setsChanged); err != nil {
		return out, err
	}
	if err := recheckIfEdited(ctx, tx, id, current.FullName, in, setsChanged.emails || setsChanged.phones, s.consumerMailMatcher); err != nil {
		return out, err
	}
	if err := s.convertEditedLeads(ctx, tx, id, in.converting); err != nil {
		return out, err
	}
	owner := ownerAfterEdit(p, (*ids.UUID)(current.OwnerId), in.OwnerID)
	return recordEdit[commonapi.Contact]{current: current, changed: true},
		s.followShareOwnerTx(ctx, tx, entityContact, id.UUID, (*ids.UUID)(current.OwnerId), owner)
}

// recordContactUpdate writes the audit row and the contact.updated event of
// one edit, in the edit's transaction.
func recordContactUpdate(
	ctx context.Context, tx pgx.Tx, id ids.ContactID, p *storekit.Patch, current commonapi.Contact,
	in UpdateContactInput, sets replaceSetsChange,
) error {
	before, after := contactChangeImages(p, current, in, sets)
	auditID, err := storekit.AuditWithTrail(ctx, tx, in.Trail, "contact", id.UUID, before, after)
	if err != nil {
		return fmt.Errorf("audit contact update: %w", err)
	}
	if err := storekit.EmitEvent(ctx, tx, auditID, id.UUID, eventsapi.PublicEventContactUpdated{ChangedFields: after}); err != nil {
		return fmt.Errorf("emit contact.updated: %w", err)
	}
	return nil
}

// Child sets are separate rows, so their audit images supplement the column
// patch. Social is merged, so its images hold only the keys that moved.
func contactChangeImages(
	p *storekit.Patch, current commonapi.Contact, in UpdateContactInput, sets replaceSetsChange,
) (before, after map[string]any) {
	before, after = p.Before(), p.After()
	if in.Social != nil && sets.any {
		if was, now := socialKeysThatMoved(current.Social, sets.social); len(now) > 0 {
			before["social"], after["social"] = was, now
		}
	}
	if sets.emails {
		recordEmails(before, after, current.Emails, sets.emailRows)
	}
	if sets.phones {
		recordPhones(before, after, current.Phones, sets.phoneRows)
	}
	return before, after
}

// linkedInURLFolded moves the update's linkedin_url, set or cleared, into its
// social map, which writes the LinkedIn row.
func linkedInURLFolded(in UpdateContactInput) (UpdateContactInput, error) {
	cleared := slices.Contains(in.Clear, linkedinURLField)
	social, err := socialWithLinkedInURL(in.Social, in.LinkedInURL, cleared)
	if err != nil {
		return in, err
	}
	in.Social, in.LinkedInURL = social, nil
	in.Clear = slices.DeleteFunc(slices.Clone(in.Clear), func(field string) bool { return field == linkedinURLField })
	return in, nil
}

// readContactToEdit reads the row the edit decides on. A name edit decides from
// the stored parts, and a set edit records the stored rows as its before image.
// So both read under the row lock, which comes first in the lock order
// (lockorder.go).
func readContactToEdit(
	ctx context.Context, tx pgx.Tx, id ids.ContactID, in UpdateContactInput, active []fieldcatalog.Column,
) (commonapi.Contact, error) {
	if movesANamePart(in) || in.FullName != nil || in.Emails != nil || in.Phones != nil {
		if _, err := storekit.LockRow(ctx, tx, "contact", id.UUID, storekit.LiveOnly); err != nil {
			return commonapi.Contact{}, err
		}
	}
	return readContactRow(ctx, tx, id, storekit.LiveOnly, active)
}

// movesANamePart reports whether the update sets or clears first_name or last_name.
func movesANamePart(in UpdateContactInput) bool {
	return in.FirstName != nil || in.LastName != nil ||
		slices.Contains(in.Clear, columnFirstName) || slices.Contains(in.Clear, columnLastName)
}

// contactEditPatch reads the edit as written and builds the column patch. It
// refuses a typed or imported name, or the full name its parts join to, past ContactNameLimit.
func contactEditPatch(
	ctx context.Context, current commonapi.Contact, in UpdateContactInput, active []fieldcatalog.Column,
) (UpdateContactInput, *storekit.Patch, error) {
	in = updateAsWritten(current, in, active)
	if typedWrite(ctx) || storekit.ImportRunOf(ctx) != nil {
		if err := checkChangedContactNames(current, in); err != nil {
			return in, nil, err
		}
	}
	setter, err := relationshipMarkSetter(ctx, in)
	if err != nil {
		return in, nil, err
	}
	p, err := buildContactPatch(current, in, setter)
	return in, p, err
}

// updateAsWritten completes the input with what the request implies: the core
// fields cleared to NULL, the name parts a rename drops, and the display name.
func updateAsWritten(current commonapi.Contact, in UpdateContactInput, active []fieldcatalog.Column) UpdateContactInput {
	in = withRestatedNamePartsDropped(current, in)
	in.Clear = append(storekit.CoreFieldClears(in.Clear, active, in.CustomFields), namePartsARenameDrops(current, in)...)
	in.FullName = displayNameAfter(current, in)
	return in
}

// withRestatedNamePartsDropped forgets a supplied name part equal to the stored
// one: restating a part moves nothing, so a rename still drops it.
func withRestatedNamePartsDropped(current commonapi.Contact, in UpdateContactInput) UpdateContactInput {
	if in.FirstName != nil && *in.FirstName == optional.OrEmpty(current.FirstName) {
		in.FirstName = nil
	}
	if in.LastName != nil && *in.LastName == optional.OrEmpty(current.LastName) {
		in.LastName = nil
	}
	return in
}

// namePartsARenameDrops lists each stored name part the new display name no
// longer holds as a run of its words. A greeting then never reads the name of
// the contact it was before. A part the update states decides itself.
func namePartsARenameDrops(current commonapi.Contact, in UpdateContactInput) []string {
	if in.FullName == nil || *in.FullName == current.FullName {
		return nil
	}
	words := nameWords(foldedNameKey(*in.FullName))
	var dropped []string
	for _, part := range [...]struct {
		column string
		stored *string
		stated bool
	}{
		{columnFirstName, current.FirstName, in.FirstName != nil || slices.Contains(in.Clear, columnFirstName)},
		{columnLastName, current.LastName, in.LastName != nil || slices.Contains(in.Clear, columnLastName)},
	} {
		if name := optional.OrEmpty(part.stored); !part.stated && name != "" && !containsRun(words, nameWords(foldedNameKey(name))) {
			dropped = append(dropped, part.column)
		}
	}
	return dropped
}

// displayNameAfter is the full_name an update writes. A display name that was
// the plain join of the old parts follows the new parts. One typed by hand, or
// a changed one the update sends, stays as it is. The edit form sends the
// stored full_name with every name change, so an unchanged one is no choice.
func displayNameAfter(current commonapi.Contact, in UpdateContactInput) *string {
	if in.FullName != nil && *in.FullName != current.FullName {
		return in.FullName
	}
	first, last := optional.OrEmpty(current.FirstName), optional.OrEmpty(current.LastName)
	newFirst, newLast := namePartAfter(first, in.FirstName, in.Clear, columnFirstName), namePartAfter(last, in.LastName, in.Clear, columnLastName)
	joined := JoinNameParts(newFirst, newLast)
	if joined == "" || joined == current.FullName || current.FullName != JoinNameParts(first, last) {
		return in.FullName
	}
	return &joined
}

// namePartAfter is one name column as the update leaves it.
func namePartAfter(stored string, set *string, cleared []string, field string) string {
	switch {
	case set != nil:
		return *set
	case slices.Contains(cleared, field):
		return ""
	}
	return stored
}

func buildContactPatch(current commonapi.Contact, in UpdateContactInput, markSetter string) (*storekit.Patch, error) {
	p := storekit.NewPatch()
	if in.FullName != nil {
		name, err := httperr.RequireNonBlank("full_name", *in.FullName)
		if err != nil {
			return nil, err
		}
		p.Set("full_name", current.FullName, name)
	}
	if in.FirstName != nil {
		p.Set("first_name", current.FirstName, *in.FirstName)
	}
	if in.LastName != nil {
		p.Set("last_name", current.LastName, *in.LastName)
	}
	if err := patchSalutation(p, current.Salutation, in.Salutation); err != nil {
		return nil, err
	}
	if in.Title != nil {
		p.Set("title", current.Title, *in.Title)
	}
	if in.OwnerID != nil {
		p.Set(ownerIDColumn, current.OwnerId, *in.OwnerID)
	}
	if in.Visibility != nil {
		p.Set("visibility", current.Visibility, *in.Visibility)
	}
	if err := storekit.ApplyClears(p, in.Clear, clearableContactColumns(current)); err != nil {
		return nil, err
	}
	if err := patchRelationshipMark(p, current, in, markSetter); err != nil {
		return nil, err
	}
	if err := patchGreetingRegister(p, current, in); err != nil {
		return nil, err
	}
	if err := setAddress(p, current.Address, in.Address, in.Trail); err != nil {
		return nil, err
	}
	return p, nil
}
