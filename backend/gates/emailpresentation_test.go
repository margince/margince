// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H2

package gates

// A retained email reads the same everywhere, or it does not read the same
// anywhere.
//
// The tree once held five independent renderings of one message — the
// timeline's, the account page's recent list, the contact memory's fold, the
// relationship spine's and search's — each deciding for itself which parts of
// an email to show and whether it could be opened. They drifted, because
// nothing failed when they did: a surface that grew a sixth reading looked
// exactly like one reusing the canonical row.
//
// So the contract names which of its schemas ARE an email, in the schema
// itself:
//
//	x-email-presentation: entry    — this is a message, and it is rendered by
//	                                 the canonical components
//	x-email-presentation: exempt   — with x-email-presentation-reason stating
//	                                 why this one is not
//
// and this census holds the two halves against each other. It reads the
// annotation from `api/crm.yaml` and the consumers from `frontend/src`, and
// fails in BOTH directions: an `entry` schema reaching a file that is not a
// canonical renderer, and a canonical renderer that has stopped consuming any
// `entry` schema at all.
//
// A surface reaches an email by EITHER route, and the census must see both.
// Naming the generated type is one. Reading the property that carries it off a
// record already in hand — `row.email_summary.subject` on an Activity — is the
// other, and it names no type at all. An earlier version of this gate looked
// only for the type name and argued in a comment that there was no other way
// in. Three surfaces were drawing their own email rows while it reported PASS:
// the contact page's memory card, the account page's recent list and the held
// threads table. Under-recognition is the one way a census must not break,
// because a smaller corpus fails silently and reads exactly like a clean tree.
//
// What this still cannot see, stated so the next reader does not assume
// otherwise: a surface that draws an email from the ACTIVITY's own scalars —
// `activity.subject`, `activity.body` — without ever touching the carrier
// field. It reads a message and names nothing an email, so no derivation
// reaches it. The account page's recent list and the held threads table were
// both in that shape. They are fixed, and what holds them is a rendering test
// each rather than this census; a fourth such surface would arrive unseen.
// Widening to activity scalars would put `.subject` — which notes, calls and
// tasks all carry — in front of a rule about email, and a census that flags
// every kind teaches a reader to waive it.
//
// The second direction is the one worth having. A gate that only checked
// "nothing else renders an email" would report PASS over a tree where the
// canonical row had been deleted and every surface had gone back to its own
// spelling — the exact state this arc was built to end, reported as clean.
//
// A file satisfies this gate by ONE of three means:
//
//   - it is a canonical renderer, named in emailRenderers below;
//   - it merely PASSES the type through to one — a host that declares a prop
//     and hands it on renders nothing itself, and is admitted by name;
//   - it is a test, a story or the generated schema, which describe the
//     components rather than adding a rendering.

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const (
	emailContractPath   = "api/crm.yaml"
	emailFrontendSource = "../frontend/src"
)

// emailRenderers are the components allowed to draw a message FROM ITS
// CONTRACT TYPE: EmailEntry shows a message as a row, EmailDetail is the drawer
// the row opens into.
//
// EmailReference is deliberately NOT here. It cites a message rather than
// showing one, and it takes a subject and a date as plain scalars — no contract
// type at all, which is what stops a citation from ever growing a preview. A
// gate expecting it to consume an `entry` schema would be asserting the
// opposite of the design.
//
// Named rather than derived, because this is the decision the census exists to
// hold: a third renderer is exactly the thing that must not appear quietly, so
// adding one here is the deliberate act of widening the rule.
var emailRenderers = map[string]bool{
	"design-system/emailentry.tsx":  true,
	"design-system/emaildetail.tsx": true,
	// The parts of one message EmailDetail and SourceEmailPanel both draw:
	// the envelope and the files, split out so the thread view shares them.
	"design-system/emailmessage.tsx": true,
	// The message a task was read out of, drawn IN the task instead of behind
	// a second drawer over the first. It is a renderer, not a passthrough: it
	// shows the subject, the date and the body (through EmailText, the same
	// body reading EmailDetail mounts), holds EmailDetail's withheld line, and
	// deliberately carries none of the drawer's verbs — no audience editor, no
	// filed-record links, no reply.
	"design-system/sourceemailpanel.tsx": true,
}

