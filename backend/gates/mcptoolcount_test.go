// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//gate:kind budget H2

package gates

// How much of a user's tool budget this server spends.
//
// A client's tool ceiling is spent across EVERY configured MCP server, not per
// server. Antigravity caps at 100 tools in total, so what this server publishes
// is subtracted from what a user has left for everything else they connect.
//
// Nothing counted it, and this is what that costs:
//
//	33  when the budget question was first raised
//	35  at the close of the issue that raised it
//	37  when #940 was filed
//	59  at #940's ruling, 2026-08-31
//	76  today
//
// Every one of those additions was locally reasonable. The aggregate was
// nobody's job — which is the whole diagnosis, and the reason the ruling put
// the gate BEFORE the reconciliation rather than after it.
//
// WHY A COUNT AND NOT TOKENS. The listing token budget is a different bound on
// a different surface, currently green with headroom, and it explicitly
// declined its own levers. Nothing about that headroom licenses adding tools:
// this ceiling is held by the CLIENT, counts whole tools, and the two move
// independently. Reading one as the other is the mistake this paragraph exists
// to prevent.
//
// How the number comes down: a router (modules/agents/router.go) is one listed
// tool that runs as one of several unlisted ones, chosen by an argument.
// The unlisted tools keep their names. A name is an approval kind, a tier
// floor key and a contract verb, so x-mcp-tool and the generated policy do not
// change.

import (
	"encoding/json"
	"testing"

	"github.com/margince/margince/backend/internal/shared/gatekit"
)

const mcpInfoPath = "../docs/reference/mcp-info.json"

// clientToolCeiling is the total a client allows across every server it is
// configured with. Named rather than folded into the arithmetic below, because
// the number that matters to a user is the SHARE this server takes of it.
const clientToolCeiling = 100

// publishedToolCeiling is the most tools this server may publish.
//
// Set at exactly today's count, with NO headroom, and that is deliberate.
//
// The ruling asked for a number that "will actually bite — a number that admits
// a small amount of planned growth and refuses the next unplanned addition —
// rather than at 59+n, which would ratify the drift". At 59 there was room to
// honour both halves of that. At 76 of 100 there is not: any headroom is spent
// from a budget already three-quarters gone, so a ceiling above the current
// count would ratify the drift AND buy the growth, which is the one combination
// the ruling rules out.
//
// So the next addition is a decision. Raising this is allowed — it is a
// constant with a comment, not a law — but it costs an argument in a pull
// request about a user's remaining budget, which is exactly the argument that
// never happened forty-three tools ago.
//
// It comes DOWN when the verb reconciliation lands, and a ceiling that did not
// follow it down would quietly re-bank the room it freed.
//
// bulk_update_records is one tool for three record types, both verbs and both
// steps; at 78 it leaves 22 of a client's 100 slots for other servers.
//
// read_lists and change_lists raise it to 80. Lists are a new record surface
// that an agent must be able to find, explain and curate, and twelve list
// operations ride those two tools as modes. They are two and not one because
// one verb spends one scope: an agent granted only read must still read lists.
// That leaves 20 of a client's 100 slots.
// read_reporting groups catalog, evaluation, evidence and saved-edition reads in
// one read-scope tool. It leaves 19 of the client's 100 slots for other servers.
//
// decide_duplicate raises it to 82. A card that offers "not the same" needs a
// verb an agent may call, and the dismissal and its undo share one tool with a
// decision, so the user gives up one slot of the client's 100 rather than two.
//
// attach_document and list_documents raise it to 84. Without them an agent
// handed a file can only save its text as a note; the user gives up two more
// slots and keeps 16 of the client's 100 for other servers.
//
// Routers (modules/agents/router.go) offer 40 look-alike tools as fourteen, and
// progress_deal and relink_activities supersede advance_deal and relink_thread,
// which brings it to 56. The ceiling only comes down; raising it needs an
// explicit maintainer decision.
//
// change_record_parts and read_view raise it to 58, by that decision. With them
// a passport writes a record's parts and reads every REST view on MCP.
//
// Routers that may front actions of different tiers then bring it to 37: one
// per family of verbs (find_records, read_context, change_state and the rest).
//
// change_reports raises it to 38, by a maintainer decision: the slot holds the
// write-scope reporting router, so later report writes join it as actions. The
// user keeps 62 of the client's 100 slots for other servers.
//
// The UI-parity routers raise it to 44, by a maintainer decision: an agent may
// do what its user does in the app. Six routers carry that work, each one
// topic's actions behind one listing: change_access, change_attention,
// change_offers, change_relationships, change_settings and read_details. The
// user keeps 56 of the client's 100 slots.
//
// run_research raises it to 45, by a maintainer decision: AI work an agent starts
// spends the enrich scope, and one router spends one scope.
//
// change_compliance and change_capture raise it to 47, by a maintainer decision.
// Privacy work and what comes into the CRM are each one topic a user hands to
// their agent, and neither fits an existing router's listing.
//
// change_my_settings raises it to 48. A request about the user's own name, hours
// or voice picked the workspace-wide setting beside it in change_settings. Now the
// client sees two tools, which tells them apart.
const publishedToolCeiling = 48

