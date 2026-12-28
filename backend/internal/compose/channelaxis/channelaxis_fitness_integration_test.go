// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

//go:build integration

package channelaxis_test

// The axis separation, held as obligations DERIVED from the system rather than
// as lists somebody has to remember to update (repo rule 2). Each of these
// fails the moment the two vocabularies start leaking into each other again,
// which is the failure ADR-0107/A158 exists to prevent and the one no unit test
// can see: it lives in the schema, the contract document, and the registry at
// once.

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/compose/integration/testworkspace"
	commonapi "github.com/margince/margince/backend/internal/contracts/common"
	"github.com/margince/margince/backend/internal/shared/gatekit"
)

func contractPath(t *testing.T, name string) string {
	t.Helper()
	// The test binary runs in its package directory; the contract lives at the
	// backend module root.
	return filepath.Join("..", "..", "..", "api", name)
}

// providerCheckLiteralRe reads the names a provider CHECK admits from its
// definition, which spells each as 'name'::text.
var providerCheckLiteralRe = regexp.MustCompile(`'([a-z0-9_]+)'::text`)

// botBindingProviderSets reads the provider sets the schema compiles into the
// two bot-binding tables. An enum is exempt only when it equals one of them.
// So only a bot connector added to the schema widens the exception.
func botBindingProviderSets(ctx context.Context, t *testing.T, owner *pgx.Conn) map[string]bool {
	t.Helper()
	rows, err := owner.Query(ctx, `SELECT pg_get_constraintdef(oid) FROM pg_constraint
		WHERE contype = 'c' AND conrelid IN ('channel_connection'::regclass, 'chat_link'::regclass)
		  AND conname LIKE '%\_provider\_check'`)
	if err != nil {
		t.Fatalf("reading the bot-binding provider checks: %v", err)
	}
	defs, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("scanning a bot-binding provider check: %v", err)
	}
	if len(defs) != 2 {
		t.Fatalf("found %d bot-binding provider checks, want one each on channel_connection and chat_link", len(defs))
	}
	sets := make(map[string]bool, len(defs))
	for _, def := range defs {
		members := map[string]bool{}
		for _, m := range providerCheckLiteralRe.FindAllStringSubmatch(def, -1) {
			members[m[1]] = true
		}
		if len(members) == 0 {
			t.Fatalf("the provider check %q names no provider, so the exception would read nothing", def)
		}
		sets[enumKey(members)] = true
	}
	return sets
}

// enumKey spells a member set in one order, so two sets compare as strings.
func enumKey(members map[string]bool) string {
	return strings.Join(slices.Sorted(maps.Keys(members)), ",")
}

// Transport enums come from the registry. Bot bindings retain their schema-owned
// set; profile fields and writing evidence retain their independent LinkedIn meaning.
func TestNoContractEnumSpellsARegisteredTransport(t *testing.T) {
	t.Parallel()
	testworkspace.Setup(t)
	owner := testworkspace.OwnerConn(t)
	ctx := context.Background()

	rows, err := owner.Query(ctx, `SELECT provider FROM channel_provider ORDER BY provider`)
	if err != nil {
		t.Fatalf("reading the provider registry: %v", err)
	}
	var providers []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			t.Fatalf("scanning a provider: %v", err)
		}
		providers = append(providers, p)
	}
	rows.Close()
	if len(providers) == 0 {
		t.Fatal("the provider registry is empty, so this test would pass by having nothing to check")
	}

	raw, err := os.ReadFile(contractPath(t, "crm.yaml"))
	if err != nil {
		t.Fatalf("reading the contract: %v", err)
	}

	allowed := botBindingProviderSets(ctx, t, owner)

	defer memberChatNetworkEnums.AssertAllMatched(t)
	for _, item := range contractEnums(t, raw) {
		members := item.Members
		trimmed := make(map[string]bool, len(members))
		for _, m := range members {
			trimmed[strings.Trim(strings.TrimSpace(m), `'"`)] = true
		}
		if allowed[enumKey(trimmed)] || connectsABotTheSchemaAdmits(item.Path, trimmed, allowed) {
			continue
		}
		for _, provider := range providers {
			if trimmed[provider] && !independentLinkedInMeaning(item.Path, provider) &&
				!memberChatNetworkEnums.Waived(t, item.Path) {
				t.Errorf("contract enum %s %v spells the registered transport %q; a provider vocabulary is a deployment fact and cannot live in an installation-independent enum — use ProviderRef",
					item.Path, members, provider)
			}
		}
	}
}

