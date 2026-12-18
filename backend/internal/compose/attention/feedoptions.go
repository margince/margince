// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package attention

// The OPTIONAL readers, bound one at a time.
//
// Options rather than more positional arguments: NewService already takes
// nineteen, and the next reader to add one would be adding the twentieth to a
// call nobody can read.
//
// Each is absent when it is not bound, and absent is not empty — "this feed does
// not do commitments" is a different fact from "you owe nobody anything". The
// two that break that rule say so in their own comment, because for them an
// unanswerable question is a refusal rather than a missing lane.

// WithWaiting binds the who-is-waiting reader.
//
// An option rather than another positional argument: NewService already takes
// nineteen, and the next reader to add one would be adding the twentieth to a
// call nobody can read. The lane is absent when it is not bound, which is the
// same promise every optional lane makes.
func (s *Service) WithWaiting(w Waiting) *Service {
	s.waiting = w
	return s
}

// WithUndelivered binds the given-up-on-sends reader — an option for the reason
// WithWaiting is one, which this lane would otherwise have been the first to
// disprove.
func (s *Service) WithUndelivered(u Undelivered) *Service {
	s.undelivered = u
	return s
}

// WithIntroductions binds the reader for asks waiting on this colleague — an
// option for the reason WithWaiting is one.
//
// Unbound, the lane is ABSENT rather than empty: "this installation does not do
// introductions" is a different fact from "nobody has asked you for one", and a
// colleague told the second when the first is true would stop looking.
func (s *Service) WithIntroductions(i Introductions) *Service {
	s.introductions = i
	return s
}

// WithDomainQuestions binds the reader's own undecided domains — an option for
// the reason WithWaiting is one.
//
// Unbound, the lane is ABSENT rather than empty: an installation whose feed
// does not read the triage ledger has no such questions to show, which is a
// different fact from a reader having answered all of theirs.
func (s *Service) WithDomainQuestions(d DomainQuestions) *Service {
	s.domainQuestions = d
	return s
}

// WithBookingHealth binds the reader's own paused booking page. Unbound, the
// lane is ABSENT rather than empty, for the reason WithDomainQuestions gives.
func (s *Service) WithBookingHealth(b BookingHealth) *Service {
	s.bookingHealth = b
	return s
}

// WithMachineSender binds the rule that tells a sending system from a contact.
func (s *Service) WithMachineSender(is MachineSender) *Service {
	s.machine = is
	return s
}

// WithPromiseAudience binds the read that tells a promise owed to a customer
// from one made between colleagues.
func (s *Service) WithPromiseAudience(a PromiseAudience) *Service {
	s.audience = a
	return s
}

// WithDealFacts binds the reader that puts a deal's own figures on a row whose
// producer carried only its id. An option for the reason WithWaiting is one.
//
// Unbound, those rows travel with a name and no figures, which is what they did
// before this seam existed — a smaller card, never a wrong one.
func (s *Service) WithDealFacts(f DealFacts) *Service {
	s.dealFacts = f
	return s
}

// WithContactTouch binds the reader that puts, on every row naming a contact,
// when they last wrote to us and when we last wrote to them. An option for the
// reason WithDealFacts is one.
//
// Unbound, a row names its contact and says nothing about the silence — what
// every row did before this seam, and never a wrong date.
func (s *Service) WithContactTouch(r ContactTouch) *Service {
	s.contactTouch = r
	return s
}

// WithCompanyTouch binds the reader that puts, on every row about a company,
// when the account last wrote to us and when we last wrote to it. An option
// for the reason WithDealFacts is one.
//
// Unbound, a company row names its company and no moments.
func (s *Service) WithCompanyTouch(r CompanyTouch) *Service {
	s.companyTouch = r
	return s
}

// WithContactEmployers binds the reader that says which account a meeting
// row's contact works for. Unbound, the row names the contact and no account.
func (s *Service) WithContactEmployers(e ContactEmployers) *Service {
	s.employers = e
	return s
}

// WithMeetingOrganizers binds the reader that says which colleague organized
// a meeting. Unbound, a meeting row's host is whose calendar it came off.
func (s *Service) WithMeetingOrganizers(o MeetingOrganizers) *Service {
	s.organizers = o
	return s
}