// emailPassthroughs hold an `entry` type without rendering it: they carry the
// message toward a canonical component without drawing any part of it. Each is
// a sentence somebody wrote rather than an omission nobody noticed.
//
// A file that MOUNTS a canonical component needs no entry here — it discharges
// the obligation by doing the thing, and is admitted by rendersCanonically.
// These are the ones that never mount anything: builders, mappers and the
// surfaces whose only act is to suppress their own title in favour of the row.
var emailPassthroughs = gatekit.Waive(map[string]string{
	"features/mail/dealstakeholderoffer.tsx":        "reads the parties' contact and seat ids to offer the mail's contacts as deal stakeholders; it draws no part of the message",
	"features/booking/booking-context.ts":           "reads the inbound counterparty id to choose a booking email reason; it renders no message content",
	"features/brief/daily.sentfiles.ts":             "picks the files the reader sent lately from Other work, for DailyMoved to draw through EmailReference; it draws no part of the message",
	"features/worklist/taskexplanation.tsx":         "asks whether a cited source carries an email summary, to hand a mail to Citations, which draws it; it draws no part of the message",
	"features/worklist/worklistemailrow.ts":         "asks whether a worklist row carries an email summary, to decide whether the message names the row; it draws no part of the message",
	"features/worklist/worklist.row.words.ts":       "asks whether a waiting row carries an email summary, to say its details open the message; it draws no part of the message",
	"features/worklist/worklist.row.tsx":            "reads the message's activity id to open it in the email drawer from the row's title; it draws no part of the message",
	"features/worklist/worklist.row.lineanswer.tsx": "reads whether a row is an invitation, which takes more than one button to answer; it draws no part of the message",
	"features/worklist/itemdetail.tsx":              "hands the message's activity id to TheirMessage, which reads the text by that id, and to ConversationPanel, which draws the thread through ThreadState; it draws no part of the message",
	"features/brief/home.otherfocus.tsx":            "asks whether a row carries an email summary, to leave out a title its open message says already; it draws no part of the message",
	"lib/workrow.ts":                                "reads the message's counterparty id, so a sender's chip has one tone everywhere; it draws no part of the message",
	"lib/worktime.ts":                               "reads when the message was sent, for the wait a row shows; it draws no part of the message",
	"design-system/activitytimeline.tsx":            "maps an Activity onto a TimelineEntry, email_summary included, for timeline.tsx to draw; it builds the entry and renders nothing",
	"design-system/timelinethreadheading.ts":        "reads an email summary's counterparty to name who a thread was with, the same name timelinethread.tsx draws on the row; it draws no part of the message",
	"design-system/recordtimeline.ts":               "reads an email summary's delivery state to read the timeline again while a send is still pending; it draws no part of the message",
	"design-system/timelineentry.tsx":               "declares the TimelineEntry shape, its emailSummary field included, and small row parts that read no message; timeline.tsx and timelinethread.tsx draw the message",
	"lib/channelreply.tsx":                          "declares the reply action's props, an email summary's calendar_invitation among them, which the reply action answers with an RSVP; it draws no part of the message",
	"features/records/timelineactions.tsx":          "hands a timeline row's calendar_invitation to the reply action, which offers an RSVP; it draws no part of the message",
	"features/worklist/worklist.reply.tsx":          "hands a worklist row's calendar_invitation to the reply action, which offers an RSVP; it draws no part of the message",
	"features/worklist/worklistask.ts":              "reads whether a row is an invitation to pick the sentence asking for an RSVP; it draws no part of the message",
	"lib/worklisteyebrow.ts":                        "reads whether a row is an invitation to name it one; it draws no part of the message",
	"lib/openemail.ts":                              "the drawer controller: it reads emailSummary only to decide an entry HAS a message to open, and holds no part of one",
	"components/citations.chips.tsx":                "emailOf hands a citation's email summary on to citations.list.tsx, which draws it through EmailReference; this file builds chips and renders no message",
	"features/contacts/contactmemory.rows.ts":       "maps a memory row onto the card's row model, the email summary included, for contactmemory.tsx to draw through EmailEntry; its subject and preview fill only the filter text and the fallback row",
	"testing/brief.fixtures.ts":                     "builds the rows a story and a test hand to the Brief; it constructs an EmailSummary and renders nothing",
	"testing/emailpresentation.fixtures.ts":         "builds one delivered EmailPresentation for a test to hand a component; it constructs the type and renders nothing",
	"components/latestinbound.tsx":                  "the Just in row atop a record's Overview: the newest unanswered message as one line of headline, who sent it and one clamped line of its preview. A withheld message shows only its kind. Its verbs are the timeline row's own, and the full message is EmailDetail behind the timeline's row",
	"components/latestinbound.words.tsx":            "the Just in row's words: the headline and one line of preview read from the message summary, and none for a withheld message. latestinbound.tsx draws them as that row",
	"features/contacts/contactstanding.peeks.ts":    "builds the rows of the contact page's hover cards. It reads a message's direction, subject and move to list the exchanges behind a count, and renders nothing: PeekCard draws the rows",
	"features/contacts/contactfocusmap.ts":          "counts the messages the reader may open that wait for a reply, for the contact's Focus card. It reads only the message's move, and the subject of the first one as a line of text. It renders nothing: FocusCard draws the figure",
	"features/deals/dealstatus.words.ts":            "builds the Focus card's evidence line for the message a deal's move rests on: its kind, who it was with, its day, and one line of its preview or subject as text. It renders nothing: dealstatus.tsx hands the line to FocusCard",
	"lib/worklistcopyreasons.ts":                    "reads the message's counterparty and its contact id to name who a worklist reason is about, \"Sonya Beck wrote last\". It returns a string and renders nothing",
	"lib/standinglatest.ts":                         "picks the newest thing said on a record for How it stands. For a message it reads the summary's preview, the sender's own line with signature and quoted history removed, and returns it as text with who sent it. It renders nothing; Open in History leads to the timeline, which draws the message",
	"lib/standingmarks.ts":                          "builds the timeline's activity marks. It reads a message's direction, subject and counterparty to title a mark and renders nothing: StandingTimeline draws the chip and its card",
	"features/capture/emailaccesseditor.tsx":        "draws the ACCESS block and no part of the message: who may read it, the named members, and the control to change that. No subject, no body, no party, no attachment. It takes the whole presentation because the audience write needs the id and version off it",
	"features/mail/composethread.tsx":               "maps the record's recent mail onto the composer's Conversation model, the newest message's email_summary included, for composethreadbar.tsx to draw through EmailEntry; it holds the reads and renders nothing",
	"features/mail/compose.parts.tsx":               "quotes the thread's earlier messages under a reply as read-only text the send never carries. It reads the summary's counterparty only to say who wrote each one; the thread itself is offered through EmailEntry in composethreadbar.tsx",
	"features/mail/hidelatermailaction.tsx":         "reads the direction, the reader's access and the sender's address to offer a hide rule for later mail, and names the address in the toast; it draws no part of the message",
	"features/mail/emailrecords.tsx":                "draws WHICH RECORDS the message is filed against and no part of the message: each link is an EntityRef naming a contact, an account or a deal. No subject, no body, no party, no attachment. It takes the whole presentation because the drawer hands it one",
	"features/mail/emailreply.tsx":                  "draws no part of the message at all: it reads can_reply and links to decide whether the drawer may offer the verb and which record a reply files under, and mounts ChannelReplyAction, which is the product's one reply affordance",
	"lib/searchcommands.ts":                         "builds the palette's and the results page's rows from search hits. For a message it carries the subject and the formatted date onto the row's `cite`, which paletterow.tsx draws through EmailReference; it renders nothing itself",
	"lib/searchkinds.ts":                            "answers WHERE a search hit goes. It reads email_summary for one thing — an activity carrying one is a message, and a message has a destination — and returns a Route. No markup at all: the file is .ts and holds no component",
})

