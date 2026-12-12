// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package chatlinks

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/margince/margince/backend/internal/modules/chatlinks/chatwire"
	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact"
)

// identityOf turns a typed channel name or link into the text the chat looks a
// channel up by. A link naming two channels, or a Teams link to another tenant,
// is refused. A Slack link's team is not compared: the bot reads by ID with its
// own token. Other text is only trimmed; parsed says it was a channel link.
func identityOf(ctx context.Context, chat Chat, provider, raw string) (identity string, parsed bool, err error) {
	text := strings.TrimSpace(raw)
	link, ok := httpsLink(text)
	if !ok {
		return text, false, nil
	}
	segments := strings.Split(strings.Trim(link.Path, "/"), "/")
	host := strings.ToLower(link.Hostname())
	switch {
	case provider == ProviderSlack && slackHost(host):
		identity, err = slackIdentity(link, host, segments, text)
	case provider == ProviderTeams && host == "teams.microsoft.com":
		identity, err = teamsIdentity(ctx, chat, link, segments, text)
	default:
		return text, false, nil
	}
	return identity, err == nil && identity != text, err
}

// httpsLink is the text as an https link without credentials; any other text is a name.
func httpsLink(text string) (*url.URL, bool) {
	link, err := url.Parse(text)
	if err != nil || link.Scheme != "https" || link.User != nil {
		return nil, false
	}
	return link, true
}

func slackHost(host string) bool {
	return host == "slack.com" || strings.HasSuffix(host, ".slack.com")
}

// slackIdentity takes the ID from /archives/<ID>, from the web client's
// address bar (app.slack.com/client/<team>/<ID>) or from the channel parameter.
// When a link carries both, they must agree. Slack spells every channel ID in
// upper case, and the bot reads the channel back by that spelling.
func slackIdentity(link *url.URL, host string, segments []string, text string) (string, error) {
	fromPath := ""
	switch {
	case len(segments) >= 2 && segments[0] == "archives":
		fromPath = strings.ToUpper(segments[1])
	case host == "app.slack.com" && len(segments) >= 3 && segments[0] == "client" && segments[2] != "":
		fromPath = strings.ToUpper(segments[2])
	}
	fromQuery := strings.ToUpper(link.Query().Get("channel"))
	switch {
	case fromPath != "" && fromQuery != "" && fromPath != fromQuery:
		return "", ErrChannelNotFound
	case fromPath != "":
		return fromPath, nil
	case fromQuery != "":
		return fromQuery, nil
	}
	return text, nil
}

// teamsIdentity takes the team from groupId and the channel from
// /l/channel/<id>. A tenantId in the link must be the installation's tenant.
func teamsIdentity(ctx context.Context, chat Chat, link *url.URL, segments []string, text string) (string, error) {
	team := link.Query().Get("groupId")
	if len(segments) < 3 || segments[0] != "l" || segments[1] != "channel" || segments[2] == "" || team == "" {
		return text, nil
	}
	if tenant := link.Query().Get("tenantId"); tenant != "" {
		bot, err := chat.Me(ctx)
		if err != nil {
			return "", ChatFailure(err)
		}
		own, _, _ := strings.Cut(bot.TeamID, "/")
		if own != "" && !strings.EqualFold(own, tenant) {
			return "", ErrChannelNotFound
		}
	}
	return team + "/" + segments[2], nil
}

// matchChannel picks the channel a typed name or identity means from the list
// the bot can see, and answers its own slug. When nothing matches (ok false)
// the typed text is tried as an identity as it stands. Several channels with
// the name give ErrChannelAmbiguous. An exact slug or ID wins over a display
// name, because the slug is the unique identifier a member can see.
func matchChannel(channels []chatwire.Channel, typed string) (slug string, ok bool, err error) {
	byIdentity := strings.TrimPrefix(typed, "id:")
	var named []chatwire.Channel
	name := strings.TrimPrefix(typed, "#")
	for _, ch := range channels {
		if ch.IsArchived {
			continue
		}
		if strings.EqualFold(ch.Slug, byIdentity) || ch.NativeID != "" && strings.EqualFold(ch.NativeID, byIdentity) {
			return ch.Slug, true, nil
		}
		if namedBy(ch.Name, name) {
			named = append(named, ch)
		}
	}
	if len(named) > 1 {
		named = linkable(named)
	}
	switch len(named) {
	case 0:
		return "", false, nil
	case 1:
		return named[0].Slug, true, nil
	}
	return "", false, ErrChannelAmbiguous
}

