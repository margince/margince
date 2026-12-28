// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"

	attachmentsapi "github.com/margince/margince/backend/internal/contracts/attachments"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// formFlag reads a boolean multipart field: absent or "false" is off, "true"
// is on. Any other spelling is refused, so a held screenshot is never filed
// live because its flag was spelled "1" or "True".
func formFlag(r *http.Request, name string) (bool, *httperr.DetailedError) {
	const on, off = "true", "false"
	switch r.FormValue(name) {
	case "", off:
		return false, nil
	case on:
		return true, nil
	default:
		return false, httperr.Validation(name, "invalid", "The "+name+" must be true or false.")
	}
}

// multipartSpillBytes is how much of an upload is held in memory before the
// rest goes to a temp file.
//
// Deliberately far below the ceiling. `ParseMultipartForm`'s argument is the
// in-memory threshold, not a cap — passing the ceiling means nothing ever
// spills, so concurrent uploads scale resident memory by their own size with no
// admission control anywhere. The body is bounded by the MaxBytesReader above
// it either way; this only decides where the bytes live while being read.
//
// So a file this size or smaller IS held in memory, by design: below a
// megabyte the spill costs more than it saves. What the threshold removes is
// the case that scales — a handful of concurrent uploads at the ceiling.
const multipartSpillBytes = 1 << 20

// entityTypeRefusal answers a file or a link sent with no record kind it can
// be filed under.
const entityTypeRefusal = "The entity_type must be one of contact, company, deal, activity, lead or project."

// errUploadLimitUnset reports that this composition never told the handler what
// its ceiling is. A wiring fault, not a request fault, so it answers 500 rather
// than refusing the caller's file for a size nobody set.
var errUploadLimitUnset = errors.New("activities: no upload ceiling configured for this role")

// WithUploadLimit returns handlers that parse an upload under the deployment's
// ceiling for this route (OPS-CFG-12). Compose calls it.
//
// The zero value refuses every upload rather than defaulting to something
// generous: an unconfigured ceiling is a wiring mistake, and a handler that
// silently invents its own number is how the chassis and the parse end up
// disagreeing about what fits.
func (h Handlers) WithUploadLimit(bytes int64) Handlers {
	h.uploadLimit = bytes
	return h
}

// FileCeiling bounds one upload's file part, and says how a larger one is refused.
type FileCeiling struct {
	Bytes  int64
	Refuse func(size, limit int64) error
}

// WithFileCeiling returns handlers that refuse a file over the ceiling's bytes.
// Compose sets one per request for a caller held below the route's own limit.
func (h Handlers) WithFileCeiling(ceiling FileCeiling) Handlers {
	h.fileCeiling = ceiling
	return h
}

