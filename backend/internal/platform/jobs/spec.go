// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package jobs

import (
	"fmt"
	"iter"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"
)

// Role is what a declared kind DOES. A dispatcher enumerates a work unit and
// enqueues one child per item, touching no record data itself; a worker does
// the work — ticked by its own schedule, or enqueued by a dispatcher and
// carrying the unit it stands for. The zero value names neither: every Spec
// compiled from the contract sets it, so a zero Role means a Spec nobody
// declared.
type Role int

// The two roles a job has. A third would be a change to what a job IS, not
// data: the health report and the metrics both read this.
const (
	Dispatcher Role = iota + 1
	Worker
)

// FanOutUnit is what one child of a fan-out stands for. A dispatcher enqueues
// one child per unit, and the unit is what makes a child row readable: a
// gmail_watch_renew_connection row is one CONNECTION's renewal, not one
// tenant's. The zero value means the kind fans out to nothing.
type FanOutUnit int

// The units the tree fans out over. FanOutInstallation is a child that stands
// for the whole installation, so its rows carry no key to group on.
const (
	FanOutInstallation FanOutUnit = iota + 1
	FanOutConnection
	FanOutBuild
)

// ArgsKey is the river_job.args key that identifies which unit a child row
// stands for: the connection or the build it was enqueued against. It lets a
// reader count a fan-out pass at the grain the dispatcher ran it at. An
// installation-grain child names no key, since there is one of it.
//
// A unit with no key answers the empty string, and subWorkspaceFanOuts skips
// it. That is right for the installation unit and wrong for any other. A unit
// added without a key would drop every kind declared with it out of the unit
// gauges. TestEveryDeclaredFanOutUnitNamesAnArgsKey reads the declared units
// and catches that. The census holds every declared child to writing the key
// its dispatcher's unit names.
//
// The zero FanOutUnit, a kind that fans out to nothing, answers the empty
// string too: it has no unit.
func (u FanOutUnit) ArgsKey() string {
	switch u {
	case FanOutConnection:
		return "connection_id"
	case FanOutBuild:
		return "build_id"
	}
	return ""
}

// FanOutUnits answers, per fan-out CHILD kind, what one row of it stands for.
//
// The unit is declared on the DISPATCHER, beside the edge it names, because
// that is where the fan-out decision is made — so a reader holding a child row
// has to walk the edge backwards to learn what it counts as. This is that walk,
// done once over the compiled table rather than at every call site that needs
// it. A child no dispatcher names is absent rather than defaulted: the fan-out
// edges are the registry of what fans out at all.
//
// The walk is in KIND ORDER rather than map order. Two dispatchers naming one
// child with different units is refused at generation, so the answer cannot
// depend on iteration order — and iterating deterministically is what keeps
// that true of this function rather than only of the file it reads.
func (c Composed) FanOutUnits() map[string]FanOutUnit {
	units := map[string]FanOutUnit{}
	table := c.allSpecs()
	for _, kind := range slices.Sorted(maps.Keys(table)) {
		if spec := table[kind]; spec.FanOutTo != "" {
			units[spec.FanOutTo] = spec.FanOutUnit
		}
	}
	return units
}

// OptsOwner names who supplies a kind's River insert options, and therefore
// how strongly the declaration binds them. The three levels genuinely differ
// and the difference is stated rather than implied:
//
//   - OptsFanOut — SUPPLIED. The fan-out helper reads the declared queue and
//     attempt cap, so drift is impossible.
//   - OptsArgs — CHECKED. The kind's own InsertOpts() owns them and the census
//     compares the two.
//   - OptsCaller — DECLARED ONLY. The options live at scattered enqueue sites;
//     the declared queue is documentation for the readers, not a governed
//     value. A real gap, stated rather than papered over.
//
// The zero value names none — every Spec from the contract sets it.
type OptsOwner int

// The three ownership levels.
const (
	OptsFanOut OptsOwner = iota + 1
	OptsArgs
	OptsCaller
)

// TimeoutPolicy is a kind's whole-job wall clock in the one of three forms it
// actually takes. Absence is not one of them: a kind with no declared timeout
// fails generation, because River's silent one-minute default is the failure
// this contract exists to remove.
//
// DerivedFrom carries the name of the Go constant a timeout was computed from
// when it is an expression over another module's own limit
// (privacy.MaxPassDuration and friends). Fixed still carries the resolved
// duration — Govern hands River a duration, not a name — and the census is
// what keeps the two from drifting apart when the upstream constant moves.
type TimeoutPolicy struct {
	Fixed       time.Duration
	None        bool
	DerivedFrom string
}

