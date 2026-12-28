// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind census H3

package gates

// Every reader of exchanges that asks "did they write" or "did we write" asks
// relstrength.TheyWroteSQL and WeWroteSQL. A reader that filters on
// activity.direction by itself counts a colleague's reply as the contact's.
// The contact page and the company page then disagree about one relationship.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"strings"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

// exchangeReaderRenderers mark a file as a reader of exchanges.
var exchangeReaderRenderers = []string{
	"InteractionCountsSQL", "InteractionCountsAtSQL", "DirectionClockSQL", "WrittenByHumanSQL", "ContactExchangeSQL",
	"ExchangeSQL", "HeardFromSQL",
}

// directionRuleRenderers are relstrength's direction rule.
var directionRuleRenderers = []string{"TheyWroteSQL", "WeWroteSQL"}

// literalDirection matches SQL that spells a message direction by hand.
var literalDirection = regexp.MustCompile(`direction\s*(=|<>|IS DISTINCT FROM|IS NOT DISTINCT FROM)\s*'(inbound|outbound)'|direction\s+IN\s*\(`)

// messageStateReaders read a direction to answer a question about one message
// or thread, not which sides of a relationship have written.
var messageStateReaders = gatekit.Waive(map[string]string{
	"internal/modules/capture/dealrefile.go":                 "Only received messages qualify as provider notices. The query makes no inference about the relationship.",
	"internal/modules/activities/signatures.go":              "Only received provider notices may prove completion of an envelope.",
	"internal/modules/activities/businesschatwork.go":        "Checks whether an individual message on a business account opens a reply task or answers it. The sender may have no linked contact.",
	"internal/modules/activities/homesources.go":             "tells whether one cited message came in, to pick whether a Home row names its author or its contact; it never counts which side of a relationship wrote",
	"internal/modules/activities/dealnextsteps.go":           "asks whether one cited message holds the buyer's own words, inbound mail or a buyer's transcript line, on a deal the reader may read; it never counts which side of a relationship wrote",
	"internal/modules/capture/hiderule.go":                   "asks whether one newly captured message is inbound before a seat's standing rule hides it; it never counts which side of a relationship wrote",
	"internal/modules/capture/recipientsuggestions.go":       "offers unbound recipients from one inbound captured mail owned by this mailbox seat; this is not evidence of who wrote in a relationship",
	"internal/modules/activities/dealactions.go":             "lists the outgoing mails sent on a deal inside a window, as work done; it never counts which side of a relationship wrote",
	"internal/modules/contacts/signaturedetails.go":          "asks whether one message is inbound mail its sender's domain vouched for, before a signature's further address or employer street lands; it never counts which side of a relationship wrote",
	"internal/modules/contacts/employerchange.go":            "asks whether one message is mail the contact sent, from an address of theirs on one domain, to raise an employer question; it never counts which side of a relationship wrote",
	"internal/platform/database/storekit/sharedmailowner.go": "picks the other party of one message, its sender or its recipient, to route that message's work; it never counts which side of a relationship wrote",
	"internal/modules/activities/replyaddress.go":            "chooses the other party on one message from its direction, including a sender alias without a seat",
	"internal/modules/activities/calendarinvitation.go":      "asks whether one inbound message is an invitation the reader may answer; it never counts which side of a relationship wrote",
	"internal/modules/activities/labelreview.go":             "asks whether one reviewed mail was received, to show its label review; it never counts which side of a relationship wrote",
	"internal/modules/activities/replyreview.go":             "asks whether one stored reply verdict sits on inbound mail, to review that message's verdict; it never counts which side of a relationship wrote",
	"internal/modules/activities/replysettled.go":            "stamps when one inbound message was settled on its own thread; it never counts which side of a relationship wrote",
	"internal/modules/activities/businessreply.go":           "asks when the customer last wrote in one business chat, and whether one message is a reply sent as the account; it never counts which side of a relationship wrote",
	"internal/platform/database/storekit/businesslink.go":    "asks when the customer last wrote in one business chat, for its reply window; it never counts which side of a relationship wrote",
	"internal/modules/activities/calendarmethodbackfill.go":  "re-reads the calendar method of one stored message of either direction; it never counts which side of a relationship wrote",
	"internal/modules/activities/calendarchange.go":          "asks what one inbound calendar mail changed about its meeting; it never counts which side of a relationship wrote",
	"internal/modules/capture/senderstanding.go":             "asks whether the one message a sender ledger row names was sent by the mailbox owner, as the verdict's claim does, never which side of a relationship wrote",
	"internal/modules/capture/conversationsuggestions.go":    "Selects copied recipients of one stored outbound message under its content gate. It asks about that message, never counts which side of a relationship wrote.",
	"internal/compose/signalscan.go": "asks whether the account's newest message is ours; a colleague's reply " +
		"at the account answers us there by design",
	"internal/modules/activities/awaitingreply.go": "asks whether our message on a thread is still waiting for any answer",
	"internal/modules/capture/sentecho.go": "finds the seat's own captured copy of one sent message by its provider id; " +
		"it never counts which side of a relationship wrote",
	"internal/modules/activities/lastexchange.go": "asks of one outbound mail which inbound mail came " +
		"before it from the same correspondent, to read that mail's badge; it never counts which sides wrote",
	"internal/modules/activities/provensender.go": "asks whether one received message names no sender yet, " +
		"to name the contact its stated address proves; it never counts which side of a relationship wrote",
	"internal/modules/activities/ownmessagedone.go": "asks whether one message the reader sent is still the newest " +
		"to its contact in either direction; it never counts which side of a relationship wrote",
	"internal/compose/invitationsenders/invitationsenders.go": "selects stored invitations that arrived inbound, " +
		"to name the sender of each one message; it never counts which side of a relationship wrote",
})

