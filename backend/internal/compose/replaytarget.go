// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// replayTarget locates the row-scoped record inside a recorded response: its
// table, and where its id sits in the body. `activity` scopes through its links
// rather than an owner column, so it takes the link-walk primitive. A route
// that probes nothing carries the reason instead.
//
// `object` records which RBAC object governs each body. The object half of the
// gate is not re-run yet, so the field is documentation for now. The action to
// re-check is per-route data and cannot be derived. `ActionRead` is stricter
// than the original write required, so a create-only role would have every
// retry refused. The HTTP method does not carry it either, since
// `POST /v1/deals/{id}/advance`, `/merge` and `/offers/{id}/send` are updates.
// Guessing it turns legitimate retries into 403s, a worse failure than the gap.
type replayTarget struct {
	object      string // RBAC object governing the body, re-required on every replay
	objectNote  string // …or why no object grant governs it
	table       string // row-scoped table the body's record lives in
	tableField  string // …or the body field naming that table, for a polymorphic reference
	moduleProbe string // …or the key of a module-owned visibility probe, where the scope rule lives inside a module
	idPath      string // dotted path to the record id inside the recorded body
	pathParam   string // …or the route parameter naming its parent record, for a projection whose body omits it
	rowNote     string // why the body carries no row-scoped record
	// retired says the recorded body shows the route archived its own primary
	// record, so the replay probes that record for scope, not for life.
	retired func(body string) bool
	// altTable is the table to probe when the recorded body carries altMarker,
	// for a route that answers more than one record shape. A send answers its
	// activity when it went now and its scheduled send when it will go later.
	// The two ids name different tables. Probing the wrong one turns a
	// legitimate retry into a 404, which a client then "recovers" from with a
	// fresh key and a second message.
	altTable  string
	altMarker string // the body field whose presence means altTable
	// companions are the other row-scoped records a recorded body names.
	//
	// The primary record is what the replay is for. A companion is a record the
	// body points at, and pointing at one discloses that it exists. A quick
	// capture hands back the contact created plus the company it was attached
	// to. Probing only the contact returned an employer id to a caller who may
	// since have lost sight of that employer. PromoteLeadResponse has the same
	// shape twice over.
	//
	// A companion missing from the body is not a failure, because these fields
	// are optional. One that is present and no longer visible refuses the whole
	// replay. Masking it would hand the caller a body the product never
	// produced, and the caller may only retry what they can still see.
	companions []companionRef
	// claimScope is the endpoint a key is spent on when routes that make one
	// record share it. A key spent on either route is then spent on both.
	claimScope string
}

// companionRef is one record a body points at, and where its id sits.
type companionRef struct {
	table  string
	idPath string
}