// Duration is the value Govern hands River. A None policy yields -1, which
// takes the job out of River's rescuer.
func (p TimeoutPolicy) Duration() time.Duration {
	if p.None {
		return -1
	}
	return p.Fixed
}

// Cadence is a dispatcher's schedule, in exactly one of three forms: Fixed is
// this repo's own number, Setting names the admin setting the number comes
// from (read again while the worker runs, so a change needs no restart), and
// OnDemand says a human's confirm enqueues this dispatcher and no clock ever
// does.
//
// OnDemand is a declaration and not an absence, which is the whole reason it
// exists as a field rather than a zero Cadence: a dispatcher whose schedule
// simply went missing and one that deliberately has none are the same bytes
// otherwise, and every consumer reads the compiled table rather than the YAML.
type Cadence struct {
	Fixed    time.Duration
	Setting  string
	OnDemand bool
	// OffAtZero lets Setting switch the schedule off by holding zero: the
	// workers stay registered and only the tick goes away.
	OffAtZero bool
	// ClockGap is set, alone, for a pass that runs at a local clock time: the
	// longest wait between two of its runs.
	ClockGap time.Duration
}

// Expected is how long a pass may go without a run before it is overdue, or
// zero when no clock of the repo's own says.
func (c Cadence) Expected() time.Duration {
	if c.Fixed > 0 {
		return c.Fixed
	}
	return c.ClockGap
}

// Registration is what a kind's wiring depends on, and what happens when the
// dependency is absent.
//
// When is a CONJUNCTION of JobRunnerConfig field paths — gmail_watch_renew
// needs both GmailRegistry and GmailWatch.Topic — and an empty When means the
// kind registers unconditionally.
//
// AbsentRegistersAnyway distinguishes the two postures a nil dependency takes:
// absent by omission registers nothing, so a row nothing here could work is
// never queued at all; registered anyway keeps the worker, so a picked-up row
// fails with an actionable message instead of rotting queued. The same
// dependency takes DIFFERENT postures on different kinds, which is why the
// posture is declared per kind rather than per dependency.
type Registration struct {
	When                  []string
	AbsentRegistersAnyway bool
}

// FaultPolicy is what a kind's worker does with a failure it meets. River
// records whatever a Work method returns, so a worker that logs the failure and
// returns nil turns a tenant's failed pass into a green row.
//
// NilAfterLogging is the ratified exception and carries the durable retry
// policy that makes such a success honest — the sidecar backoff, the run row,
// the deferred-retry sweep. The empty string is the strict posture: the worker
// returns its failure. Omission is therefore never a licence, which is why the
// field says what is WAIVED rather than what is required.
type FaultPolicy struct {
	NilAfterLogging string
}

// ArgField is one field of a kind's args struct, and what it is allowed to
// carry. River persists args verbatim in a table with no workspace column and
// no RLS, so a field holding a message body or an address would be a second
// store of subject data that Art. 17 erasure never reaches: a job names a row
// and the worker reads it.
//
// Scalar is the ratified exception — a value that is not an id and could not
// be one — and Reason is what a reader is owed for it. Generation refuses a
// scalar with no reason, and the census refuses an args struct whose fields
// and declaration disagree, so between them every compiled field is an id or
// an argued-for scalar.
//
// Reason also stands on an ID, and there it answers a different question: a
// field whose NAME reads like content (Body, Subject, RecipientEmail) has
// something to argue even when it really is a reference, and the content gate
// is what demands the argument. So Reason is not a synonym for Scalar — it is
// "somebody wrote down why this is safe", which both cases can need.
type ArgField struct {
	Name   string
	Scalar bool
	Reason string
}

