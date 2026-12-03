// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dispacttest

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"

	"github.com/margince/margince/backend/internal/platform/httperr"
)

// Member is one member of the fake's workspace. Token is the personal token
// they connect their own account with.
type Member struct {
	ID, Name, Email, Token string
}

// nativeCapabilities are what a bot in native mode reports, so Margince reads
// it as Dispact's canonical API.
var nativeCapabilities = []string{"immutable_channel_ids", "canonical_threads", "channel_members"}

// Native answers as Dispact's native mode does. Channels and messages carry
// immutable ids, and the bot reads canonical threads and channel members. Each
// member answers the personal API with their own token, and is in every channel.
func (s *Server) Native(members ...Member) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.native = true
	s.members = append([]Member(nil), members...)
}

// ChannelID is the immutable id native mode gives the channel slug.
func ChannelID(slug string) string { return stableID("channel\x00" + slug) }

// MessageID is the immutable id native mode gives a message of the channel.
func MessageID(slug string, seq int64) string {
	return stableID("message\x00" + slug + "\x00" + TS(seq))
}

// stableID shapes a hash as a UUID, so an id stays the same on every start.
func stableID(key string) string {
	sum := sha256.Sum256([]byte(key))
	sum[6] = sum[6]&0x0f | 0x50
	sum[8] = sum[8]&0x3f | 0x80
	h := hex.EncodeToString(sum[:16])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// channelID keeps the plain mode's id, which Margince reads as a name only.
func (s *Server) channelID(slug string) string {
	if s.native {
		return ChannelID(slug)
	}
	return "id-" + slug
}

// slugOf reads a channel reference by slug or, in native mode, by "id:<id>".
func (s *Server) slugOf(ref string) string {
	id, immutable := strings.CutPrefix(ref, "id:")
	if !immutable || !s.native {
		return ref
	}
	for slug := range s.channels {
		if ChannelID(slug) == id {
			return slug
		}
	}
	for slug := range s.history {
		if ChannelID(slug) == id {
			return slug
		}
	}
	return ref
}

func (s *Server) historyOf(slug string) []Message {
	if history, ok := s.history[slug]; ok {
		return history
	}
	return s.common
}

//craft:ignore naked-any the answer is one history message's JSON
func (s *Server) wireIn(slug string, m Message) map[string]any {
	out := wire(m)
	if !s.native {
		return out
	}
	root := m.Seq
	if m.ThreadSeq != 0 {
		root = m.ThreadSeq
	}
	out["message_id"], out["root_message_id"], out[fieldChannelID] = MessageID(slug, m.Seq), MessageID(slug, root), ChannelID(slug)
	return out
}

// routeNativeChannel answers the canonical reads under one channel.
//
//craft:ignore naked-any the answer is the JSON shape of each route
func (s *Server) routeNativeChannel(slug, rest string) map[string]any {
	switch {
	case rest == fieldMembers:
		return s.roster(slug)
	case strings.HasPrefix(rest, "threads/"):
		return s.thread(slug, strings.TrimPrefix(rest, "threads/"))
	case strings.HasPrefix(rest, "messages/") && strings.HasSuffix(rest, "/source"):
		return s.source(slug, strings.TrimSuffix(strings.TrimPrefix(rest, "messages/"), "/source"))
	}
	return refuse("unknown_method")
}

// roster is the whole roster on one page: every member, and the bot when it
// is in the channel.
//
//craft:ignore naked-any the answer is the roster page's JSON
func (s *Server) roster(slug string) map[string]any {
	roster := []map[string]any{}
	if s.channelOf(slug).BotIsMember {
		roster = append(roster, map[string]any{"id": botID, fieldDisplayName: "margince", fieldIsActive: true, "is_bot": true})
	}
	for _, p := range s.members {
		roster = append(roster, map[string]any{"id": p.ID, fieldDisplayName: p.Name, fieldEmail: p.Email, fieldIsActive: true})
	}
	return map[string]any{
		"ok": true, fieldChannelID: ChannelID(slug), "revision": "1", fieldMembers: roster,
		"complete": true, fieldHasMore: false, fieldResponseMetadata: map[string]any{fieldNextCursor: ""},
	}
}

// thread is a root and its replies, complete on one page.
//
//craft:ignore naked-any the answer is the thread page's JSON
func (s *Server) thread(slug, root string) map[string]any {
	messages := []map[string]any{}
	for _, m := range s.historyOf(slug) {
		top := m.Seq
		if m.ThreadSeq != 0 {
			top = m.ThreadSeq
		}
		if MessageID(slug, top) == root {
			messages = append(messages, s.wireIn(slug, m))
		}
	}
	if len(messages) == 0 {
		return refuse("message_not_found")
	}
	return map[string]any{
		"ok": true, fieldChannelID: ChannelID(slug), "root_message_id": root, "revision": "1",
		"complete": true, fieldHasMore: false, "deleted": false, "messages": messages,
		fieldResponseMetadata: map[string]any{fieldNextCursor: ""},
	}
}

//craft:ignore naked-any the answer is the source lookup's JSON
func (s *Server) source(slug, message string) map[string]any {
	for _, m := range s.historyOf(slug) {
		if MessageID(slug, m.Seq) != message {
			continue
		}
		wired := s.wireIn(slug, m)
		return map[string]any{"ok": true, fieldChannelID: ChannelID(slug), "message_id": message, "root_message_id": wired["root_message_id"]}
	}
	return refuse("message_not_found")
}

// serveMember answers the personal API as the member whose token signs the
// request. It speaks plain JSON and HTTP status codes, unlike the bot API.
func (s *Server) serveMember(w http.ResponseWriter, r *http.Request) {
	member, ok := s.memberOf(r.Header.Get("Authorization"))
	if !ok {
		httperr.WriteJSON(w, http.StatusUnauthorized, map[string]any{"error": "unauthorized"})
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/api/")
	switch {
	case r.Method == http.MethodGet && path == "auth/me":
		httperr.WriteJSON(w, http.StatusOK, s.memberJSON(member))
		return
	case r.Method == http.MethodGet && strings.HasPrefix(path, "users/"):
		if found, known := s.memberByID(strings.TrimPrefix(path, "users/")); known {
			httperr.WriteJSON(w, http.StatusOK, s.memberJSON(found))
			return
		}
	case r.Method == http.MethodGet && strings.HasPrefix(path, "channels/"):
		if answer, known := s.memberChannel(strings.TrimPrefix(path, "channels/")); known {
			httperr.WriteJSON(w, http.StatusOK, answer)
			return
		}
	}
	http.NotFound(w, r)
}

func (s *Server) memberOf(authorization string) (Member, bool) {
	token, bearer := strings.CutPrefix(authorization, "Bearer ")
	for _, p := range s.members {
		if bearer && token == p.Token {
			return p, true
		}
	}
	return Member{}, false
}

func (s *Server) memberByID(id string) (Member, bool) {
	for _, p := range s.members {
		if p.ID == id {
			return p, true
		}
	}
	return Member{}, false
}

//craft:ignore naked-any the answer is one member's JSON
func (s *Server) memberJSON(p Member) map[string]any {
	return map[string]any{"id": p.ID, "workspace_id": s.teamID, fieldDisplayName: p.Name, fieldEmail: p.Email, fieldIsActive: true}
}

// memberChannel answers a channel and its member list as a member sees them.
//
//craft:ignore naked-any the answer is the JSON shape of each route
func (s *Server) memberChannel(path string) (map[string]any, bool) {
	ref, rest, _ := strings.Cut(path, "/")
	slug := s.slugOf(ref)
	ch, known := s.lookup(slug)
	if !known {
		return nil, false
	}
	switch rest {
	case "":
		kind := "public"
		if ch.IsPrivate {
			kind = "private"
		}
		return map[string]any{
			"id": ChannelID(slug), "workspace_id": s.teamID, "slug": slug, fieldName: ch.Name, "type": kind,
			"is_archived": ch.IsArchived, "is_member": true, "allow_threads": true,
		}, true
	case "members-paginated":
		roster := []map[string]any{}
		for _, p := range s.members {
			roster = append(roster, map[string]any{"user_id": p.ID, fieldIsActive: true})
		}
		return map[string]any{fieldMembers: roster, "total": len(roster)}, true
	}
	return nil, false
}
