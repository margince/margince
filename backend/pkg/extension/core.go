// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package extension

import (
	"context"
	"errors"

	"github.com/margince/margince/backend/pkg/extension/crm"
)

// Core is the governed door onto the installation's own records, reached from
// a transaction the unit already holds: `tx.Core().Activities().Create(…)`.
//
// It is the only way a unit writes a core record: Tx's SQL is refused on core
// tables (ErrCoreTableRefused). A raw write would land with no audit row, no
// outbox event, no RBAC check and no attribution. This is the same write the
// product makes, minus nothing.
//
// FOUR PROPERTIES, all of them the core's and none of them the unit's:
//
//   - ONE TRANSACTION. The unit's own row and the core record commit together
//     or not at all, because the core write runs on the transaction the unit is
//     already inside. That is the whole reason this hangs off Tx rather than
//     off Runtime: a unit whose bookkeeping row and whose core record commit
//     separately has a dual write, which is exactly what the transactional
//     outbox exists to prevent.
//   - THE CALLER'S AUTHORITY, never the unit's. Every write is checked against
//     the live RBAC of the human the invocation arrived under, so a unit can
//     never write what its caller could not have written itself. A unit
//     declares no authority of its own, and there is no principal here to
//     escalate to.
//   - ATTRIBUTION. The audit row names the human as the actor and records the
//     unit beside them, so "who did this" and "what carried it" stay separate
//     answers. A unit cannot write, forge or suppress that record.
//   - THE PRODUCT'S OWN SHAPES. What a verb takes and returns is generated from
//     backend/api/crm.yaml (see the crm package), so a unit writes the record
//     the HTTP surface documents rather than a second dialect of it.
//
// WHAT IT REFUSES, and why each refusal is a refusal rather than a silence:
//
//   - A JOB TICK. A scheduled tick runs as the unit, with no human behind it,
//     so there is no authority to check a write against. Rather than invent one
//     — a system principal passes every check ever written — a tick's Core call
//     answers ErrForbidden. A tick may still write the unit's OWN tables, which
//     is what a tick is for.
//   - CUSTOM FIELDS ON A WRITE. A write's custom-field values need the field
//     catalog checked against them, which no write verb does yet. A write carrying
//     them is refused with ErrInvalid, never accepted-and-dropped. A read has no
//     such gap: it reads the catalog on the transaction the unit holds, so the
//     values come back on the record and a query may filter on them.
type Core interface {
	// Activities returns the timeline door: a unit files what happened and reads it.
	Activities() ActivityRepo
	// Deals, Companies, Signals and CustomFields are read doors; see coreread.go.
	Deals() DealRepo
	Companies() CompanyRepo
	Signals() SignalRepo
	CustomFields() CustomFieldRepo
	// Notices returns the door for telling a member about a record; see notices.go.
	Notices() NoticeRepo
	// Members returns the roster door; it needs CapabilityMembers in Extension.Needs.
	Members() MemberRepo
	// LinkSuggestions returns the door for proposing where a message belongs; see linksuggestion.go.
	LinkSuggestions() LinkSuggestionRepo
	// ChatThreads returns the read door for the threads of a connected chat channel; see chatthreads.go.
	ChatThreads() ChatThreadRepo
}

// ActivityRepo reads and writes the shared timeline, the record every other
// one hangs its history off.
type ActivityRepo interface {
	// Get answers ErrInvalid for an id that is not a UUID, and ErrNotFound for an
	// activity that is missing, archived or outside the caller's scope.
	Get(ctx context.Context, id string) (crm.Activity, error)
	List(ctx context.Context, q ActivityQuery) (Page[crm.Activity], error)

	// Create logs one activity against the subjects its links name, and returns
	// it as the product's own read shape.
	//
	// The links are checked the way the product checks them: a subject the
	// caller cannot see reads as ErrNotFound, not as a permission error, so a
	// unit cannot use this to learn which records exist.
	Create(ctx context.Context, in crm.CreateActivityRequest) (crm.Activity, error)
}

// The refusals a Core verb can answer. They are sentinels rather than typed
// errors because a unit's only reasonable response to each is a decision, not
// an inspection — and because the core's own error text must not reach a unit,
// which would make internal wording (a table name, a constraint, a SQL state) a
// surface some unit ends up parsing.
var (
	// ErrNotFound is a record that is not there, or is not the caller's to see.
	// One error for both, deliberately: distinguishing them tells a unit which
	// records exist.
	ErrNotFound = errors.New("extension: no such record")

	// ErrForbidden is the caller's own RBAC refusing the write — or a job tick,
	// which has no caller to check.
	ErrForbidden = errors.New("extension: the caller may not do that")

	// ErrRateLimited is a unit that has read more than its share this minute. It
	// is a refusal to wait out, not a fault: the same call succeeds later.
	ErrRateLimited = errors.New("extension: this unit has made too many reads this minute")

	// ErrConflict is a record that changed under the write.
	ErrConflict = errors.New("extension: the record changed under this write")

	// ErrInvalid is a request the contract does not admit.
	//
	// VALIDATE BEFORE THE DRIVER SEES IT. This is the one refusal the core
	// cannot make on a unit's behalf: a malformed argument handed straight to
	// Tx.Exec — an id that is not a UUID, a number where a timestamp belongs —
	// comes back as a database driver's parse error, which is indistinguishable
	// from a real database fault at the seam. The caller is then told the server
	// broke, and an agent is told to retry a call that can only fail again. A
	// unit that checks its own arguments and answers this instead is the only
	// thing that makes that case read correctly.
	ErrInvalid = errors.New("extension: the request is malformed")
)
