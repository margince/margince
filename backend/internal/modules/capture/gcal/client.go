// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// This file is the Google Calendar provider I/O: the Calendar v3 capture
// REST calls the connector needs. The authorized-GET transport and the OAuth2
// handshake are the SHARED Google plumbing (capture/googleconn) — this file
// owns only the Calendar-specific endpoints (primary-calendar owner, the
// events.list sync-token paging) and the one Calendar-specific sentinel
// (ErrSyncTokenGone). Both OAuth and API are interfaces so the connector's
// Sync/Authenticate are unit tested against a stub.

package gcal

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/margince/margince/backend/internal/modules/capture/googleconn"
	"github.com/margince/margince/backend/internal/modules/capture/oauthflow"
	"github.com/margince/margince/backend/internal/shared/kernel/backoff"
)

// calendarAPIBase is Google's Calendar v3 root; overridable via NewAPI for
// tests. The connector reads the "primary" calendar only.
const calendarAPIBase = "https://www.googleapis.com/calendar/v3"

// Default Google OAuth endpoints; overridable via OAuthConfig for tests. The
// calendar connector authorizes against the same Google identity platform as Gmail.
// Its grant is its own: the calendar scopes and the profile scope, and no mail scope.
const (
	googleAuthURL  = "https://accounts.google.com/o/oauth2/v2/auth"
	googleTokenURL = "https://oauth2.googleapis.com/token" //nolint:gosec // G101 false positive: Google's public OAuth token *endpoint URL*, not a credential
)

// ReadScope covers capture and occupancy reads. A grant without it cannot
// sync, so it is the scope that decides whether a calendar was granted at all.
const ReadScope = "https://www.googleapis.com/auth/calendar.readonly"

// ConsentScopes are what a calendar consent asks Google for: the read scope,
// and write access to the events this calendar creates (bookings). A mail
// consent that connects the calendar on the same screen asks for these too.
func ConsentScopes() []string {
	return []string{ReadScope, "https://www.googleapis.com/auth/calendar.events.owned"}
}

// initialBackfillDays bounds the first sync's window so a long calendar history
// does not stream unbounded on connect: only events starting within this many
// days back are backfilled, while the returned syncToken still anchors delta
// sync going forward.
const initialBackfillDays = 90

// pageSize bounds one Calendar list page; the connector pages until Google
// returns the nextSyncToken that anchors the next incremental pull.
const pageSize = 250

// qTrue is the string literal Google's events.list expects for its boolean
// query params (singleEvents/showDeleted).
const qTrue = "true"

// ErrAuthRejected and ErrUnreachable are the shared Google transport sentinels,
// re-exported so this package's callers and tests keep a single gcal-local name.
var (
	ErrAuthRejected = googleconn.ErrAuthRejected
	ErrUnreachable  = googleconn.ErrUnreachable
)

// ErrSyncTokenGone marks a syncToken Google no longer honors (it expires); Sync
// falls back to a bounded re-list rather than failing — the calendar analogue
// of Gmail's ErrHistoryGone.
var ErrSyncTokenGone = errors.New("gcal: sync token expired")

// OAuth is the OAuth2 handshake surface the connector consumes — the shared
// Google shape (googleconn.OAuth). compose builds one concrete client and
// injects it here, so this package owns no duplicate token plumbing.
type OAuth = googleconn.OAuth

// OAuthConfig wires the calendar OAuth client. AuthURL/TokenURL default to
// Google's endpoints when empty; tests override TokenURL.
type OAuthConfig struct {
	ClientID     string
	ClientSecret string
	AuthURL      string
	TokenURL     string
	// HTTPClient carries the token exchange and refresh; nil is oauthflow's
	// bounded default.
	HTTPClient *http.Client
}

