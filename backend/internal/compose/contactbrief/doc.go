// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package contactbrief writes the standing relationship brief on the contact
// record page.
//
// The per-user brief cache is a kind of row in the generatedsummary store.
//
// It is the company brief applied to a contact, and the mirroring is the ruling
// rather than a coincidence (ADR-0097 D4): reuse over reinvention, so the two
// briefs cannot drift into two different sets of guarantees. Four rules carry
// over unchanged, and each one exists because its absence was a real failure.
//
// WHAT THE MODEL IS SHOWN is what decides whether this brief is worth reading.
// The input carries the claims extracted from conversations, what CHANGED about
// the relationship, the moment the page's own ladder selected, and — for each
// recent message — the server's own one-line summary of what was written, not
// its subject alone. A brief assembled from subjects, kinds and directions can
// say no more than that mail was exchanged, which is true of every contact in
// the system and worth nobody's attention.
//
// PER VIEWER. The input is assembled by running the contact's own reads AS THE
// REQUESTING CALLER, inside the normal gates. Not a filter applied afterwards:
// the scope is inherited from the caller's own gated read, so the brief can
// only describe records that caller could open themselves. A single shared
// brief would leak scoped deals and activities to a restricted reader, or tell
// the record owner less than they can already see. Two readers whose assembled
// inputs are equal share one brief: an equal fingerprint means equal facts.
//
// CACHED ON THE INPUTS, not on the record. The key is a fingerprint over the
// assembled input plus the prompt and model-routing versions. Activities,
// claims and deals move without touching the contact row, so a key derived from
// that row would serve a brief describing a relationship that has since
// changed, indefinitely. A stale-fingerprint brief is rewritten BEFORE the
// request answers, so a brief that arrives is current.
//
// DEGRADES RATHER THAN FAILS. With no model lane configured, the workspace's AI
// budget spent, or a reply the grounding filter refuses, the brief is a
// deterministic composition occupying the same component — never a blank AI
// card — and generated_by names which wrote it. The floor is not a lesser set of
// facts: it cites the same records under the same rules, and what the model adds
// is what those records add up to.
//
// EVERY SENTENCE IS CITED OR DROPPED. A sentence whose citations do not resolve
// is dropped whole rather than shown uncited: a readable claim standing on
// partial evidence is the one thing the grounding rule exists to prevent.
//
// There is no free-text ask on a contact (ADR-0096 D6). Prepared, citable
// questions may come later; a chat box is not the product.
package contactbrief
