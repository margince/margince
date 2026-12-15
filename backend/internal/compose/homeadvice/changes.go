// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Package homeadvice keeps the one sentence Home shows under a deal.
//
// A consumer queues one rewrite job per deal that changed. The job writes the
// sentence for each member who has the deal on Home, from what that member may
// read. It stores the sentence with the fingerprint of the deal's evidence.
// Home's read compares that with the deal's current one in the statement that
// reads the deal. On a mismatch Home shows the rule sentence, so the model is
// never on the page's path.
package homeadvice

import (
	"maps"
	"slices"
)

// Decision is whether one event type can change what a deal's sentence is
// written from, and why.
type Decision struct {
	// Rewrite says the event queues a rewrite for the deals it names.
	Rewrite bool
	Why     string
}

// changes decides every event type on the deal, activity and company streams.
// TestEveryDealAndActivityEventHasASentenceDecision fails on a type with none.
//
// A rewrite job recomputes the deal's stored standing first and asks the model
// only when the evidence fingerprint moved. So a decision of true never costs
// a model call by itself. It costs one job, which one deal collapses into one.
//
//nolint:goconst // each row states its own reason; two events sharing one wording are still two decisions
var changes = map[string]Decision{
	"activity.captured":             {true, "a new mail, call or meeting is the evidence the sentence is about"},
	"activity.updated":              {true, "an edit or a relink changes what a cited activity says or which deal it is on"},
	"activity.archived":             {true, "an archived activity leaves the evidence"},
	"activity.marked_handled":       {true, "a handled request leaves the standing and so the sentence"},
	"activity.disposition_recorded": {true, "a reply's verdict moves the standing the sentence rests on"},
	"activity.readiness_recorded":   {true, "a readiness signal is evidence the standing cites"},
	"comms.delivery_bounced":        {false, "the bounce names no deal; the returned mail is its own captured activity"},
	"engagement.reply":              {false, "the event names no deal; the reply is its own captured activity"},

	"activity.invitation_answered":      {false, "an attendee's answer is read by the meeting's own event"},
	"activity.link_suggestion_changed":  {false, "a suggested link changes nothing until it is accepted, which relinks the activity"},
	"attachment.created":                {false, "a file on an activity is not read by the sentence"},
	"attachment.updated":                {false, "a file on an activity is not read by the sentence"},
	"attachment.archived":               {false, "a file on an activity is not read by the sentence"},
	"attachment.restored":               {false, "a file on an activity is not read by the sentence"},
	"communication_instruction.updated": {false, "a send instruction changes nothing the buyer has said"},
	"meeting_invitation.updated":        {false, "the invitation's delivery state is not evidence; the meeting is its own activity"},
	"meeting_proposal.updated":          {false, "a proposed time is not evidence until the buyer picks one"},
	"scheduled_send.updated":            {false, "a queued send becomes evidence when it is sent and captured"},

	"deal.created":       {true, "a new deal has a standing and no sentence yet"},
	"deal.updated":       {true, "amount, close date and category are standing inputs"},
	"deal.stage_changed": {true, "the stage decides what the next step is"},
	"deal.owner_changed": {true, "a sentence is written for one reader and the new owner has none"},
	"deal.archived":      {false, "an archived deal leaves Home and its sentence is deleted with it"},
	"deal.restored":      {true, "a restored deal comes back with a stale sentence"},
	"deal.merged":        {true, "the surviving deal now carries the other one's record"},

	"company.updated":  {true, "a new account owner has the account's deals on Home and no sentence; the trigger names no deal for any other change"},
	"company.created":  {false, "a new company has no deal yet"},
	"company.archived": {false, "an archived company changes nothing the buyer said"},
	"company.restored": {false, "a restored company changes nothing the buyer said"},
	"company.merged":   {false, "the deals of a merged company move to the survivor; the nightly catch-up covers a new account owner"},

	"offer.created":    {false, "a draft offer is not shown to the buyer"},
	"offer.updated":    {false, "a draft offer is not shown to the buyer"},
	"offer.sent":       {true, "a sent offer is the newest thing the buyer holds"},
	"offer.accepted":   {true, "an accepted offer settles the open request"},
	"offer.rejected":   {true, "a rejected offer settles the open request"},
	"offer.superseded": {false, "a superseded offer is replaced by one whose own event counts"},

	"contract.created":        {false, "a draft contract is not shown to the buyer"},
	"contract.updated":        {false, "a draft contract is not shown to the buyer"},
	"contract.status_changed": {true, "a signed contract changes where the deal stands"},
	"contract.archived":       {false, "an archived contract leaves the standing by the deal's own events"},

	"deal_room.opened":                          {true, "an open room is a place the buyer can act in"},
	"deal_room.updated":                         {false, "a room's settings are not evidence"},
	"deal_room.paused":                          {false, "a room's lifecycle is not evidence"},
	"deal_room.resumed":                         {false, "a room's lifecycle is not evidence"},
	"deal_room.closed":                          {false, "a room's lifecycle is not evidence"},
	"deal_room.archived":                        {false, "a room's lifecycle is not evidence"},
	"deal_room.participant_invited":             {false, "who may read a room is not evidence"},
	"deal_room.participant_revoked":             {false, "who may read a room is not evidence"},
	"deal_room.participant_credential_reissued": {false, "who may read a room is not evidence"},
	"deal_room.comment_posted":                  {true, "a comment in the room is the buyer's or the seller's words"},
	"deal_room.decision_recorded":               {true, "a buyer's decision in the room moves the standing"},
	"deal_room.thread_resolved":                 {true, "a resolved thread closes an open request"},

	"deal_suggestion.created":    {false, "a suggestion for the seller is not what the buyer said"},
	"deal_suggestion.accepted":   {false, "the change the suggestion makes announces itself"},
	"deal_suggestion.dismissed":  {false, "a dismissed suggestion changes nothing"},
	"deal_suggestion.superseded": {false, "a superseded suggestion changes nothing"},
	"legal_review.requested":     {false, "a legal review is not evidence"},
	"legal_review.decided":       {false, "a legal review is not evidence"},
	"legal_review.withdrawn":     {false, "a legal review is not evidence"},

	"stage.created":     {false, "a stage definition reaches no one deal; the nightly catch-up covers a rename"},
	"stage.updated":     {false, "a stage definition reaches no one deal; the nightly catch-up covers a rename"},
	"stage.archived":    {false, "a stage definition reaches no one deal; the nightly catch-up covers a rename"},
	"pipeline.created":  {false, "a pipeline holds no deal yet"},
	"pipeline.updated":  {false, "a pipeline's own fields are not evidence"},
	"pipeline.archived": {false, "the deals of an archived pipeline announce their own change"},

	"project.created":         {false, "projects are not read by a deal's sentence"},
	"project.updated":         {false, "projects are not read by a deal's sentence"},
	"project.phase_changed":   {false, "projects are not read by a deal's sentence"},
	"project.health_assessed": {false, "projects are not read by a deal's sentence"},
	"project.archived":        {false, "projects are not read by a deal's sentence"},
	"commission.accrued":      {false, "commission follows a won deal, which has no sentence"},
	"commission.decided":      {false, "commission follows a won deal, which has no sentence"},
}

// DecisionOf answers the decision for an event type, and false for a type with
// none. A type with none queues nothing, and a gate fails on it.
func DecisionOf(eventType string) (Decision, bool) {
	decision, ok := changes[eventType]
	return decision, ok
}

// Decided lists every event type the table decides, sorted.
func Decided() []string { return slices.Sorted(maps.Keys(changes)) }
