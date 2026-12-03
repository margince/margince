// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

import (
	"encoding/json"
	"slices"
	"strconv"
	"testing"
	"time"
)

func businessMessage(updateID int, link string) json.RawMessage {
	return json.RawMessage(`{"update_id":` + strconv.Itoa(updateID) + `,"business_message":{"message_id":1,"date":1764720000,` +
		`"business_connection_id":"` + link + `","chat":{"id":7,"type":"private"},"from":{"id":7,"first_name":"A"},"text":"hi"}}`)
}

func businessLink(updateID int, link string) json.RawMessage {
	return json.RawMessage(`{"update_id":` + strconv.Itoa(updateID) + `,"business_connection":{"id":"` + link +
		`","user":{"id":880301,"first_name":"Lan"},"is_enabled":true}}`)
}

func TestUnannouncedLinksNamesEachLinkTheBatchDoesNotAnnounceOnce(t *testing.T) {
	batch := []json.RawMessage{
		businessMessage(1, "bc-missed"),
		businessLink(2, "bc-announced"),
		businessMessage(3, "bc-announced"),
		businessMessage(4, "bc-missed"),
		json.RawMessage(`{"update_id":5,"message":{"message_id":2,"date":1764720000,"chat":{"id":9,"type":"private"},"text":"to the bot"}}`),
		businessMessage(6, "bc-second"),
	}

	if got, want := unannouncedLinks(batch), []string{"bc-missed", "bc-second"}; !slices.Equal(got, want) {
		t.Errorf("unannounced links %v, want %v", got, want)
	}
}

func TestUnannouncedLinksSkipsAnUpdateItCannotDecode(t *testing.T) {
	if got := unannouncedLinks([]json.RawMessage{json.RawMessage(`{"update_id":`)}); len(got) != 0 {
		t.Errorf("unannounced links %v from an undecodable update, want none", got)
	}
}

func TestALinkIsAskedAboutAgainOnlyAfterTheInterval(t *testing.T) {
	var lookups linkLookups
	start := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)

	if !lookups.due("bot/bc-1", start) {
		t.Fatal("the first ask about a link was refused")
	}
	if lookups.due("bot/bc-1", start.Add(linkLookupInterval-time.Second)) {
		t.Error("a second ask inside the interval was allowed")
	}
	if !lookups.due("bot/bc-2", start.Add(time.Second)) {
		t.Error("an ask about another link was refused")
	}
	if !lookups.due("bot/bc-1", start.Add(linkLookupInterval)) {
		t.Error("an ask once the interval passed was refused")
	}
}

func TestAnAskPastTheIntervalForgetsTheOldAsks(t *testing.T) {
	var lookups linkLookups
	start := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	lookups.due("bot/bc-old", start)

	lookups.due("bot/bc-new", start.Add(linkLookupInterval))

	if _, kept := lookups.asked["bot/bc-old"]; kept {
		t.Error("an ask older than the interval is still remembered")
	}
}