// UploadAttachment stores an uploaded file against an entity. Multipart is
// parsed here (the JSON decoder cannot carry bytes); the store owns provenance
// and the write shape, and the RBAC gate that decides.
//
// The grant is asked TWICE, and the two are not the same question. Here it is
// only "may this caller write anything at all", asked before the parse so a
// refusal costs a header rather than a file; in the store it is "may this
// caller write THIS object type", asked once the body has said which.
func (h Handlers) UploadAttachment(w http.ResponseWriter, r *http.Request) {
	if h.uploadLimit <= 0 {
		// Answered as OUR fault, because it is: nobody wired the ceiling. The
		// alternative — carrying on with a zero bound — refuses the caller's
		// perfectly good file and tells them it exceeds a 0 MB limit, which
		// sends them off to shrink a file that was never the problem.
		httperr.Write(w, r, errUploadLimitUnset)
		return
	}
	// THE GRANT, BEFORE THE BYTES. The exact question — may this caller write
	// THIS object type — cannot be asked yet: the type arrives inside the body,
	// and reading the body is the cost. So the coarse half is asked first, and
	// a caller holding no write grant on anything is refused for the price of a
	// header rather than the price of a file. Without it a session with no
	// grants at all was a free amplifier: one request in, one whole upload
	// parsed and spilled, a 403 out, repeatable.
	//
	// The store still asks the exact question once the body names its object,
	// and keeps asking it — this is an early refusal, never the gate.
	if err := auth.RequireAnyObject(r.Context(), principal.ActionUpdate); err != nil {
		httperr.Write(w, r, err)
		return
	}
	// The same ceiling the chassis already applied, and applied again anyway: it
	// is what makes this handler correct when mounted without that middleware.
	// It can only ever tighten — a MaxBytesReader cannot widen a body an outer
	// one already bounded — so the two agreeing is the point, not a redundancy.
	r.Body = http.MaxBytesReader(w, r.Body, h.uploadLimit)
	// upload:route /v1/attachments — the ceiling this parse runs under is granted to that
	// path in compose.uploadCeilings, and TestEveryMultipartParseNamesItsRoute
	// holds the two together.
	//nolint:gosec // G120 wants a bound here, and the bound is the MaxBytesReader above: this argument is only the in-memory/spill threshold, and it is deliberately far below the ceiling so the parse spills rather than holding the upload resident.
	if err := r.ParseMultipartForm(multipartSpillBytes); err != nil {
		httperr.WriteMultipartRefusal(w, r, err, h.uploadLimit)
		return
	}
	entityType := r.FormValue("entity_type")
	if !commonapi.AttachmentEntityType(entityType).Valid() {
		httperr.Write(w, r, httperr.Validation("entity_type", "invalid_enum",
			entityTypeRefusal))
		return
	}
	entityID, err := ids.Parse(r.FormValue("entity_id"))
	if err != nil {
		httperr.Write(w, r, httperr.Validation("entity_id", "invalid_uuid", "The entity_id must be a UUID."))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		httperr.Write(w, r, httperr.Validation("file", codeRequired, "A file part is required."))
		return
	}
	defer func(ctx context.Context) {
		if cerr := file.Close(); cerr != nil {
			slog.WarnContext(ctx, "closing uploaded file part", "err", cerr)
		}
	}(r.Context())
	if ceiling := h.fileCeiling; ceiling.Refuse != nil && header.Size > ceiling.Bytes {
		httperr.Write(w, r, ceiling.Refuse(header.Size, ceiling.Bytes))
		return
	}

	// The agreement this document is about, when the uploader named one. An
	// absent part files the document against no contract, which is the ordinary
	// case: most client paper is not contract paper.
	var contractID *ids.UUID
	if raw := r.FormValue("contract_id"); raw != "" {
		parsed, perr := ids.Parse(raw)
		if perr != nil {
			httperr.Write(w, r, httperr.Validation("contract_id", "invalid_uuid", "The contract_id must be a UUID."))
			return
		}
		contractID = &parsed
	}

	hold, badHold := formFlag(r, "hold_for_chat_capture")
	reuse, badReuse := formFlag(r, "reuse_identical")
	forSend, badForSend := formFlag(r, "for_send")
	if bad := cmp.Or(badHold, badReuse, badForSend); bad != nil {
		httperr.Write(w, r, bad)
		return
	}

	// The part is handed on as a reader, not as bytes: the store hashes it and
	// streams it to object storage, so the whole file never has to be resident
	// at once.
	in := AttachmentInput{
		EntityType:  entityType,
		EntityID:    entityID,
		Filename:    httperr.MultipartFilename(header),
		ContentType: header.Header.Get("Content-Type"),
		Content:     file,
		ContractID:  contractID,

		HoldForChatCapture: hold,
		ForSend:            forSend,
	}
	// 200, not 201, when the sender asked for a file the record already holds
	// instead of a copy, and it was there.
	att, reused, err := h.store.upload(r.Context(), in, reuse)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	status := http.StatusCreated
	if reused {
		status = http.StatusOK
	}
	w.Header().Set("Location", "/v1/attachments/"+att.Id.String())
	httperr.WriteJSON(w, status, att)
}

// ListAttachments returns one entity's attachment metadata (cursor-paginated).
func (h Handlers) ListAttachments(w http.ResponseWriter, r *http.Request, params attachmentsapi.ListAttachmentsParams) {
	var cursor *string
	if params.Cursor != nil {
		c := string(*params.Cursor)
		cursor = &c
	}
	var limit *int
	if params.Limit != nil {
		l := int(*params.Limit)
		limit = &l
	}
	atts, page, err := h.store.ListAttachments(r.Context(),
		string(params.EntityType), ids.UUID(params.EntityId), cursor, limit)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, attachmentsapi.AttachmentListResponse{Data: atts, Page: page.PageInfo()})
}

// DownloadAttachment streams an attachment's bytes; Content-Disposition
// names the file so a browser saves it rather than rendering it inline.
func (h Handlers) DownloadAttachment(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	meta, rc, err := h.store.OpenAttachment(r.Context(), ids.UUID(id))
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	contentType := "application/octet-stream"
	if meta.ContentType != nil && *meta.ContentType != "" {
		contentType = *meta.ContentType
	}
	var size int64
	if meta.ByteSize != nil {
		size = *meta.ByteSize
	}
	httperr.StreamObject(w, r, httperr.StreamedObject{
		ContentType: contentType, Filename: meta.Filename, Size: size,
		Body: rc,
	}, "attachment "+id.String())
}