func TestEveryExchangeReaderAsksTheDirectionRule(t *testing.T) {
	t.Parallel()
	defer messageStateReaders.AssertAllMatched(t)
	registered := readDirectionRegister(t)
	spelling := map[string]bool{}
	var readers, withRule int
	for _, pkg := range goPackagesUnder(t, ".") {
		for _, file := range pkg.files {
			if strings.Contains(file.relPath, relstrengthDir) {
				continue
			}
			// Spelling the column is itself a reader, not only calling one of
			// the renderers. A fold that counted the sides in its own SQL and
			// asked relstrength for nothing sat outside this walk. The census
			// could not see the reader it most needed to.
			spells := spellsDirection(file)
			if !spells && !readsRelstrength(file, exchangeReaderRenderers) {
				continue
			}
			readers++
			if readsRelstrength(file, directionRuleRenderers) {
				withRule++
			}
			if !spells {
				continue
			}
			spelling[file.relPath] = true
			if messageStateReaders.Waived(t, file.relPath) || registered[file.relPath] {
				continue
			}
			t.Errorf("%s reads exchanges and spells activity.direction in its own SQL. Ask relstrength.TheyWroteSQL "+
				"(the contact sent it) or WeWroteSQL. If this file asks about one message, not the relationship, "+
				"say which in messageStateReaders under %q", file.relPath, file.relPath)
		}
	}
	// The strength fold, both 360 pages and the colleague graph read the rule;
	// a walk that found fewer read a smaller tree.
	// A register entry whose file no longer spells the column is paid debt.
	// Left there, it lets the count stand still while the tree improves.
	for path := range registered {
		if messageStateReaders.Waived(t, path) {
			t.Errorf("%s is waived as a message-state reader and also in %s — one answer, one place",
				path, directionRegisterPath)
		}
		if !spelling[path] {
			t.Errorf("%s is in %s and no longer spells the column — delete that line", path, directionRegisterPath)
		}
	}
	// Exact, not a bound. Under a bound, a paid entry can be swapped for a new
	// reader with the number unmoved. The debt then stands still while the
	// file reads as though it shrank.
	if len(registered) != directionDebtCeiling {
		t.Errorf("%s holds %d entries and the ceiling says %d; move the ceiling with the register",
			directionRegisterPath, len(registered), directionDebtCeiling)
	}
	if readers < 10 || withRule < 4 {
		t.Fatalf("found %d exchange readers and %d asking the direction rule; the census has stopped seeing them", readers, withRule)
	}
}

func readsRelstrength(file goFile, names []string) bool {
	for _, name := range names {
		if gatekit.References(file.ast, relstrengthImport, name) {
			return true
		}
	}
	return false
}

func spellsDirection(file goFile) bool {
	found := false
	ast.Inspect(file.ast, func(node ast.Node) bool {
		if expr, isExpr := node.(ast.Expr); isExpr {
			if text, isText := gatekit.LiteralText(expr); isText && literalDirection.MatchString(text) {
				found = true
			}
		}
		return !found
	})
	return found
}

func TestTheDirectionCensusSeesAPlantedReader(t *testing.T) {
	t.Parallel()
	for name, source := range map[string]string{
		"equality": "package planted\nvar q = `SELECT max(a.occurred_at) FILTER (WHERE a.direction = 'inbound')`",
		"in list":  "package planted\nvar q = `SELECT 1 FROM activity a WHERE a.direction IN ('inbound', 'outbound')`",
	} {
		parsed, err := parser.ParseFile(token.NewFileSet(), "planted.go", source, 0)
		if err != nil {
			t.Fatal(err)
		}
		if !spellsDirection(goFile{relPath: "planted.go", ast: parsed}) {
			t.Errorf("the census misses a planted %s", name)
		}
	}
}

// directionRegisterPath is the debt register, and directionDebtCeiling the
// count it may not exceed. The file's own header says why it carries no
// per-entry reasons.
const (
	directionRegisterPath = "directionspellers.txt"
	directionDebtCeiling  = 49
)

func readDirectionRegister(t *testing.T) map[string]bool {
	t.Helper()
	body, err := gatekit.ReadText(directionRegisterPath)
	if err != nil {
		t.Fatalf("reading %s: %v", directionRegisterPath, err)
	}
	out := map[string]bool{}
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if out[line] {
			t.Errorf("%s is registered twice — one debt, one line", line)
		}
		out[line] = true
	}
	if len(out) == 0 {
		t.Fatalf("%s yielded no entries; the register has stopped being read", directionRegisterPath)
	}
	return out
}