// publishedCatalogByteCeiling is the most bytes the all-scope tools/list may
// hold. A client reads the whole list before its first call. A router keeps the
// count above low and still carries the text of every action it fronts.
//
// It is the measured size plus room for a copy fix, and no room for a new
// action's text. Raising it is a decision made in the pull request that needs it.
// Raised by 100 bytes for the restore_report action and the archived argument
// of read_reporting, which keep an archived report reachable through MCP.
// Raised by 400 bytes for the file_document_on_contract and
// detach_document_from_contract actions of change_activities, which file a
// document as contract paper and take it off.
// Raised by 200 bytes for read_details channel_link, whose record_type a
// recorded run passed with nothing in tools/list to name it.
// Raised by 500 bytes for three read_details actions GPT and Gemini runs called
// the same way, and for run_research naming file_channel_message.
// Raised by 100 bytes for the read tool of the day a goal year starts counting won deals.
// Raised by 500 bytes for the mark_contact_known_personally and
// unmark_contact_known_personally actions of change_compliance, which set and
// take back a member's own standing basis for one-to-one mail.
// Raised by 100 bytes for the undo_mark_all_notices_read action of
// change_attention, which takes back what one mark_all_notices_read settled.
// Draft preferences add a read action and company matching adds a contact filter.
// Raised by 200 bytes for read_details open and activity_id. A client can ask for
// the unfinished scheduled messages, or for the one behind a sent mail.
const publishedCatalogByteCeiling = 253_707

type mcpInfoFile struct {
	Totals struct {
		Tools        int `json:"tools"`
		Resources    int `json:"resources"`
		CatalogBytes int `json:"tool_catalog_bytes"`
	} `json:"totals"`
}

func readMCPInfo(t *testing.T) mcpInfoFile {
	t.Helper()
	raw, err := gatekit.ReadFile(mcpInfoPath)
	if err != nil {
		t.Fatalf("reading %s: %v", mcpInfoPath, err)
	}
	var info mcpInfoFile
	if err := json.Unmarshal(raw, &info); err != nil {
		t.Fatalf("parsing %s: %v", mcpInfoPath, err)
	}
	return info
}

func TestThePublishedToolListStaysUnderItsByteCeiling(t *testing.T) {
	t.Parallel()
	info := readMCPInfo(t)
	if info.Totals.CatalogBytes == 0 {
		t.Fatalf("%s reports an empty tool list, so the size ceiling would measure nothing", mcpInfoPath)
	}
	if info.Totals.CatalogBytes > publishedCatalogByteCeiling {
		t.Errorf("the all-scope tool list is %d bytes, over its ceiling of %d (about %d tokens at four bytes "+
			"a token). Every assistant reads it before its first call. Trim what the change added, or raise "+
			"publishedCatalogByteCeiling in the same pull request and say what the list grew by and why.",
			info.Totals.CatalogBytes, publishedCatalogByteCeiling, info.Totals.CatalogBytes/4)
	}
	t.Logf("all-scope tool list: %d bytes of a %d-byte ceiling, about %d tokens",
		info.Totals.CatalogBytes, publishedCatalogByteCeiling, info.Totals.CatalogBytes/4)
}

func TestThePublishedToolCountStaysUnderItsCeiling(t *testing.T) {
	t.Parallel()
	info := readMCPInfo(t)
	// A zero here is the under-recognising failure this directory's rules warn
	// about: the file moved or its shape changed, the count reads as nothing,
	// and a ceiling comparison passes while measuring no surface at all.
	if info.Totals.Tools == 0 {
		t.Fatalf("%s reports no tools — the published surface moved or its shape changed, "+
			"and a ceiling compared against zero is a gate measuring nothing", mcpInfoPath)
	}
	if info.Totals.Tools > publishedToolCeiling {
		t.Errorf("this server publishes %d tools, over its ceiling of %d.\n"+
			"  A client spends its tool budget across every configured server — %d in total — so "+
			"this leaves a user %d for everything else they connect.\n"+
			"  Adding one is a decision about somebody else's budget, not a local change. Either "+
			"drop a verb, or raise publishedToolCeiling in the same pull request and say what the "+
			"user gives up for it.\n"+
			"  The count reached %d by accretion with nothing counting it, which is what this gate "+
			"is here to stop happening again.",
			info.Totals.Tools, publishedToolCeiling,
			clientToolCeiling, clientToolCeiling-info.Totals.Tools, info.Totals.Tools)
	}
	t.Logf("published MCP surface: %d tools of a client's %d-tool budget (%d%%), ceiling %d; %d resources",
		info.Totals.Tools, clientToolCeiling, info.Totals.Tools*100/clientToolCeiling,
		publishedToolCeiling, info.Totals.Resources)
}
