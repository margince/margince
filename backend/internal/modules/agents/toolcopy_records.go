// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package agents

import "strings"

// Written copy for the record surface: the generic CRUD verbs, the deal and
// lead lifecycle transitions, and the configuration read the deal writes
// depend on. See toolcopy.go for what each field answers.

var searchRecordsCopy = toolCopy{
	Purpose: "Find records by the words they carry, best match first: contacts, companies, deals, " +
		"leads and projects, and products, offer templates or activity when you name them.",
	Limits: "It needs words in q. It searches the timeline (message bodies, call notes, meetings) " +
		"only when you name activity. When nothing matches, near_matches may list up to five " +
		"records whose names are spelled close to q; they are suggestions, not matches.",
	Instead: "Use list_records to list records without words or by a condition, read_record when " +
		"you already hold the record's id, and run_report when the question is a count, a total " +
		"or a breakdown rather than a set of records.",
	Retain: "Keep each result's record_type and id together: every other tool identifies a record " +
		"by both, and an id alone does not say which type it belongs to. A result's `owner` " +
		"says who holds it. " + sayWhoseItIs,
}

var listRecordsCopy = toolCopy{
	Purpose: "List one page of records matching record_type and filters.",
	Limits:  "Only declared record_type filters apply.",
	Instead: "Use search_records for names, run_report for counts or totals.",
	Retain: "Pass next_cursor for the next page; offset skips rows in the list's order and cannot be sent " +
		"with cursor. `owner` names the holder. " + sayWhoseItIs,
}

var readViewCopy = toolCopy{
	Purpose: "Read one view the app draws that no other tool answers: a record's panels, such as a " +
		"company's 360, contacts, documents, facts, graph or strength, a deal's status, documents or " +
		"stakeholders, and a contact's cases; the company's reference lists, such as stages, custom " +
		"fields, lead sources, loss reasons, teams and lists; and reporting objects, such as targets, " +
		"schedules, executions, sales progress and forecast calls.",
	Limits: "Each view takes only a few of the arguments listed here: a record view its id, and its " +
		"own filters. Each argument names the views that take it, describe_views names what each view " +
		"takes, and a refusal names the arguments the view accepts.",
	Instead: "Use find_records to find or list records, and read_reports for the standard metrics " +
		"and named reports.",
}

var changeRecordPartsCopy = toolCopy{
	Purpose: "Change what is kept under a record: an offer's line items, a company's facts and " +
		"profile fields, a project's companies and stakeholders. Prices are in minor units; read a " +
		"product for its unit_price_minor rather than inventing one.",
	Limits: "An offer's totals are computed from its lines and cannot be supplied, and a sent or " +
		"accepted offer keeps its lines.",
	Instead: "Use update_record for a record's own fields, and create_record with record_type offer " +
		"to make an offer with its first lines.",
}

var readRecordCopy = toolCopy{
	Purpose: "Read one record's own stored fields (the values a reader would see on its detail " +
		"page, a company's profile fields and facts included) when you already know which record you mean.",
	Limits: "It returns that record and nothing around it: no timeline, no related contacts, no " +
		"deals on the company.",
	Instead: "Use catch_me_up_on when the goal is what has been happening on the record rather " +
		"than what it currently says, and read_details for a company's dossier, growth fit, scan or brief.",
	Retain: "Keep the version from the result and pass it back as if_version on a later update, " +
		"so a write is refused rather than silently overwriting a change made in between. Its " +
		"`owner` says who holds it. " + sayWhoseItIs,
}