// entrySchemas reads the schemas the contract marks as an email.
//
// It matches the ANNOTATION and walks back to the schema name, rather than
// matching a name pattern: a schema called EmailFoo that carries no annotation
// is not this gate's business, and one called Correspondence that carries
// `entry` is. Deriving the corpus from the marker is what stops the census
// answering about a set the contract never declared.
func entrySchemas(t *testing.T) []string {
	t.Helper()
	source, err := gatekit.ReadText(emailContractPath)
	if err != nil {
		t.Fatalf("reading the contract: %v", err)
	}
	var names []string
	var current string
	schemaLine := regexp.MustCompile(`^    ([A-Za-z][A-Za-z0-9]*):\s*$`)
	for line := range strings.SplitSeq(source, "\n") {
		if match := schemaLine.FindStringSubmatch(line); match != nil {
			current = match[1]
			continue
		}
		if strings.TrimSpace(line) == "x-email-presentation: entry" && current != "" {
			names = append(names, current)
		}
	}
	return names
}

// carrierFields answers the property names under which an `entry` schema hangs
// off another object — `email_summary` today, and whatever a later property is
// called, because the names are read from the contract rather than written here.
//
// This is the half a name-only census cannot see. A surface reaches an email
// through the record it is already holding — `row.email_summary.subject` off an
// Activity — and never writes the generated type at all, so it consumes a
// message while naming nothing this gate was looking for.
func carrierFields(t *testing.T, schemas []string) []string {
	t.Helper()
	source, err := gatekit.ReadText(emailContractPath)
	if err != nil {
		t.Fatalf("reading the contract: %v", err)
	}
	marked := map[string]bool{}
	for _, schema := range schemas {
		marked[schema] = true
	}
	// A carrier is a property at the schema's OWN property depth holding a ref
	// to a marked schema, on a schema the contract says nothing about.
	//
	// Each half of that excludes a different thing. A response body's
	// `content:` is not a property, and admitting it would put `.content` — a
	// word half the tree writes — before the census as an email. A schema that
	// carries an annotation of its own is already judged: `EmailPresentation`
	// holding its `summary`, and the `exempt` EmailThreadPage holding its
	// `members`, are the drawer reading its own parts rather than a foreign
	// record carrying a message.
	schemaLine := regexp.MustCompile(`^    ([A-Za-z][A-Za-z0-9]*):\s*$`)
	propertyLine := regexp.MustCompile(`^        ([a-z][a-z0-9_]*):\s*$`)
	refLine := regexp.MustCompile(`#/components/schemas/([A-Za-z][A-Za-z0-9]*)`)
	seen := map[string]bool{}
	var fields []string
	var current string
	judged := false
	for line := range strings.SplitSeq(source, "\n") {
		if schemaLine.MatchString(line) {
			current, judged = "", false
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(line), "x-email-presentation:") {
			judged = true
			continue
		}
		if match := propertyLine.FindStringSubmatch(line); match != nil {
			current = match[1]
			continue
		}
		match := refLine.FindStringSubmatch(line)
		if match == nil || current == "" || judged || !marked[match[1]] || seen[current] {
			continue
		}
		seen[current] = true
		fields = append(fields, current)
	}
	return fields
}