// NewOAuth builds the calendar OAuth client on the shared oauthflow handshake.
// It is a separate Google authorization from Gmail's,
// and deliberately omits include_granted_scopes: incremental authorization
// would let a calendar consent granted after a Gmail one silently accrue the
// mail-read scope into this credential, breaking the per-connector scope
// boundary. The gcal error sentinels are supplied so the registry classifies
// failures as calendar's own, with accurate diagnostics.
//
//nolint:ireturn // returns the OAuth seam by design — the connector holds it as an interface so tests substitute a stub
func NewOAuth(cfg OAuthConfig) OAuth {
	if cfg.AuthURL == "" {
		cfg.AuthURL = googleAuthURL
	}
	if cfg.TokenURL == "" {
		cfg.TokenURL = googleTokenURL
	}
	return oauthflow.New(oauthflow.Config{
		Provider:     connectorName,
		ClientID:     cfg.ClientID,
		ClientSecret: cfg.ClientSecret,
		Scopes:       append(ConsentScopes(), googleconn.ProfileScope),
		AuthURL:      cfg.AuthURL,
		TokenURL:     cfg.TokenURL,
		HTTPClient:   cfg.HTTPClient,
		// Google needs offline access + a forced consent prompt to return a
		// refresh token. No include_granted_scopes: keep the mail scopes out of
		// this credential.
		AuthParams: map[string]string{
			"access_type": "offline",
			"prompt":      "consent",
		},
		AuthRejected: ErrAuthRejected,
		Unreachable:  ErrUnreachable,
	})
}

// API is the read-only Google Calendar surface the connector uses. All calls
// take a short-lived access token (minted from the refresh token per Sync).
type API interface {
	// PrimaryOwner returns the address of the connected user's primary
	// calendar — its id is the owner's email, the internal-vs-external anchor.
	PrimaryOwner(ctx context.Context, accessToken string) (email string, err error)
	// ListInitial walks a bounded backfill of recent events, as raw event
	// resources, handing each page to page. It returns the nextSyncToken that
	// anchors delta sync going forward.
	ListInitial(ctx context.Context, accessToken string, page PageFunc) (nextSyncToken string, err error)
	// ListIncremental walks the events changed since syncToken and returns the
	// advanced token; ErrSyncTokenGone if the token is too old.
	ListIncremental(ctx context.Context, accessToken, syncToken string, page PageFunc) (nextSyncToken string, err error)
}

// PageFunc takes one page of raw event resources. An error stops the walk and
// is returned unchanged. The walk holds one page at a time, because outsiders'
// invitations decide how many events a calendar has.
type PageFunc func(events [][]byte) error

type httpAPI struct {
	client *http.Client
	base   string
	// now is the clock for the initial-backfill window bound; injectable so a
	// test drives a deterministic timeMin.
	now func() time.Time
	// pause waits between reads of a Meet link Google is still creating.
	pause func(context.Context, time.Duration) error
}

// NewAPI builds the Calendar REST client over the given HTTP client and base
// URL (default Google when base is empty; tests pass an httptest base).
//
//nolint:ireturn // returns the API seam by design — the connector holds it as an interface so tests substitute a stub
func NewAPI(client *http.Client, base string) API {
	if client == nil {
		client = googleconn.BoundedClient()
	}
	if base == "" {
		base = calendarAPIBase
	}
	return &httpAPI{client: client, base: base, now: time.Now, pause: backoff.Sleep}
}

func (a *httpAPI) PrimaryOwner(ctx context.Context, accessToken string) (string, error) {
	var out struct {
		ID string `json:"id"`
	}
	if _, err := googleconn.Get(ctx, a.client, a.base, accessToken, "/calendars/primary", nil, &out); err != nil {
		return "", err
	}
	return out.ID, nil
}

func (a *httpAPI) ListInitial(ctx context.Context, accessToken string, page PageFunc) (string, error) {
	timeMin := a.now().UTC().AddDate(0, 0, -initialBackfillDays).Format(time.RFC3339)
	q := url.Values{
		calendarSingleEvents: {qTrue}, // expand recurrences → each instance is its own keyable event
		// showDeleted stays true across the whole sync lifecycle: Google rejects
		// showDeleted=false alongside a syncToken, so the initial full sync must
		// use the SAME parameter set the incremental sync will. Cancelled events
		// are dropped by the mapper, not the query.
		"showDeleted": {qTrue},
		"timeMin":     {timeMin},
	}
	return a.listPages(ctx, accessToken, q, page)
}