var createRecordCopy = toolCopy{
	Purpose: "Create ONE contact, company, deal, lead, project, activity or relationship that " +
		"does not exist yet. Rows from a file, a CSV or a pasted list, each a " +
		strings.Join(importObjectEnum, ", ") + ", go through preview_import " +
		"and then commit_import, never one create_record each: the preview checks every row, " +
		"duplicates included, and its counts are what the user weighs.",
	Limits: "Creating a deal requires a pipeline_id and a stage_id, and " + pipelinesSource + " is " +
		"what yields them for a deal that does not exist yet. A deal_room needs a non-blank title, " +
		"or a source_room_id to copy one from. Only the fields the chosen record_type " +
		"actually stores are accepted, and a field belonging to a neighboring type is refused " +
		"rather than dropped. A CONTACT created here is visible to everyone in your company, " +
		"the same as one a human types in." + pastDayNeedsATime + meetingStatusRule,
	Instead: "Record a signed contract with change_offers action record_contract, never as a deal. " +
		"A vCard file goes through change_capture. Before creating one contact or company that might " +
		"already exist, ask find_records engine identify: it runs the duplicate check a create runs, " +
		"on name spellings, emails, phones and domains. When it names a lead that holds the address, " +
		"promote that lead with promote_lead instead. A second copy is a problem that then needs " +
		"resolve_duplicates to undo. A record that shares only " +
		"a name, with a different email, phone or employer, is not proof of a duplicate. When the " +
		"check finds a contact with the same name at the same employer, ask the human whether " +
		"it is the same contact before you link anything to it; two colleagues can share a name. " +
		"Giving a contact its employer by creating an employment relationship files " +
		"any same-name contact at that employer for review: the result carries it as " +
		"duplicate_candidates, and you report the pair as filed, unresolved until the " +
		"reviewer decides.",
	Retain: "When the user says where they met the contact, pass that word as offer_tag, also " +
		"when they want to decide on the tag themselves: it puts no tag on the record and stores " +
		"nothing, the answer says whether that tag already exists, and change_tags still needs " +
		"their yes. The new record's id comes back in the result; keep it for anything that links to it.",
}

var updateRecordCopy = toolCopy{
	Purpose: "Change stored field values on a record that already exists: a corrected title, an " +
		"amount, an expected close date.",
	Limits: "Only the fields you send change, and only the fields the record type stores (a " +
		"contact's email addresses are not among them). The whole patch applies in this call, " +
		"and the result names each change so a human can Undo it. It names the record by id; when a name matches " +
		"two records, a human picks. owner_id is NOT neutral: ownership decides visibility, so " +
		"reassigning moves the record onto someone else's book and can take it off the owner's. " +
		"An activity moved to another day keeps its time of day unless the user names one; " +
		`moving a date-only one, send occurred_precision "day" again, or it reads as a time.` +
		meetingStatusRule,
	Instead: "Use progress_deal to move a deal between stages, relink_activity " +
		"to change what an activity is about, and change_compliance when a contact gave consent " +
		"or asked to stop; none is a field edit.",
	Retain: "Send if_version with the version you read. If the call comes back staged, keep its " +
		"approval id to retry the same change once a human has released it.",
}

// The Purpose names the records on purpose, and the ordering is the fix.
//
// Driven from claude.ai on 2026-08-25 the model logged a meeting with NO links
// and then relinked three times, staging three approvals — while in the same
// run create_task linked deal, contact and company in one call, four times
// over. The ids were all in hand: the meeting was created LAST, after the company,
// the contact and the deal. The difference was the copy. create_task's Purpose
// says what it is "on which records", so the links are part of what the caller
// is deciding; this one described a timeline and left linking to a subordinate
// clause, with the instruction itself down in the `links` field description —
// which is read after the call has already been shaped.
var logActivityCopy = toolCopy{
	// The links field says which records to name, so the purpose does not repeat it.
	Purpose: "Record something that happened (a call, a meeting, a note, a message) on every " +
		"record it was about.",
	Limits: "It can add a follow_up_task to a meeting, call or note in one " +
		"transaction; the task inherits source links and audience, and its assignee must be able to " +
		"read the source. A source-identity replay adds no task. " +
		"No deal or field changes; nobody is notified. Unlinked, it is on no timeline; " +
		"relink_activity links it later." +
		pastDayNeedsATime,
	Instead: "Use progress_deal when the event also moves a deal; create_task for something " +
		"still owed; attach_document for a file, whose text never goes into a note.",
	Retain: "Keep the activity id: draft_outbound and send_outbound identify a conversation " +
		"by it.",
}