// DeleteAttachment soft-archives an attachment (its object is purged by the
// erasure/retention path, not here).
func (h Handlers) DeleteAttachment(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	if err := h.store.ArchiveAttachment(r.Context(), ids.UUID(id)); err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ListCompanyDocuments serves the account's document library. Every row is
// scoped through its own primary parent, so a file on a record the caller
// cannot read contributes neither a row nor a count (DOC-WIRE-1).
func (h Handlers) ListCompanyDocuments(w http.ResponseWriter, r *http.Request,
	id commonapi.Id, params attachmentsapi.ListCompanyDocumentsParams,
) {
	in := DocumentFilters{
		PinnedOnly: params.PinnedOnly != nil && *params.PinnedOnly,
	}
	if params.Cursor != nil {
		c := string(*params.Cursor)
		in.Cursor = &c
	}
	if params.Limit != nil {
		l := int(*params.Limit)
		in.Limit = &l
	}
	if params.Category != nil {
		c := string(*params.Category)
		in.Category = &c
	}
	if params.DocState != nil {
		s := string(*params.DocState)
		in.DocState = &s
	}
	if params.ContractId != nil {
		contractID := ids.UUID(*params.ContractId)
		in.ContractID = &contractID
	}
	docs, page, err := h.store.ListCompanyDocuments(r.Context(), ids.UUID(id), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK,
		attachmentsapi.AttachmentListResponse{Data: docs, Page: page.PageInfo()})
}

// UpdateAttachmentMetadata sets what a document means: its category, its display
// title, its lifecycle state, its pin and what it replaces (DOC-WIRE-2).
func (h Handlers) UpdateAttachmentMetadata(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req attachmentsapi.UpdateAttachmentMetadataRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	var in DocumentMetadata
	if req.Category != nil {
		c := string(*req.Category)
		in.Category = &c
	}
	if req.DocState != nil {
		s := string(*req.DocState)
		in.DocState = &s
	}
	in.Pinned = req.Pinned
	// A JSON null is an EDIT — "this document replaces nothing after all" — and
	// an absent field is not. openapi's nullable pointer collapses the two, so
	// the raw body decides which one arrived.
	if raw, present := httperr.PresentField(r, fieldTitle); present {
		in.ClearTitle = raw == nil
		if raw != nil {
			in.Title = req.Title
		}
	}
	if raw, present := httperr.PresentField(r, "supersedes_id"); present {
		in.ClearSupersedes = raw == nil
		if raw != nil && req.SupersedesId != nil {
			target := ids.UUID(*req.SupersedesId)
			in.Supersedes = &target
		}
	}
	out, err := h.store.UpdateAttachmentMetadataByUser(r.Context(), ids.UUID(id), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// FileAttachmentOnContract files an existing document as paper for a contract.
func (h Handlers) FileAttachmentOnContract(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	var req attachmentsapi.FileAttachmentOnContractRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	contractID := ids.UUID(req.ContractId)
	if contractID == ids.Nil {
		httperr.Write(w, r, httperr.Validation("contract_id", "required", "The contract_id must name a contract."))
		return
	}
	h.writeContractFiling(w, r, ids.UUID(id), &contractID)
}

// DetachAttachmentFromContract takes a document off its contract.
func (h Handlers) DetachAttachmentFromContract(w http.ResponseWriter, r *http.Request, id commonapi.Id) {
	h.writeContractFiling(w, r, ids.UUID(id), nil)
}

func (h Handlers) writeContractFiling(w http.ResponseWriter, r *http.Request, id ids.UUID, contractID *ids.UUID) {
	out, err := h.store.SetAttachmentContract(r.Context(), id, contractID)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, out)
}

// AddAttachmentLink lists a web link with a record's files.
func (h Handlers) AddAttachmentLink(w http.ResponseWriter, r *http.Request) {
	var req attachmentsapi.AddAttachmentLinkRequest
	if !httperr.Decode(w, r, &req) {
		return
	}
	if !req.EntityType.Valid() {
		httperr.Write(w, r, httperr.Validation("entity_type", "invalid_enum",
			entityTypeRefusal))
		return
	}
	in := LinkInput{
		EntityType: string(req.EntityType),
		EntityID:   ids.UUID(req.EntityId),
		URL:        req.Url,
		ContractID: (*ids.UUID)(req.ContractId),
	}
	if req.Title != nil {
		in.Title = *req.Title
	}
	if req.Category != nil {
		in.Category = string(*req.Category)
	}
	att, err := h.store.AddAttachmentLink(r.Context(), in)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	w.Header().Set("Location", "/v1/attachments/"+att.Id.String())
	httperr.WriteJSON(w, http.StatusCreated, att)
}
