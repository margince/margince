// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"mime"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/margince/margince/backend/internal/compose/historyfile"
	"github.com/margince/margince/backend/internal/modules/agents"
	"github.com/margince/margince/backend/internal/modules/contacts"
	"github.com/margince/margince/backend/internal/modules/webforms"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/platform/httpserver"
	"github.com/margince/margince/backend/internal/platform/imagenorm"
)

// Which routes carry FILES, and may therefore read a body wider than the JSON
// bound every other route rides.
//
// Declared here because it is route knowledge, and routes are composed here.
// The list is short on purpose and is the whole grant: a route absent from it
// cannot obtain the wider bound by any means, including claiming to be
// multipart. That is the property being protected — several handlers in this
// tree decode `r.Body` with no bound of their own, and two of those routes are
// unauthenticated (DCR and login). Widening on the sender's Content-Type alone
// would have handed them the file bound each for the price of a header.
//
// The operator sets the NUMBERS (OPS-CFG-12, `uploads` in margince.yaml); this
// function decides which route gets which one. Nobody chooses the list at run
// time, which is what keeps the paragraph above true.
//
// Keys are route patterns as the generated router mounts them, under /v1. A path
// that carries an id resolves to its pattern, so it finds its route's ceiling. TestEveryUploadRouteIsDeclared derives the expected set from
// the contract, so a new upload route cannot be added without appearing here.
func uploadCeilings(limits UploadLimits) map[string]int64 {
	return map[string]int64{
		"/v1/attachments":                         limits.Attachment,     // uploadAttachment
		"/v1/imports/sources":                     limits.CSVImport,      // uploadImportSource
		"/v1/connectors/{provider}/backfill/file": historyfile.Ceiling,   // uploadConnectorHistoryFile
		"/v1/shared-mailboxes/{id}/backfill/file": historyfile.Ceiling,   // uploadSharedMailboxHistoryFile
		"/v1/me/linkedin-connections":             limits.LinkedInImport, // importLinkedInConnections
		// A .vcf is a text file of a few hundred bytes per card, so it rides
		// the CSV import's ceiling rather than earning an operator dial of its
		// own — the two are the same kind of upload, a delimited address book.
		"/v1/contacts/vcard-import": limits.CSVImport, // importVCards
		// One photo a model reads, so the reading's image bound decides it.
		"/v1/contacts/card-photos":             contacts.CardPhotoUploadBytes, // importCardPhoto
		"/v1/knowledge/corpora/{id}/documents": limits.KnowledgeDocument,      // uploadCorpusDocument
		// A company mark, and the only ceiling here an operator cannot move.
		// The others bound what a workspace ACCUMULATES — attachments, imports,
		// corpora — where an installation's appetite is its own business. This
		// one bounds a single image that is re-encoded to at most 512px before
		// anything is stored, so a larger upload buys the sender nothing but
		// decode work: there is no deployment for which a different number is
		// the right one, and a dial nobody can have a reason to turn is a
		// question asked of every operator for no answer.
		"/v1/company/logo": companyLogoUploadBytes, // uploadCompanyLogo
		// The square badge, on the same terms and through the same decode: it
		// is the same kind of upload of the same company's face, so a second
		// number here would be a difference with no reason behind it.
		"/v1/company/logo/icon": companyLogoUploadBytes, // uploadCompanyLogoIcon
		// A legal entity's mark, through the same decode as the company's.
		"/v1/legal-entities/{id}/logo": companyLogoUploadBytes, // uploadLegalEntityLogo
		// A seat's own picture goes through the same decode as a mark, under the same cap
		// on the file. The form's framing is added, so a file at that cap fits.
		"/v1/me/avatar": avatarUploadBytes, // uploadMyAvatar
		// A website form post. Its contract takes multipart because a browser's
		// FormData sends it. File parts are skipped, so the bound is the form's.
		"/v1/public/forms/{form_key}": webforms.MaxBody, // submitWebForm
	}
}

// What a company mark may arrive as, which imagenorm declares because a reader of a
// STORED mark needs the same number: a mark arrived through this ceiling, so it
// cannot legitimately be larger.
const companyLogoUploadBytes = imagenorm.MaxMarkBytes

// jsonCeilings are the routes whose JSON body may exceed the JSON bound. MCP is
// the one: an agent attaches a file inline as base64, the only way the protocol carries one.
func jsonCeilings() map[string]int64 {
	return map[string]int64{"/mcp": agents.MaxMCPRequestBytes}
}

// bodyCeilingFor is the chassis's BodyCeiling for this composition, and the bound
// a tool's in-process call rides (viewDoor.bodyCeiling).
//
// THREE conditions, all required, because each closes a different door: the
// method, so a GET cannot carry a wide body; the route, so only a declared
// route can; and the media type, which picks the table the route must appear
// in, so an upload route handed JSON still rides the tight bound and the MCP
// route handed multipart does too. A request failing any of them gets the
// JSON ceiling.
//
// The route is the pattern the contract router itself resolves the path to, with
// no normalization of our own. A trailing slash or an un-cleaned segment is a path
// the router does not serve. Guessing how it would resolve one is how a grant
// ends up wider than the route list it was written from.
func bodyCeilingFor(uploads map[string]int64, routes chi.Routes) httpserver.BodyCeiling {
	byMediaType := map[string]map[string]int64{
		"multipart/form-data": uploads,
		"application/json":    jsonCeilings(),
	}
	return func(r *http.Request) int64 {
		if r.Method != http.MethodPost {
			return httperr.MaxBodyBytes
		}
		// Compared as a parsed MEDIA TYPE, not as a prefix. A prefix match also
		// accepts `multipart/form-dataX`, which `ParseMultipartForm` then rejects —
		// so the chassis and the parser would disagree about what a multipart body
		// is, and the sender would pick which one won.
		mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if err != nil {
			return httperr.MaxBodyBytes
		}
		if ceiling, declared := byMediaType[mediaType][servedRoute(routes, r)]; declared {
			return ceiling
		}
		return httperr.MaxBodyBytes
	}
}

// servedRoute names a request by the contract route that serves it. A path outside the
// contract, such as /mcp, is named as it stands.
func servedRoute(routes chi.Routes, r *http.Request) string {
	// The path chi itself routes on, so the two cannot read one request differently.
	path := r.URL.RawPath
	if path == "" {
		path = r.URL.Path
	}
	if pattern := routes.Find(chi.NewRouteContext(), r.Method, path); pattern != "" {
		return pattern
	}
	return r.URL.Path
}