// Spec is one declared job kind: everything api/jobs.yaml says about it that
// the running system reads. It is data — the wiring stays composition's, and
// this package never learns what a kind's worker actually does.
type Spec struct {
	Kind string
	// GoType is the name of the args struct in the composition layer that
	// returns this Kind. It is one of the three species of compose identifier
	// this table carries — beside the JobRunnerConfig field paths in
	// Registration and Cadence, and the Go constant names in
	// Timeout.DerivedFrom — and like them it is carried as data rather than as
	// an import: it is what lets a gate assert that the kind↔type pairing still
	// holds without re-parsing the contract, which is the pairing a renamed
	// struct silently breaks.
	GoType string
	Role   Role
	// Fleet reports that a row of this kind carries NO tenant.
	//
	// It is not derivable from Role any more. `role: dispatcher` used to imply
	// it, and ADR-0103 split the two: a collapsed pass walks the workspaces
	// itself, so it is a worker that dispatches nothing and still owns no
	// workspace. Every dispatcher is Fleet; not every Fleet kind is a
	// dispatcher.
	Fleet        bool
	Queue        string
	Timeout      TimeoutPolicy
	MaxAttempts  int
	FanOutUnit   FanOutUnit
	FanOutTo     string
	OptsOwner    OptsOwner
	Cadence      Cadence
	Registration Registration
	Fault        FaultPolicy
	// Args is the kind's declared args fields in field-name order, and is
	// empty for the fieldless dispatchers. An omitted declaration is not a
	// waiver: the census compares this list against the compiled struct, so a
	// field nobody declared fails there rather than passing unnoticed.
	Args []ArgField
	// InboundCapture marks a kind that brings mail and calendar events in. It
	// runs through a lapsed license's read-only period, while every other kind
	// waits.
	InboundCapture bool
	// Retention marks a kind that only deletes or erases data past its retention window.
	// It runs under every lock, so a window holds while nobody can use Margince.
	Retention bool
}

// clone is one declaration a caller cannot reach the table through. A Spec is
// copied by value, but its two slices are not: a reader that appended to
// Args or sorted Registration.When in place would edit the compiled table for
// every later reader in the process, and the contract's whole claim is that
// what the file says is what the fleet does. Every hand-out below goes through
// it — TestCloneCoversEveryReferenceASpecCarries is what holds the list to the
// type as Spec grows.
func (s Spec) clone() Spec {
	s.Registration.When = slices.Clone(s.Registration.When)
	s.Args = slices.Clone(s.Args)
	return s
}

// SpecFor returns the declaration for one kind. The bool is the whole point:
// a caller that ignored it would get a zero Spec, whose zero timeout is
// River's one-minute default under another name.
func (c Composed) SpecFor(kind string) (Spec, bool) {
	s, ok := specs[kind]
	if !ok {
		if s, ok = c.specs[kind]; !ok {
			return Spec{}, false
		}
	}
	return s.clone(), true
}

// Declared iterates every declared kind in kind order, so a caller building a
// report or a metric family walks the same sequence on every process.
func (c Composed) Declared() iter.Seq2[string, Spec] {
	return func(yield func(string, Spec) bool) {
		table := c.allSpecs()
		for _, kind := range slices.Sorted(maps.Keys(table)) {
			if !yield(kind, table[kind].clone()) {
				return
			}
		}
	}
}

// SpecFor is Composed.SpecFor over the core table alone, for a caller that
// asks about a core kind.
func SpecFor(kind string) (Spec, bool) { return Composed{}.SpecFor(kind) }

// Declared is Composed.Declared over the core table alone.
func Declared() iter.Seq2[string, Spec] { return Composed{}.Declared() }

// FanOutUnits is Composed.FanOutUnits over the core table alone.
func FanOutUnits() map[string]FanOutUnit { return Composed{}.FanOutUnits() }

// DeclaredQueues is every declared queue and the number of workers the
// contract states for it, copied so a reader cannot edit the table underneath
// the next one.
//
// A declared bound is not a bound River applies: composition builds the queue
// set, and this is the number the file publishes for the same pool. The two
// are held equal by the census, because a bound that moved in one place only
// makes the file operators read a lie, and a queue declared but never built is
// one a dispatcher inserts children into that no client works.
func DeclaredQueues() map[string]int {
	return maps.Clone(queues)
}

// MustBeTotal reports the kinds a caller intends to work that the contract
// does not declare. A missing spec would otherwise fall through to River's
// 1-minute default, which is the failure this contract exists to remove.
func (c Composed) MustBeTotal(kinds []string) error {
	var missing []string
	for _, k := range kinds {
		if _, ok := c.SpecFor(k); !ok {
			missing = append(missing, k)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	sort.Strings(missing)
	return fmt.Errorf("jobs: %d kind(s) not declared in api/jobs.yaml: %s — add them there and run `make gen`",
		len(missing), strings.Join(missing, ", "))
}

// MustBeTotal is Composed.MustBeTotal over the core table alone.
func MustBeTotal(kinds []string) error { return Composed{}.MustBeTotal(kinds) }