var createTaskCopy = toolCopy{
	Purpose: "Put a to-do on someone's list: what is owed, by whom, on which records.",
	Limits: "Creates the task only, with no deal move; it reminds only at a due_at with due_has_time. A source activity supplies its " +
		"visible links when none are sent; without either, the task sits on no timeline.",
	Instead: "log_activity is for what already happened.",
}

var relinkActivityCopy = toolCopy{
	Purpose: "Fix what a recorded activity is about, when a captured mail or meeting landed on " +
		"the wrong record or on none.",
	Limits: "Changes only the association; content is untouched. By default the new link is " +
		"ADDED beside existing ones. Onto a project it waits for the user's yes; the answer says " +
		"whether you may relay it with decide_approvals.",
	Instead: "log_activity records an event not recorded yet; relink_activities moves a " +
		"picked set, such as a whole thread's activities.",
	Retain: "Set replace_existing_of_type to move rather than associate.",
}

var confirmMeetingReadyCopy = toolCopy{
	Purpose: "Say the user is ready for a meeting they attend, so their Worklist stops asking " +
		"them to prepare it.",
	Limits: "Only for a meeting the user attends, and only at the preparation revision " +
		"prep_for_meeting answered: a meeting that changed since answers a conflict. It holds " +
		"for the user alone, and a new start, agenda or guest list asks them again.",
	Instead: "prep_for_meeting reads the meeting and its current preparation revision; " +
		"undo_meeting_ready takes the confirmation back.",
	Retain: "Keep the revision you confirmed; the undo sends it.",
}

var undoMeetingReadyCopy = toolCopy{
	Purpose: "Take back the user's confirmation that they are ready for a meeting.",
	Limits: "Removes the confirmation only while it is the one given at the revision you send, " +
		"so a newer confirmation stays.",
	Instead: "confirm_meeting_ready records readiness.",
	Retain:  "The answer is the user's preparation after the undo.",
}

var relinkThreadCopy = toolCopy{
	Purpose: "Move one whole conversation (by thread_key) onto a record, in one transaction.",
	Limits: "Refused for an assistant, at every destination and however it is called: a thread " +
		"key cannot be confirmed because the conversation may grow before the retry. List the " +
		"thread's activities and call relink_activities with exactly those ids.",
	Instead: "relink_activities moves a named set; relink_activity moves one message.",
}

var relinkActivitiesCopy = toolCopy{
	Purpose: "Move up to 500 named activities onto one record, all or nothing.",
	Limits: "Each id must be visible and writable to you. Where the installation's policy " +
		"holds a move for approval, the reply carries an approval id and the retry moves exactly " +
		"these ids; once the user says yes, relay it with decide_approvals. A filing under a " +
		"project can be undone by a member from the activity.",
	Instead: "relink_activity moves one message.",
	Retain:  "The answer is the count moved.",
}

var bulkUpdateRecordsCopy = toolCopy{
	Purpose: "Hand up to 500 contacts, companies, deals or leads to one owner, archive them, add " +
		"them to or take them off a Shortlist, put a tag on or take it off, or file one task under " +
		"each, in one change; move up to 500 deals to one open stage (verb move_stage); or mark up to 500 of the user's Worklist tasks done " +
		"(record_type worklist_item, verb complete). It can also undo such a change.",
	Limits: "Call mode preview first and show the user what it says: how many records change, " +
		"which are left alone and why, and the sample rows. Execute only after they agree. Each " +
		"record is changed only if it still has the version you sent and you may change it. To " +
		"undo, pass the batch_id to undo_preview, show the user the answer, and call undo after " +
		"they agree; a change is undone once, and records changed since are left alone. A stage " +
		"move skips a deal that is won or lost, and its undo moves each deal back as a new move. Ask in " +
		"words even when the host also shows a form.",
	Instead: "update_record and archive_record change one record.",
	Retain: "Above 10 records, execute and undo need the confirm_token their preview answered; " +
		"it is good once. Keep batch_id from the answer: undo names the change by it.",
}