// consumersOf answers every frontend file that reaches this schema, by either
// route: naming its generated type, or reading a property that carries one.
//
// The camelCase spelling is searched alongside the contract's snake_case,
// because a file that maps the wire shape onto its own props keeps rendering
// the same message under the other spelling.
func consumersOf(t *testing.T, schema string, fields []string) []string {
	t.Helper()
	needle := fmt.Sprintf(`components["schemas"]["%s"]`, schema)
	// The field as a WHOLE word, in both spellings. Anchoring on the boundary
	// is what separates reading `entry.emailSummary` from calling
	// `emailSummaryText`, the shared preview splitter, whose name merely starts
	// with the field's — a census matching the bare prefix would report on a
	// function's spelling rather than on what the file does with a message.
	alternatives := make([]string, 0, len(fields)*2)
	for _, field := range fields {
		alternatives = append(alternatives, regexp.QuoteMeta(field), regexp.QuoteMeta(camelCase(field)))
	}
	access := regexp.MustCompile(`\b(` + strings.Join(alternatives, "|") + `)\b`)
	var found []string
	err := gatekit.WalkDir(emailFrontendSource, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".ts") && !strings.HasSuffix(path, ".tsx") {
			return nil
		}
		source, readErr := gatekit.ReadText(path)
		if readErr != nil {
			return readErr
		}
		text := source
		if !strings.Contains(text, needle) && !access.MatchString(text) {
			return nil
		}
		rel, relErr := filepath.Rel(emailFrontendSource, path)
		if relErr != nil {
			return relErr
		}
		found = append(found, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatalf("walking the frontend sources: %v", err)
	}
	return found
}

