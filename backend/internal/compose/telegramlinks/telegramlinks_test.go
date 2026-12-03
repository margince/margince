// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package telegramlinks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture/telegram"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
	"github.com/margince/margince/backend/internal/shared/ports/connector"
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

func TestAnAnswerHoldsOnlyInsideTheInterval(t *testing.T) {
	var asked lookups
	start := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	link := &telegram.BusinessConnection{ID: "bc-1"}

	if _, answered := asked.answer("bot/bc-1", start); answered {
		t.Fatal("a link never asked about has an answer")
	}
	asked.remember("bot/bc-1", start, link)
	if got, answered := asked.answer("bot/bc-1", start.Add(lookupInterval-time.Second)); !answered || got != link {
		t.Errorf("inside the interval: answer %v (answered=%v), want the remembered link", got, answered)
	}
	if _, answered := asked.answer("bot/bc-2", start); answered {
		t.Error("another link shares the answer")
	}
	if _, answered := asked.answer("bot/bc-1", start.Add(lookupInterval)); answered {
		t.Error("an answer past the interval still holds")
	}
}

func TestRememberingPastTheIntervalForgetsTheOldAnswers(t *testing.T) {
	var asked lookups
	start := time.Date(2026, 12, 3, 9, 0, 0, 0, time.UTC)
	asked.remember("bot/bc-old", start, nil)

	asked.remember("bot/bc-new", start.Add(lookupInterval), nil)

	if _, kept := asked.asked["bot/bc-old"]; kept {
		t.Error("an answer older than the interval is still remembered")
	}
}

// linkAPI is the Bot API boundary: it holds some links and refuses every other id.
type linkAPI struct {
	telegram.API
	held      map[string]telegram.BusinessConnection
	throttled string
	down      string
	asked     []string
}

func (a *linkAPI) GetBusinessConnection(_ context.Context, _ string, id string) (telegram.BusinessConnection, error) {
	a.asked = append(a.asked, id)
	if id == a.throttled {
		return telegram.BusinessConnection{}, errors.Join(telegram.ErrRequestRejected, &connector.RateLimitedError{RetryAfter: time.Minute})
	}
	if id == a.down {
		return telegram.BusinessConnection{}, fmt.Errorf("telegram: getBusinessConnection: upstream status 502: %w", telegram.ErrUnreachable)
	}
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

	found, _, err := r.Recover(context.Background(), ids.NewV7(), "1:x", batch)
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

	_, acknowledged, err := r.Recover(context.Background(), bot, "1:x", batch)
	if err != nil {
		t.Fatalf("Recover: %v", err)
	}
	if len(api.asked) != lookupsPerBatch {
		t.Fatalf("asked %d times, want the cap of %d", len(api.asked), lookupsPerBatch)
	}
	if len(acknowledged) != lookupsPerBatch {
		t.Fatalf("acknowledged %d updates, want the %d before the first link left unasked", len(acknowledged), lookupsPerBatch)
	}
	if _, _, err := r.Recover(context.Background(), bot, "1:x", batch); err != nil {
		t.Fatalf("Recover: %v", err)
	}
	if len(api.asked) != lookupsPerBatch+2 {
		t.Errorf("asked %d times after a second poll, want only the two links not asked yet", len(api.asked))
	}
	*now = now.Add(lookupInterval)
	if _, _, err := r.Recover(context.Background(), bot, "1:x", batch[:1]); err != nil || len(api.asked) != lookupsPerBatch+3 {
		t.Errorf("after the interval: asked %d times (%v), want the link asked again", len(api.asked), err)
	}
}

func TestARetriedBatchRecoversTheLinkAgainWithoutAsking(t *testing.T) {
	api := &linkAPI{held: map[string]telegram.BusinessConnection{"bc-missed": {ID: "bc-missed", OwnerID: "880301", Enabled: true}}}
	r, _ := recoverer(api)
	bot := ids.NewV7()
	batch := []json.RawMessage{businessMessage(1, "bc-missed"), businessMessage(2, "bc-gone")}
	if _, _, err := r.Recover(context.Background(), bot, "1:x", batch); err != nil {
		t.Fatalf("Recover: %v", err)
	}

	found, _, err := r.Recover(context.Background(), bot, "1:x", batch)
	if err != nil {
		t.Fatalf("Recover on retry: %v", err)
	}
	if len(found) != 1 || found[0].ID != "bc-missed" {
		t.Errorf("retry recovered %+v, want the link the first try found", found)
	}
	if len(api.asked) != 2 {
		t.Errorf("asked %d times over two tries, want each link once", len(api.asked))
	}
}