func (a *httpAPI) ListIncremental(ctx context.Context, accessToken, syncToken string, page PageFunc) (string, error) {
	q := url.Values{
		calendarSingleEvents: {qTrue}, // must match the initial sync's expansion
		"showDeleted":        {qTrue}, // deletions arrive as status=cancelled — the mapper drops them
		"syncToken":          {syncToken},
	}
	return a.listPages(ctx, accessToken, q, page)
}

// eventsPage is one page of calendar.events.list. Items are kept as raw JSON so
// each event's original bytes reach the Sink as evidence unchanged.
type eventsPage struct {
	Items         []json.RawMessage `json:"items"`
	NextPageToken string            `json:"nextPageToken"`
	NextSyncToken string            `json:"nextSyncToken"`
}

// The bytes read of one page, and of a page that holds a single event.
const (
	maxPageLen        = googleconn.MaxAnswerLen
	maxSingleEventLen = 64 << 20
)

// page fetches one page, asking for fewer events each time the answer is too
// long to read. Event texts are whatever the inviter sent, and failing the same
// page on every pull would stop the calendar. A single event gets the larger
// bound, since no smaller request can carry it.
func (a *httpAPI) page(ctx context.Context, accessToken string, q url.Values) (eventsPage, int, error) {
	var status int
	var err error
	for _, ask := range []struct {
		events int
		limit  int64
	}{
		{pageSize, maxPageLen}, {pageSize / 10, maxPageLen}, {1, maxSingleEventLen},
	} {
		q.Set(calendarMaxResults, strconv.Itoa(ask.events))
		var page eventsPage
		status, err = googleconn.GetWithin(ctx, a.client, a.base, accessToken, "/calendars/primary/events", q, ask.limit, &page)
		if !errors.Is(err, googleconn.ErrAnswerTooLong) {
			return page, status, err
		}
	}
	return eventsPage{}, status, err
}

// listPages walks every page of an events.list query, handing each page's raw
// event resources to yield, and returns the terminal nextSyncToken. A 410 on
// any page (an expired syncToken) surfaces as ErrSyncTokenGone so Sync can
// re-list from scratch.
func (a *httpAPI) listPages(ctx context.Context, accessToken string, base url.Values, yield PageFunc) (string, error) {
	syncToken := ""
	pageToken := ""
	for {
		q := cloneValues(base)
		if pageToken != "" {
			q.Set("pageToken", pageToken)
		}
		page, status, err := a.page(ctx, accessToken, q)
		if err != nil {
			if status == http.StatusGone {
				return "", ErrSyncTokenGone
			}
			return "", err
		}
		events := make([][]byte, 0, len(page.Items))
		for _, item := range page.Items {
			events = append(events, []byte(item))
		}
		if err := yield(events); err != nil {
			return "", err
		}
		if page.NextPageToken == "" {
			// Only the terminal page carries the delta anchor; a nextSyncToken
			// on an earlier (non-terminal) page is not the watermark and must
			// not be trusted if the last page omits it.
			syncToken = page.NextSyncToken
			break
		}
		pageToken = page.NextPageToken
	}
	if syncToken == "" {
		// A fully-walked list must end on a nextSyncToken (Google's delta
		// anchor). Its absence is a provider-contract violation; surface it as
		// retryable rather than persist an empty cursor that would force a full
		// re-backfill every cycle.
		return "", ErrUnreachable
	}
	return syncToken, nil
}

// cloneValues copies a url.Values so a per-page pageToken never mutates the
// caller's base query.
func cloneValues(in url.Values) url.Values {
	out := make(url.Values, len(in))
	for k, v := range in {
		cp := make([]string, len(v))
		copy(cp, v)
		out[k] = cp
	}
	return out
}