// WithMeetingRooms binds the reader that says who is in a meeting's room.
// Unbound, a meeting row names its counterparty and no room.
func (s *Service) WithMeetingRooms(r MeetingRooms) *Service {
	s.rooms = r
	return s
}

// WithDealMoves binds the reader that puts a deal's already-decided next step
// on its queue row. An option for the reason WithDealFacts is one.
//
// Unbound, a deal row names its problem and no step — what every deal row did
// before this seam, and never a wrong step.
func (s *Service) WithDealMoves(m DealMoves) *Service {
	s.dealMoves = m
	return s
}

// WithDealStandings binds the reader that puts a deal's already-written standing
// on its queue row. An option for the reason WithDealMoves is one.
//
// Unbound, a deal row still says what to do and still carries its typed reasons;
// what it loses is the verdict word above them, and the night's brief finding
// still reaches a row this feed surfaced. dealstanding.go states why the floor
// is no verdict rather than one this pass computes.
func (s *Service) WithDealStandings(d DealStandings) *Service {
	s.dealStandings = d
	return s
}

// WithHomeDeals binds the reader of Home's deal rows. Unbound, that section answers failed.
func (s *Service) WithHomeDeals(src HomeDealSource) *Service {
	s.homeDeals = src
	return s
}

// WithTeammates binds the membership question a team-scoped reader's named-owner
// ask is decided by. An option for the reason WithWaiting is one.
//
// Unbound, a team-scoped reader naming somebody else is REFUSED — the opposite
// of how the optional lanes above degrade, and deliberately so: those answer
// "this installation has no such lane", while this one answers "may I", and an
// unanswerable may-I is a no.
func (s *Service) WithTeammates(t Teammates) *Service {
	s.teammates = t
	return s
}

// WithFormerTeammates binds the reader of colleagues who left, whose open work
// a team view keeps.
func (s *Service) WithFormerTeammates(f FormerTeammates) *Service {
	s.former = f
	return s
}

// WithOverdueLoad binds the team board's counting reader for tasks — an option
// for the reason WithWaiting is one.
//
// The board REFUSES without it. `overdue` is a required count and there is no
// way to draw absence, so an unbound reader's column would arrive as zero and
// tell a lead their team is up to date — the answer this surface exists to stop
// getting wrong. The lane feed reads tasks through its own bounded reader and
// is unaffected.
func (s *Service) WithOverdueLoad(o OverdueLoad) *Service {
	s.overdueLoad = o
	return s
}

// WithPins binds the reader's own pinned rows — an option for the reason
// WithWaiting is one.
//
// Unbound means no pins, and a day assembled that way ranks exactly as it did
// before pinning existed. That is the honest absence rather than a degraded
// answer: an installation with no pin store has none.
func (s *Service) WithPins(p Pins) *Service {
	s.pins = p
	return s
}

// WithDone binds the reader's own Done set. Unbound, no row is hidden as done
// and every Done is refused as not found.
func (s *Service) WithDone(d DoneStore) *Service {
	s.marked.store = d
	return s
}

// WithWalks binds the store that holds one reader's walk still while they page
// it — an option for the reason WithPins is one.
//
// UNBOUND MEANS THE OLD PAGING, exactly: an offset into a ranking rebuilt on
// every read, with the cost cursor.go states. That is a real answer rather than
// a degraded one — an installation that wires no snapshot store pages the way
// this queue always did — and it is also the rollout lever, since a nil seam
// leaves every existing walk behaving as it did before this shipped.
func (s *Service) WithWalks(w Walks) *Service {
	s.walks = w
	return s
}

// WithSnapshots binds the seam that composes this feed's lane reads into one
// transaction and one instant.
//
// UNBOUND MEANS WHAT THIS FEED DID BEFORE: a transaction per lane reader, and a
// day assembled from as many instants as it has lanes. Bound, the assembled day
// costs one transaction and every lane answers from the same moment.
func (s *Service) WithSnapshots(snap Snapshots) *Service {
	s.snapshots = snap
	return s
}
