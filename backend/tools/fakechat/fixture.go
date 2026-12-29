// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/margince/margince/backend/internal/modules/chatlinks/dispact/dispacttest"
)

// fixture is the chat the lane's cases find: one team, its members, and its
// channels with their talk so far.
type fixture struct {
	Team    string               `json:"team"`
	Members []dispacttest.Member `json:"members"`
	// Refused names the addresses the chat leaves out of channels, by Dispact's
	// reason code, such as not_in_audience.
	Refused  map[string]string `json:"refused"`
	Channels []struct {
		Slug     string `json:"slug"`
		Kind     string `json:"kind"`
		Messages []struct {
			Seq    int64  `json:"seq"`
			Thread int64  `json:"thread"`
			User   string `json:"user"`
			Email  string `json:"email"`
			Text   string `json:"text"`
			// At may be left out: the message then falls after any link made in the sweep.
			At time.Time `json:"at"`
		} `json:"messages"`
	} `json:"channels"`
}

// undatedAfter is longer than a sweep. A channel link reads only what was posted
// after it was made, and the lane makes its links once the fake is up.
const undatedAfter = 24 * time.Hour

// load builds the native-mode fake a fixture describes, started at the given
// time. A channel's kind is private, with the bot in it, or public.
func load(raw []byte, started time.Time) (*dispacttest.Server, error) {
	var f fixture
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("fakechat: the fixture does not decode: %w", err)
	}
	if f.Team == "" || len(f.Members) == 0 {
		return nil, errors.New("fakechat: the fixture names no team or no members")
	}
	chat := dispacttest.New(f.Team)
	for _, ch := range f.Channels {
		switch ch.Kind {
		case "private":
			chat.AddChannel(ch.Slug)
		case "public":
			chat.AddPublicChannel(ch.Slug)
		default:
			return nil, fmt.Errorf("fakechat: channel %q has kind %q, want private or public", ch.Slug, ch.Kind)
		}
		replies := map[int64]int{}
		for _, m := range ch.Messages {
			if m.Thread != 0 {
				replies[m.Thread]++
			}
		}
		history := make([]dispacttest.Message, 0, len(ch.Messages))
		for _, m := range ch.Messages {
			if m.At.IsZero() {
				m.At = started.Add(undatedAfter + time.Duration(m.Seq)*time.Minute)
			}
			history = append(history, dispacttest.Message{
				Seq: m.Seq, ThreadSeq: m.Thread, ReplyCount: replies[m.Seq],
				UserName: m.User, UserEmail: m.Email, Text: m.Text, PostedAt: m.At,
			})
		}
		chat.Seed(ch.Slug, history...)
	}
	for email, reason := range f.Refused {
		chat.Refuse(email, reason)
	}
	chat.Native(f.Members...)
	return chat, nil
}
