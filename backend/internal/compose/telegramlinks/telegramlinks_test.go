// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package telegramlinks

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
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
	var asked lookups
	start := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)

	if !asked.due("bot/bc-1", start) {
		t.Fatal("the first ask about a link was refused")
	}
	if asked.due("bot/bc-1", start.Add(lookupInterval-time.Second)) {
		t.Error("a second ask inside the interval was allowed")
	}
	if !asked.due("bot/bc-2", start.Add(time.Second)) {
		t.Error("an ask about another link was refused")
	}
	if !asked.due("bot/bc-1", start.Add(lookupInterval)) {
		t.Error("an ask once the interval passed was refused")
	}
}

func TestAnAskPastTheIntervalForgetsTheOldAsks(t *testing.T) {
	var asked lookups
	start := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	asked.due("bot/bc-old", start)

	asked.due("bot/bc-new", start.Add(lookupInterval))

	if _, kept := asked.asked["bot/bc-old"]; kept {
		t.Error("an ask older than the interval is still remembered")
	}
}

// linkAPI is the Bot API boundary: it holds some links and refuses every other id.
type linkAPI struct {
	telegram.API
	held  map[string]telegram.BusinessConnection
	asked []string
}

func (a *linkAPI) GetBusinessConnection(_ context.Context, _ string, id string) (telegram.BusinessConnection, error) {
	a.asked = append(a.asked, id)
	link, ok := a.held[id]
	if !ok {
		return telegram.BusinessConnection{}, telegram.ErrRequestRejected
	}
	return link, nil
}

// recoverer knows the links in known and starts its clock at a fixed instant.
func recoverer(api *linkAPI, known ...string) (*Recoverer, *time.Time) {
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	return &Recoverer{
		API: api, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Now: func() time.Time { return now },
		Unknown: func(_ context.Context, _ ids.UUID, named []string) ([]string, error) {
			return slices.DeleteFunc(named, func(id string) bool { return slices.Contains(known, id) }), nil
		},
	}, &now
}

func TestRecoverAsksOnlyAboutLinksTheBotDoesNotKnowAndKeepsWhatTelegramHolds(t *testing.T) {
	api := &linkAPI{held: map[string]telegram.BusinessConnection{"bc-missed": {ID: "bc-missed", OwnerID: "880301", Enabled: true}}}
	r, _ := recoverer(api, "bc-known")
	batch := []json.RawMessage{businessMessage(1, "bc-known"), businessMessage(2, "bc-missed"), businessMessage(3, "bc-gone")}

	found, err := r.Recover(context.Background(), ids.NewV7(), "1:x", batch)
	if err != nil {
		t.Fatalf("Recover: %v", err)
	}
	if len(found) != 1 || found[0].ID != "bc-missed" {
		t.Errorf("recovered %+v, want the one link Telegram holds", found)
	}
	if want := []string{"bc-missed", "bc-gone"}; !slices.Equal(api.asked, want) {
		t.Errorf("asked about %v, want %v: a known link is never asked about", api.asked, want)
	}
}

func TestRecoverAsksAtMostThePerBatchCapAndNotAgainInsideTheInterval(t *testing.T) {
	api := &linkAPI{}
	r, now := recoverer(api)
	bot := ids.NewV7()
	var batch []json.RawMessage
	for i := range lookupsPerBatch + 2 {
		batch = append(batch, businessMessage(i+1, "bc-"+strconv.Itoa(i)))
	}

	if _, err := r.Recover(context.Background(), bot, "1:x", batch); err != nil {
		t.Fatalf("Recover: %v", err)
	}
	if len(api.asked) != lookupsPerBatch {
		t.Fatalf("asked %d times, want the cap of %d", len(api.asked), lookupsPerBatch)
	}
	if _, err := r.Recover(context.Background(), bot, "1:x", batch); err != nil {
		t.Fatalf("Recover: %v", err)
	}
	if len(api.asked) != lookupsPerBatch+2 {
		t.Errorf("asked %d times after a second poll, want only the two links not asked yet", len(api.asked))
	}
	*now = now.Add(lookupInterval)
	if _, err := r.Recover(context.Background(), bot, "1:x", batch[:1]); err != nil || len(api.asked) != lookupsPerBatch+3 {
		t.Errorf("after the interval: asked %d times (%v), want the link asked again", len(api.asked), err)
	}
}

func TestRecoverPassesOnAFailedReadOfTheBotsLinks(t *testing.T) {
	r, _ := recoverer(&linkAPI{})
	unreadable := errors.New("database unavailable")
	r.Unknown = func(context.Context, ids.UUID, []string) ([]string, error) { return nil, unreadable }

	if _, err := r.Recover(context.Background(), ids.NewV7(), "1:x", []json.RawMessage{businessMessage(1, "bc-1")}); !errors.Is(err, unreadable) {
		t.Errorf("Recover = %v, want the read failure", err)
	}
}