// camelCase is the contract's snake_case as a TypeScript property.
func camelCase(field string) string {
	parts := strings.Split(field, "_")
	for i := 1; i < len(parts); i++ {
		if parts[i] == "" {
			continue
		}
		parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
	}
	return strings.Join(parts, "")
}

// An `entry` schema reaches the canonical components and nothing else.
func TestAnEmailIsDrawnOnlyByTheCanonicalComponents(t *testing.T) {
	t.Parallel()
	defer emailPassthroughs.AssertAllMatched(t)
	schemas := entrySchemas(t)
	// A census that can fail short has already failed: an annotation whose
	// spelling drifted would leave this walking an empty set and reporting
	// PASS over every surface at once.
	if len(schemas) == 0 {
		t.Fatal("no schema in the contract carries `x-email-presentation: entry` — " +
			"either the annotation was removed or its spelling drifted, and this census " +
			"is now judging nothing")
	}
	fields := carrierFields(t, schemas)
	// The same floor for the other half of the corpus. With no carrier field
	// the census sees only the files that name a generated type, which is the
	// shape of the miss this gate was widened to catch.
	if len(fields) == 0 {
		t.Fatal("no property in the contract carries a schema marked " +
			"`x-email-presentation: entry` — this census can no longer see a surface " +
			"that reads an email off the record holding it")
	}
	// Reported once per file rather than once per schema it reaches: the two
	// entry schemas travel together on the same records, so a surface drawing
	// its own row is one defect with one fix, and naming it twice makes a
	// reader look for a second.
	reported := map[string]bool{}
	for _, schema := range schemas {
		for _, consumer := range consumersOf(t, schema, fields) {
			if emailRenderers[consumer] || describesRatherThanRenders(consumer) || reported[consumer] {
				continue
			}
			// Holding the data is not the offence; drawing it yourself is. A
			// surface that hands what it read to EmailEntry or EmailReference
			// has done the thing this gate asks for, and most of them must
			// touch the field to decide an email is what they have.
			if rendersCanonically(t, consumer) {
				continue
			}
			if emailPassthroughs.Waived(t, consumer) {
				continue
			}
			reported[consumer] = true
			t.Errorf("%s reads %s and draws it with its own markup — render EmailEntry "+
				"or EmailReference instead, or ratify the file in emailPassthroughs with "+
				"what it does with the type", consumer, schema)
		}
	}
}

// rendersCanonically asks whether EVERY function in the file that reads an
// email also mounts a canonical component.
//
// The unit is the function, not the file, and the difference is a shipped bug.
// An earlier version read the whole file: `composed.tsx` mounts EmailEntry in
// TimelineRow, which discharged the file, and TimelineGroupRow beside it went
// on writing its own subject-and-preview markup for the newest message of a
// conversation. A company timeline of grouped threads therefore showed
// old-style rows next to canonical ones on the same page while this census
// reported clean. One compliant renderer must not vouch for its neighbours.
//
// A component is matched as a JSX opening tag rather than as the bare word, so
// that naming one in a comment, or importing it and never mounting it, does not
// discharge the obligation.
func rendersCanonically(t *testing.T, consumer string) bool {
	t.Helper()
	source, err := gatekit.ReadText(filepath.Join(emailFrontendSource, consumer))
	if err != nil {
		t.Fatalf("reading %s: %v", consumer, err)
	}
	drew := false
	for _, body := range topLevelFunctions(source) {
		// Only a function that DRAWS is asked to draw canonically. One that
		// reads a message into a value — a mapper building a row model, a
		// function returning a title string — renders nothing, and the same
		// three-way distinction the file-level rule made (renderer, passthrough,
		// description) has to survive being asked per function or every mapper
		// in the tree fails at once.
		if !emailAccess.MatchString(body) || !returnsMarkup(body) {
			continue
		}
		if !mountsCanonical(body) {
			return false
		}
		drew = true
	}
	// A file whose email reading sits OUTSIDE any drawing function — a module
	// constant, a type field, a mapper — is judged whole, the way it was before.
	// There is no renderer to attribute it to, and refusing it would fail every
	// file that names the type in a prop declaration and hands it on.
	if !drew {
		return mountsCanonical(source)
	}
	return true
}