// activity_kind holds EXACTLY the contract's kind vocabulary. One statement
// binding the table to the document, so the two cannot drift into a state where
// a contract-valid kind fails an FK it has no way to know about — the failure
// mode 0240's own seed comment describes — or where the table carries a kind
// nothing can be written with.
//
// The contract side is read through the GENERATED Valid(), not by scraping the
// YAML: the generator already decided what the enum is, a text scan cannot tell
// Activity.kind from an unrelated `kind` enum elsewhere in the document (the
// legal-page kinds are home/impressum/team), and a test that has to be taught
// which node to look at is a list again.
func TestActivityKindTableMatchesTheContractKindEnum(t *testing.T) {
	t.Parallel()
	testworkspace.Setup(t)
	owner := testworkspace.OwnerConn(t)
	ctx := context.Background()

	rows, err := owner.Query(ctx, `SELECT kind FROM activity_kind ORDER BY kind`)
	if err != nil {
		t.Fatalf("reading activity_kind: %v", err)
	}
	var inTable []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatalf("scanning a kind: %v", err)
		}
		inTable = append(inTable, k)
	}
	rows.Close()
	if len(inTable) == 0 {
		t.Fatal("activity_kind is empty, so this test would pass by having nothing to check")
	}

	// Every kind the table carries must be one the contract admits.
	for _, k := range inTable {
		if !commonapi.ActivityKind(k).Valid() {
			t.Errorf("activity_kind carries %q and the contract does not admit it: a kind nothing can be written with is a vocabulary nobody maintains", k)
		}
	}

	// And the reverse, which is the direction that breaks a caller: every kind
	// the contract admits must exist in the table, or a contract-valid request
	// fails a foreign key the caller cannot see.
	//
	// This half IS a hand-written list, unlike everything else in this file: the
	// generator emits no All-slice to walk, and Valid() answers per value rather
	// than enumerating. A seventh kind added to the contract without a row here
	// would pass — stated rather than glossed, because a test that looks derived
	// and is not is worse than one that admits it.
	seeded := make(map[string]bool, len(inTable))
	for _, k := range inTable {
		seeded[k] = true
	}
	for _, k := range []commonapi.ActivityKind{
		commonapi.ActivityKindCall,
		commonapi.ActivityKindEmail,
		commonapi.ActivityKindMeeting,
		commonapi.ActivityKindMessage,
		commonapi.ActivityKindNote,
		commonapi.ActivityKindTask,
	} {
		if !seeded[string(k)] {
			t.Errorf("the contract admits kind %q and activity_kind does not carry it: a contract-valid request would fail a foreign key the caller cannot see", k)
		}
	}
}

// memberChatNetworkEnums name the chat network a member's own account is on, as
// the member links it. They are networks, not this deployment's transports.
var memberChatNetworkEnums = gatekit.Waive(map[string]string{
	"components/schemas/ChatNetwork":                               "the network of a member's own chat account, as the member links it; a network offers or lacks a personal account link whatever this deployment registers",
	"paths//me/chat-identities/{network}/parameters/0/schema":      "the same network, named in the route a member links or unlinks their own account on",
	"paths//me/chat-identities/{network}/code/parameters/0/schema": "the same network, named in the route a member cancels their own code on",
})

// connectRequestProviderPath is the enum of the bot connectors ConnectChannel
// takes a token for. An account connection rides on one of them and is never
// connected this way, so the enum is narrower than the connection table's check.
const connectRequestProviderPath = "components/schemas/ConnectChannelRequest/properties/provider"

// connectsABotTheSchemaAdmits exempts that one enum while every member is one a
// bot-binding table's provider check admits, so a provider the schema refuses
// still fails here.
func connectsABotTheSchemaAdmits(path string, members map[string]bool, allowed map[string]bool) bool {
	if path != connectRequestProviderPath {
		return false
	}
	for set := range allowed {
		admits := map[string]bool{}
		for provider := range strings.SplitSeq(set, ",") {
			admits[provider] = true
		}
		within := true
		for member := range members {
			within = within && admits[member]
		}
		if within {
			return true
		}
	}
	return false
}
