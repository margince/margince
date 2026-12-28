// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package contacts

// The LinkedIn export upload (ADR-0078 §2.1b).

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	openapi_types "github.com/oapi-codegen/runtime/types"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	contactsapi "github.com/margince/margince/backend/internal/contracts/contacts"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// uploaderID is whose network this upload is. The matcher is scoped to them so
// the counts reported back describe THIS upload rather than every unmatched
// ghost in the workspace.
func uploaderID(ctx context.Context) ids.UUID {
	actor, ok := principal.Actor(ctx)
	if !ok {
		return ids.Nil
	}
	return actor.UserID
}

// linkedInSpillBytes is how much of the export is held in memory before the
// rest goes to a temp file. The ceiling is the deployment's (OPS-CFG-12); this
// only decides where the bytes live while being parsed, and passing the ceiling
// here would mean nothing ever spills.
const linkedInSpillBytes = 1 << 20

// errUploadLimitUnset reports that this composition never told the handler what
// its ceiling is. A wiring fault, not a request fault, so it answers 500 rather
// than refusing the caller's file for a size nobody set.
var errUploadLimitUnset = errors.New("contacts: no upload ceiling configured for this role")

// WithUploadLimit returns handlers that parse the export under the deployment's
// ceiling for this route (OPS-CFG-12). Compose calls it. A large personal
// network is a few thousand rows of short text — well under a megabyte — so the
// default is generous for the real file and still refuses a mis-picked video
// before it reaches the CSV reader.
//
// The zero value refuses every upload rather than inventing a bound of its own:
// a handler that disagrees with the chassis about what fits produces a refusal
// no reader can act on.
func (h Handlers) WithUploadLimit(bytes int64) Handlers {
	h.uploadLimit = bytes
	return h
}

// ImportLinkedInConnections implements POST /me/linkedin-connections.
//
// `/me/`, not `/users/{id}/`: a LinkedIn network is personal, and the owner is
// the authenticated caller rather than a path segment. There is deliberately
// no way to upload someone else's network on their behalf — it would let a
// contact attribute a stranger's connections to a colleague, and the whole
// point of the feature is that "Lars knows them" means Lars.
func (h Handlers) ImportLinkedInConnections(w http.ResponseWriter, r *http.Request) {
	if h.uploadLimit <= 0 {
		// Our fault, not the caller's: nobody wired the ceiling. Carrying on
		// with a zero bound would refuse their export and blame its size.
		httperr.Write(w, r, errUploadLimitUnset)
		return
	}
	// THE GRANT, BEFORE THE BYTES. The store asks for exactly this and keeps
	// asking — but it asks after the parse, so a session that may not create a
	// contact still made the server take a whole export apart and spill it
	// before being refused, once per request and free to the sender.
	if err := auth.Require(r.Context(), entityContact, principal.ActionCreate); err != nil {
		httperr.Write(w, r, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, h.uploadLimit)
	// upload:route /v1/me/linkedin-connections — the ceiling this parse runs under is granted to that
	// path in compose.uploadCeilings, and TestEveryMultipartParseNamesItsRoute
	// holds the two together.
	//nolint:gosec // G120 wants a bound here, and the bound is the MaxBytesReader above: this argument is only the in-memory/spill threshold, and it is deliberately far below the ceiling so the parse spills rather than holding the upload resident.
	if err := r.ParseMultipartForm(linkedInSpillBytes); err != nil {
		httperr.WriteMultipartRefusal(w, r, err, h.uploadLimit)
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		httperr.Write(w, r, httperr.Validation("file", "required",
			"a file part is required — the Connections.csv from LinkedIn's data export"))
		return
	}
	// The context is passed IN rather than captured: the request's context is
	// cancelled by the time a deferred close runs on some paths, and a log
	// line that silently drops because its context is done is a log line that
	// does not exist. (Same shape as the attachment upload.)
	defer func(ctx context.Context) {
		// Logged, not ignored, and not returned: by the time this runs the
		// import has either committed or failed on its own terms, and a close
		// error changes neither. It still has to be visible — the upload is a
		// temp file the multipart reader owns, and failing to close it leaks a
		// descriptor per request, which is a slow outage rather than a loud
		// one. (Same handling as the attachment upload.)
		if cerr := file.Close(); cerr != nil {
			slog.WarnContext(ctx, "closing uploaded LinkedIn export", "err", cerr)
		}
	}(r.Context())

	result, err := h.store.ImportLinkedInConnections(r.Context(), file)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	// Matching runs here rather than on a schedule so the response can say
	// what the upload actually achieved. An import that answered "3,000
	// stored" and left the matches for an invisible nightly pass would look
	// like it had done nothing.
	if _, err := h.store.MatchLinkedInConnections(r.Context(), uploaderID(r.Context())); err != nil {
		writeStoreErr(w, r, err)
		return
	}
	// The matches a string comparison could not settle become approvals, in the
	// one inbox the product already has. Staged HERE rather than on a schedule
	// so a member who has just uploaded finds the questions waiting instead of
	// discovering them an hour later.
	if h.stageMatches != nil {
		if err := h.stageMatches(r.Context()); err != nil {
			writeStoreErr(w, r, err)
			return
		}
	}
	// The TOTALS, not this pass's delta. The matcher only considers ghosts
	// nobody has decided on, so re-importing the same export truthfully
	// reports zero new matches while twenty-six sit in the database — and a
	// card labelled "Matched to a contact" showing 0 in that state is wrong.
	confirmed, suggested, err := h.store.MyLinkedInMatchTotals(r.Context())
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, contactsapi.LinkedInImportSummary{
		Rows:      result.Rows,
		Imported:  result.Imported,
		Skipped:   result.Skipped,
		Confirmed: confirmed,
		Suggested: suggested,
	})
}