// returnsMarkup is a function that produces JSX rather than a value. That is
// what separates a component from the mapper beside it in the same file: a
// mapper reads a message into a row model or a title string and draws nothing,
// so asking it to mount EmailEntry would fail every correct file in the tree.
//
// The tag must OPEN a line, or follow `(` or `return`. A bare `<Name` also
// matches TypeScript generics — `PipelineBoard<Record extends BoardRecord>`,
// `Contact360["conversation_memory"]` — and reading those as markup put three
// mappers in front of a rule about rendering.
var jsxTag = regexp.MustCompile(`(?m)(^\s*|\(\s*|return\s+)<[A-Za-z][A-Za-z0-9.]*[\s/>]`)

func returnsMarkup(body string) bool {
	return jsxTag.MatchString(body)
}

// The carrier fields as they appear in TypeScript source, both spellings. Held
// as one pattern rather than rebuilt per file: this is the same rule
// consumersOf applies, asked of one function's body instead of a whole tree.
var emailAccess = regexp.MustCompile(
	`\b(email_summary|emailSummary|email_reference|emailReference)\b`)

// The canonical set. A further reading of a message appearing unnoticed is
// what this gate exists to stop. A component belongs here only when it draws a
// shape the others cannot carry. EmailWords is the words alone, for a host that
// has already drawn the lead and the time (EmailEntry would draw both twice).
// EmailReference carries no preview by design. EmailFiles is the attachment
// chip EmailEntry draws, for a host that draws the rest.
func mountsCanonical(text string) bool {
	for _, component := range []string{"EmailEntry", "EmailReference", "EmailDetail", "EmailWords", "EmailFiles"} {
		if strings.Contains(text, "<"+component) {
			return true
		}
	}
	return false
}

// topLevelFunctions cuts a TypeScript source into its top-level function
// bodies: each declaration at column zero, up to the next one.
//
// Deliberately crude, and crude in the safe direction. A helper nested inside a
// component stays part of its parent's body, so a function that draws an email
// through a local sub-render still counts as drawing it. What this must never
// do is split too FINELY and report a mount and its reader as two separate
// functions, because that fails a clean file — the direction a census is
// allowed to be wrong in is never silence.
func topLevelFunctions(source string) []string {
	var bodies []string
	var current []string
	started := false
	flush := func() {
		if started {
			bodies = append(bodies, strings.Join(current, "\n"))
		}
		current, started = nil, false
	}
	for line := range strings.SplitSeq(source, "\n") {
		if topLevelDeclaration.MatchString(line) {
			// A body ends at the next top-level declaration of ANY kind, not
			// only the next function. Ending it only at the next `function` let
			// a `type` block between two components ride along inside the one
			// above it, so a field DECLARED as an email — `emailSummary?:
			// EmailSummary` — read as a component's use of one.
			flush()
			started = topLevelFunction.MatchString(line)
		}
		if started {
			current = append(current, line)
		}
	}
	flush()
	return bodies
}

var (
	topLevelFunction = regexp.MustCompile(`^(export\s+)?(default\s+)?(async\s+)?function\s`)
	// Everything that begins a top-level thing: a function, a type, an
	// interface, a const, a class.
	topLevelDeclaration = regexp.MustCompile(
		`^(export\s+)?(default\s+)?(async\s+)?(function|type|interface|const|let|var|class|enum)\s`)
)

// And the other direction: each canonical renderer still consumes one.
//
// Without this the census passes over a tree where EmailEntry has been gutted
// and every surface has gone back to its own rendering — nothing consumes an
// `entry` schema, so nothing is unauthorized, so the gate reports clean about
// the exact state it exists to prevent.
func TestEachCanonicalRendererStillDrawsAnEmail(t *testing.T) {
	t.Parallel()
	schemas := entrySchemas(t)
	fields := carrierFields(t, schemas)
	drawing := map[string]bool{}
	for _, schema := range schemas {
		for _, consumer := range consumersOf(t, schema, fields) {
			drawing[consumer] = true
		}
	}
	for renderer := range emailRenderers {
		if !drawing[renderer] {
			t.Errorf("%s is named as a canonical email renderer and consumes no schema marked "+
				"`x-email-presentation: entry` — it has stopped drawing a message, and every "+
				"surface that reused it has stopped too", renderer)
		}
	}
}
