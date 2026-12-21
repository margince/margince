// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"net/http"

	crmcontracts "github.com/margince/margince/backend/internal/contracts"
	"github.com/margince/margince/backend/internal/platform/httperr"
)

const hiddenMailDefaultLimit = MailHidePageMax

func mailThreadContract(t MailThread) crmcontracts.MailHideThread {
	out := crmcontracts.MailHideThread{
		ThreadKey: t.ThreadKey, Messages: t.Messages, LastAt: t.LastAt, Subject: t.Subject,
		Protected: t.Protected, HiddenAt: t.HiddenAt,
	}
	if t.ProtectedReason != "" {
		out.ProtectedReason = new(crmcontracts.MailHideThreadProtectedReason(t.ProtectedReason))
	}
	return out
}

func mailThreadsContract(threads []MailThread) []crmcontracts.MailHideThread {
	out := make([]crmcontracts.MailHideThread, 0, len(threads))
	for _, t := range threads {
		out = append(out, mailThreadContract(t))
	}
	return out
}

func mailHideOutcomeContract(o MailHideOutcome) crmcontracts.MailHideOutcome {
	skipped := o.Skipped
	if skipped == nil {
		skipped = []string{}
	}
	return crmcontracts.MailHideOutcome{Changed: mailThreadsContract(o.Changed), Skipped: skipped}
}

// mailPage answers a page, with the key to read the next one when it is full.
func mailPage(threads []MailThread, digest string, limit int) crmcontracts.MailHidePreview {
	page := crmcontracts.MailHidePreview{Threads: mailThreadsContract(threads), Digest: digest}
	if len(threads) == limit {
		page.NextAfter = &threads[len(threads)-1].ThreadKey
	}
	return page
}

// HideMailThread hides one thread from its open email.
func (h Handlers) HideMailThread(w http.ResponseWriter, r *http.Request, threadKey string) {
	var req crmcontracts.HideMailThreadJSONBody
	// The body is optional: none is a hide with no reason.
	if r.ContentLength != 0 && !httperr.Decode(w, r, &req) {
		return
	}
	reason := ""
	if req.Reason != nil {
		reason = *req.Reason
	}
	out, err := h.store.HideMailThread(r.Context(), threadKey, reason)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, mailHideOutcomeContract(out))
}

// RestoreMailThread brings one hidden thread back.
func (h Handlers) RestoreMailThread(w http.ResponseWriter, r *http.Request, threadKey string) {
	out, err := h.store.RestoreMailThread(r.Context(), threadKey)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, mailHideOutcomeContract(out))
}

// ListHiddenMail pages the hidden threads the caller may restore.
func (h Handlers) ListHiddenMail(w http.ResponseWriter, r *http.Request, params crmcontracts.ListHiddenMailParams) {
	limit, after := hiddenMailDefaultLimit, ""
	if params.Limit != nil {
		limit = *params.Limit
	}
	if params.After != nil {
		after = *params.After
	}
	threads, err := h.store.ListHiddenMail(r.Context(), after, limit)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, mailPage(threads, "", limit))
}

// PreviewMailHide lists a page of threads a hide or restore would change.
func (h Handlers) PreviewMailHide(w http.ResponseWriter, r *http.Request) {
	var req crmcontracts.PreviewMailHideJSONRequestBody
	if !httperr.Decode(w, r, &req) {
		return
	}
	sel := MailHideSelect{}
	if req.ThreadIds != nil {
		sel.ThreadKeys = *req.ThreadIds
	}
	if req.Sender != nil {
		sel.Sender = *req.Sender
	}
	if req.Domain != nil {
		sel.Domain = *req.Domain
	}
	after := ""
	if req.After != nil {
		after = *req.After
	}
	threads, digest, err := h.store.PreviewMailHide(r.Context(), req.Action == crmcontracts.PreviewMailHideJSONBodyAction("restore"), sel, after, req.Limit)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, mailPage(threads, digest, req.Limit))
}

// ActivateMailHide changes exactly the reviewed page.
func (h Handlers) ActivateMailHide(w http.ResponseWriter, r *http.Request) {
	var req crmcontracts.ActivateMailHideJSONRequestBody
	if !httperr.Decode(w, r, &req) {
		return
	}
	reason := ""
	if req.Reason != nil {
		reason = *req.Reason
	}
	out, err := h.store.ActivateMailHide(r.Context(), req.Action == crmcontracts.ActivateMailHideJSONBodyAction("restore"), string(req.Scope), req.ThreadIds, req.Digest, reason)
	if err != nil {
		writeStoreErr(w, r, err)
		return
	}
	httperr.WriteJSON(w, http.StatusOK, mailHideOutcomeContract(out))
}