// GetMyLinkedInAccount implements GET /me/linkedin-account.
func (h Handlers) GetMyLinkedInAccount(w http.ResponseWriter, r *http.Request) {
	account, err := h.store.GetMyLinkedInAccount(r.Context())
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, linkedInAccountWire(account))
}

// SaveMyLinkedInAccount implements PUT /me/linkedin-account.
func (h Handlers) SaveMyLinkedInAccount(w http.ResponseWriter, r *http.Request) {
	var body contactsapi.SaveLinkedInAccountRequest
	if !httperr.Decode(w, r, &body) {
		return
	}
	account, err := h.store.SaveMyLinkedInAccount(r.Context(), saveLinkedInAccountInput(body))
	if err != nil {
		if input, ok := errors.AsType[*DedupeInputError](err); ok {
			httperr.Write(w, r, httperr.Validation(input.Field, "invalid_profile_url", input.Msg))
			return
		}
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, linkedInAccountWire(account))
}

// GetMyLinkedInReach implements GET /me/linkedin-reach.
func (h Handlers) GetMyLinkedInReach(w http.ResponseWriter, r *http.Request, params contactsapi.GetMyLinkedInReachParams) {
	cursor := ""
	if params.Cursor != nil {
		cursor = *params.Cursor
	}
	reach, err := h.store.MyLinkedInReach(r.Context(), params.Limit, cursor)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	accounts := make([]contactsapi.LinkedInReachAccount, 0, len(reach.Accounts))
	for _, a := range reach.Accounts {
		accounts = append(accounts, contactsapi.LinkedInReachAccount{
			CompanyId:      openapi_types.UUID(a.CompanyID),
			DisplayName:    a.DisplayName,
			Connections:    a.Connections,
			ContactsOnFile: a.ContactsOnFile,
		})
	}
	body := contactsapi.LinkedInReachResponse{
		Accounts:              accounts,
		AccountsTotal:         reach.AccountsTotal,
		UnresolvedConnections: reach.UnresolvedConnections,
	}
	if reach.Page.NextCursor != "" {
		body.NextCursor = &reach.Page.NextCursor
	}
	httperr.WriteJSON(w, http.StatusOK, body)
}

// saveLinkedInAccountInput reads one save request.
//
// Each field keeps the pointer it arrived as, because this request carries any
// subset of three independent facts. Flattened to values, a save of one field
// overwrites the other two with Go's zero. An absent URL would clear the stored
// one, and an absent answer would withhold a reach the member shares.
func saveLinkedInAccountInput(
	body contactsapi.SaveLinkedInAccountRequest,
) SaveMyLinkedInAccountInput {
	return SaveMyLinkedInAccountInput{
		ProfileURL:         body.ProfileUrl,
		Connected:          body.Connected != nil && *body.Connected,
		ReachVisibleToTeam: body.ReachVisibleToTeam,
	}
}

// linkedInAccountWire is the one place the account crosses to the wire, so the
// two handlers cannot describe the same row differently.
func linkedInAccountWire(a LinkedInAccount) contactsapi.LinkedInAccount {
	visible := a.ReachVisibleToTeam
	return contactsapi.LinkedInAccount{
		Connected:          a.ConnectedAt != nil,
		ConnectedAt:        a.ConnectedAt,
		ProfileUrl:         a.ProfileURL,
		Connections:        a.Connections,
		ReachVisibleToTeam: &visible,
	}
}

// GetCompanyLinkedInReach answers which colleagues can get the caller in at one
// account.
//
// The store takes the gates: company read, then the row probe that answers 404
// for an account this caller cannot open. This handler shapes the answer.
func (h Handlers) GetCompanyLinkedInReach(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	colleagues, err := h.store.CompanyReach(r.Context(), ids.From[ids.CompanyKind](ids.UUID(id)))
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, companyReachWire(colleagues))
}

// companyReachWire shapes the answer. The slice is built empty rather than
// left nil, so an account nobody reaches serialises as [] and not null.
// A reader cannot tell a null from a field that was never sent.
func companyReachWire(colleagues []CompanyReachColleague) contactsapi.CompanyLinkedInReachResponse {
	out := make([]contactsapi.CompanyLinkedInReachColleague, 0, len(colleagues))
	for _, c := range colleagues {
		out = append(out, contactsapi.CompanyLinkedInReachColleague{
			UserId:      openapi_types.UUID(c.UserID),
			DisplayName: c.DisplayName,
			Connections: c.Connections,
			Functions:   c.Functions,
		})
	}
	return contactsapi.CompanyLinkedInReachResponse{Colleagues: out}
}