var archiveRecordCopy = toolCopy{
	Purpose: "Retire a record that should no longer be worked: a duplicate, a dead company, a " +
		"project that ended.",
	Limits: "Archiving hides the record from day-to-day work; it does not delete it and does not " +
		"move anything attached to it, so an archived duplicate still holds the activities and " +
		"deals that were logged against it.",
	Instead: "Use resolve_duplicates when a duplicate's history should end up on the record that " +
		"survives, and disqualify_lead to close out a lead going nowhere: a lead's own transition " +
		"records the reason where archiving would not.",
	Retain: "By default the record is archived when this call answers; where an installation " +
		"has raised this verb to confirm first, the answer is a staged approval and you must not " +
		"report the record as archived " +
		"until the retry that carries their approval has answered.",
}

var mergeRecordsCopy = toolCopy{
	Purpose: "Collapse two records for the same real contact or company into one, moving the " +
		"source's activities, deals and links onto the record that survives.",
	Limits: "Contacts merge with contacts and companies with companies; the source is " +
		"archived and redirected to the target, and the direction is not reversible by calling " +
		"this again the other way round.",
	Instead: "Use archive_record when the extra record has nothing worth keeping, rather than " +
		"merging to make it disappear.",
	Retain: "target_id is the record that survives and source_id the one merged away. Read both " +
		"records before choosing: the fold cannot be called back, and by default nothing holds it.",
}

var advanceDealCopy = toolCopy{
	Purpose: "Move a deal to a different stage of its pipeline.",
	Limits: "The stage is named by id from " + pipelinesSource + ". Call it first; a deal you read " +
		"carries only its current stage. Moving onto or off a won or lost stage closes or reopens " +
		"the deal, which is the user's decision: unless they named this deal and stage, name " +
		"them and get their yes first. A losing stage needs a lost_reason_code from the loss " +
		"reasons view. A lost_reason note explains it; a note alone is recorded as an unmapped " +
		"loss. Read the target " +
		"stage's semantic rather than guessing from its name.",
	Instead: "Use progress_deal when the move should also leave a note explaining it, which is " +
		"almost always what a human means by moving a deal on.",
	Retain: "Send if_version with the version you read of the deal. When the answer is staged, " +
		"keep its approval id, and do not report the move until the retry has answered.",
}

var progressDealCopy = toolCopy{
	Purpose: "Move a deal to a different stage of its pipeline, optionally leaving a note on its " +
		"timeline saying why, in one call.",
	Limits: "The stage is named by id from " + pipelinesSource + ". Call it first; a deal you read " +
		"carries only its current stage. Moving onto or off a won or lost stage closes or reopens " +
		"the deal, which is the user's decision: unless they named this deal and stage, name " +
		"them and get their yes first. A losing stage needs a lost_reason_code from the loss " +
		"reasons view. A lost_reason note explains it; a note alone is recorded as an unmapped " +
		"loss. Read the target " +
		"stage's semantic rather than guessing from its name. The move commits first and the " +
		"note follows it, so a note that fails to write does not put the deal back: the answer " +
		"says so, and the note is then log_activity's to retry.",
	Instead: "Use log_activity when something happened but the deal did not move.",
	Retain: "Send if_version with the version you read of the deal. When the answer is staged, " +
		"keep its approval id, and do not report the move until the retry has answered.",
}

var qualifyLeadCopy = toolCopy{
	Purpose: "Fill in what a lead's own data already implies (today the company name, from the " +
		"domain of its email address) and report which qualification fields are still empty.",
	Limits: "It fills only a field that is currently EMPTY and derivable from the lead itself. It " +
		"never overwrites a value, never invents one, and reaches nothing outside the record, so " +
		"a lead with nothing to derive from comes back unchanged with its gaps named.",
	Instead: "Use enrich to learn about a company from its website, and promote_lead once a real " +
		"engagement means the lead should become a contact.",
	Retain: "The gaps in the result are what a human still has to supply; they are the honest " +
		"answer to \"is this lead ready\", not a failure of the call.",
}