// namedBy tells whether a typed name is the channel's name. A Teams list names
// a channel "Team / Channel", so the channel part alone matches too.
func namedBy(channelName, typed string) bool {
	if strings.EqualFold(channelName, typed) {
		return true
	}
	_, short, ok := strings.CutLast(channelName, " / ")
	return ok && strings.EqualFold(short, typed)
}

// The display-name read of a Dispact list is capped, run a few at a time, and
// stops at one deadline. A name is never resolved from part of the list.
const (
	maxNameReads    = 100
	nameReadWorkers = 4
	nameReadTimeout = 30 * time.Second
)

// withDisplayNames reads each channel a link would accept, because Dispact's
// list gives a slug where a read gives the display name. The slug stays the
// identity. Public channels the bot is in are left unread, so they never use up
// the cap a private channel's name needs.
// named is false when the list is over the cap, so no name is guessed.
// A failed read fails the fallback: a dropped channel could be the twin.
func withDisplayNames(ctx context.Context, chat Chat, channels []chatwire.Channel) (out []chatwire.Channel, named bool, err error) {
	var eligible []int
	for i, ch := range channels {
		if !ch.IsArchived && acceptsLink(ch) {
			eligible = append(eligible, i)
		}
	}
	if len(eligible) == 0 || len(eligible) > maxNameReads {
		return channels, false, nil
	}
	out = slices.Clone(channels)
	gone := make([]bool, len(out))
	ctx, cancel := context.WithTimeout(ctx, nameReadTimeout)
	defer cancel()
	failed := make([]error, len(out))
	slots := make(chan struct{}, nameReadWorkers)
	var reads sync.WaitGroup
	for _, i := range eligible {
		reads.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			read, err := chat.Channel(ctx, out[i].Slug)
			switch {
			case errors.Is(err, dispact.ErrChannelGone):
				gone[i] = true
			case err != nil:
				failed[i] = err
			default:
				out[i].Name = read.Name
			}
		})
	}
	reads.Wait()
	if err := errors.Join(failed...); err != nil {
		return nil, false, ChatFailure(err)
	}
	for i := range out {
		out[i].IsArchived = out[i].IsArchived || gone[i]
	}
	return out, true, nil
}

func acceptsLink(ch chatwire.Channel) bool {
	return (ch.IsPrivate || ch.PostingAllowed != nil && !*ch.PostingAllowed) && ch.BotIsMember
}

// linkable keeps the channels a link would accept. A public channel that shares
// a name with a private one then does not make the name ambiguous.
// When none qualifies the first stays, so the link is refused for its cause
// and not as ambiguous: none of the twins could be linked.
func linkable(channels []chatwire.Channel) []chatwire.Channel {
	var out []chatwire.Channel
	for _, ch := range channels {
		if acceptsLink(ch) {
			out = append(out, ch)
		}
	}
	if len(out) == 0 {
		return channels[:1]
	}
	return out
}

// ChannelIdentity resolves what the member typed against the channels the bot
// can see, for every provider, before the chat is asked for one channel. A
// Slack or Teams link already names its channel, so its identity comes from the
// link (Slack ids upper-cased) and the list is never read. The chat's own read
// of the channel then gives the spelling a link stores.
func ChannelIdentity(ctx context.Context, chat Chat, provider, raw string) (string, error) {
	typed, parsed, err := identityOf(ctx, chat, provider, raw)
	switch {
	case err != nil:
		return "", err
	case parsed:
		return typed, nil
	}
	channels, err := chat.Channels(ctx)
	if err != nil {
		return "", ChatFailure(err)
	}
	slug, ok, err := matchChannel(channels, typed)
	if err == nil && !ok && provider == ProviderDispact {
		var named bool
		if channels, named, err = withDisplayNames(ctx, chat, channels); err == nil && named {
			slug, ok, err = matchChannel(channels, typed)
		}
	}
	switch {
	case err != nil:
		return "", err
	case ok:
		return slug, nil
	}
	return typed, nil
}