func TestAThrottledAskStopsTheRecoveryAndIsAskedAgainOnTheNextPoll(t *testing.T) {
	api := &linkAPI{throttled: "bc-busy"}
	r, _ := recoverer(api)
	bot := ids.NewV7()
	batch := []json.RawMessage{businessMessage(1, "bc-busy"), businessMessage(2, "bc-later")}

	_, _, err := r.Recover(context.Background(), bot, "1:x", batch)
	if limited, ok := errors.AsType[*connector.RateLimitedError](err); !ok || limited.RetryAfter != time.Minute {
		t.Fatalf("Recover = %v, want Telegram's throttle with its interval", err)
	}
	api.throttled = ""
	if _, _, err := r.Recover(context.Background(), bot, "1:x", batch); err != nil {
		t.Fatalf("Recover after the throttle: %v", err)
	}
	if want := []string{"bc-busy", "bc-busy", "bc-later"}; !slices.Equal(api.asked, want) {
		t.Errorf("asked about %v, want %v: a throttled link is not remembered as answered", api.asked, want)
	}
}

func TestRecoverPassesOnAFailedReadOfTheBotsLinks(t *testing.T) {
	r, _ := recoverer(&linkAPI{})
	unreadable := errors.New("database unavailable")
	r.Unknown = func(context.Context, ids.UUID, []string) ([]string, error) { return nil, unreadable }

	if _, _, err := r.Recover(context.Background(), ids.NewV7(), "1:x", []json.RawMessage{businessMessage(1, "bc-1")}); !errors.Is(err, unreadable) {
		t.Errorf("Recover = %v, want the read failure", err)
	}
}

func TestAnOutageIsNoAnswerAndTheLinkIsAskedAgainOnTheNextPoll(t *testing.T) {
	api := &linkAPI{down: "bc-1", held: map[string]telegram.BusinessConnection{"bc-1": {ID: "bc-1", OwnerID: "880301", Enabled: true}}}
	r, _ := recoverer(api)
	bot := ids.NewV7()
	batch := []json.RawMessage{businessMessage(1, "bc-1")}

	if _, acknowledged, err := r.Recover(context.Background(), bot, "1:x", batch); !errors.Is(err, telegram.ErrUnreachable) || len(acknowledged) != 0 {
		t.Fatalf("Recover = %d updates, %v; want none and the outage, so the batch comes back", len(acknowledged), err)
	}
	api.down = ""
	found, _, err := r.Recover(context.Background(), bot, "1:x", batch)
	if err != nil || len(found) != 1 {
		t.Errorf("after the outage: found %+v (%v), want the link Telegram holds", found, err)
	}
}

func TestACancelledPollIsNoAnswer(t *testing.T) {
	r, _ := recoverer(&linkAPI{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, acknowledged, err := r.Recover(ctx, ids.NewV7(), "1:x", []json.RawMessage{businessMessage(1, "bc-1")}); !errors.Is(err, context.Canceled) || len(acknowledged) != 0 {
		t.Errorf("Recover = %d updates, %v; want none and the cancellation, so the batch comes back", len(acknowledged), err)
	}
}

func TestTheAcknowledgedPartStaysBelowAWithheldUpdateWhateverTheBatchOrder(t *testing.T) {
	r, _ := recoverer(&linkAPI{})
	// Six unknown links, so the cap leaves bc-5 unasked; its update is numbered below the five before it.
	batch := []json.RawMessage{
		businessMessage(4, "bc-0"), businessMessage(5, "bc-1"), businessMessage(6, "bc-2"),
		businessMessage(7, "bc-3"), businessMessage(8, "bc-4"), businessMessage(3, "bc-5"), businessMessage(2, "bc-0"),
	}

	_, acknowledged, err := r.Recover(context.Background(), ids.NewV7(), "1:x", batch)
	if err != nil {
		t.Fatalf("Recover: %v", err)
	}
	if highest := telegram.HighestUpdateID(acknowledged); highest >= 3 {
		t.Errorf("acknowledged up to update %d, want below update 3, which names the link left unasked", highest)
	}
	if len(acknowledged) != 1 {
		t.Errorf("acknowledged %d updates, want only update 2", len(acknowledged))
	}
}