var promoteLeadCopy = toolCopy{
	Purpose: "Turn a lead who has genuinely engaged into a contact record, carrying their history " +
		"across. Optionally seat the contact on an open, writable existing deal of its employer, or open a new deal in the same transaction.",
	Limits: "It requires a trigger naming the engagement that justifies it: a reply, a booked " +
		"or held meeting, or a human's decision. Cold outreach that nobody answered is not a " +
		"promotion, and there is no trigger for it. existing_deal_id and deal are mutually exclusive.",
	Instead: "Use qualify_lead when the lead is merely incomplete rather than ready, and " +
		"disqualify_lead when the engagement says the opposite.",
	Retain: "By default the lead is promoted when this call answers and the promoted contact's " +
		"id comes back with it. Where an installation has raised this verb to confirm first, the " +
		"answer is a staged approval instead and the id arrives only from the retry that " +
		"carries it.",
}

var disqualifyLeadCopy = toolCopy{
	Purpose: "Close out a lead that is not going anywhere, so it stops appearing as live work.",
	Limits: "It is the lead's own terminal state and keeps the record and its history; it is not " +
		"a deletion and not an archive. A reason is optional: reason_id must be an active one from " +
		"read_view lead_disqualify_reasons, and note says it in words.",
	Instead: "Use promote_lead when engagement says the opposite, and qualify_lead when the lead " +
		"is only missing information.",
	Retain: "By default the lead is disqualified when this call answers; where an installation " +
		"has raised this verb to confirm first, do not report the lead as disqualified " +
		"until the retry carrying their approval has answered.",
}

var demoteLeadCopy = toolCopy{
	Purpose: "Reverse a promotion that should not have happened, putting the lead back on the " +
		"open ladder.",
	Limits: "It blocks rather than orphans: a promotion whose contact now owns a deal is refused, " +
		"and activities captured since the promotion stay on the contact's timeline (they are real " +
		"history). A promotion that merged into an existing contact leaves that contact untouched and " +
		"only clears the lineage.",
	Instead: "Use disqualify_lead when the lead is real but going nowhere; demotion says the " +
		"promotion itself was wrong.",
	Retain: "The lead is demoted when this call answers. Where an installation has raised this " +
		"verb to confirm first, the answer is a staged approval instead. Keep its id, and do not " +
		"report the demotion until the retry carrying it has answered.",
}

var advanceProjectPhaseCopy = toolCopy{
	Purpose: "Move a project to another phase: initiative, pursuing, delivering, closed.",
	Limits: "The four names are fixed but the order is not enforced: a project may go back a " +
		"phase, and a closed one may be reopened. Closing requires a reason, which is recorded on " +
		"the phase history either way. Closing does not complete, cancel or hide anything open " +
		"on the project: its tasks and commitments stay open on their own records. When the " +
		"user has asked for the close, report what is still open and close: an open " +
		"commitment is something to tell them, not a reason to hold back a close they asked for.",
	Instead: "Use progress_deal for a deal's pipeline stages; a project's phases are a different " +
		"vocabulary on a different record.",
	Retain: "Send if_version with the version you read. By default the phase moves when this " +
		"call answers. Where an installation has raised this verb to confirm first, the answer " +
		"is a staged approval and the phase has NOT moved. Keep its id and do not report the " +
		"project as advanced until the retry that carries the approval has answered.",
}

var listPipelinesCopy = toolCopy{
	Purpose: "List every pipeline this company has with its live stages: the configuration " +
		"the deal-shaped writes are named against.",
	Limits: "It is where the id of a stage a deal could move TO comes from, so a deal cannot be " +
		"created, or moved anywhere new, without calling this first: a deal you have already " +
		"read carries only the stage it is in. Each stage carries a semantic (open, won or lost), " +
		"and that, not its name, is what decides whether moving onto it closes the deal " +
		"or reopens it, which is the user's call; a stage called \"Closed\" may be either.",
	Retain: "Keep the pipeline_id and the stage_id of the stage you mean: create_record for a " +
		"deal requires both, and progress_deal takes that stage_id as its " +
		"to_stage_id.",
}
