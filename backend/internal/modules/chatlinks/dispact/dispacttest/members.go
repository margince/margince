// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package dispacttest

import "maps"

// Refuse makes the chat leave email out of every channel and every owner
// appointment, under Dispact's reason code, such as not_in_audience.
func (s *Server) Refuse(email, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refused[email] = reason
}

// RefuseOwner makes the chat add email to channels but never make it an
// owner, under Dispact's reason code, such as promote_failed.
func (s *Server) RefuseOwner(email, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.unpromoted[email] = reason
}

// Allow takes back every refusal of email, as an admin who widens the app's
// audience does.
func (s *Server) Allow(email string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.refused, email)
	delete(s.unpromoted, email)
}

// Created is how many channels the bot made under an external key.
func (s *Server) Created() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.keys)
}

// Owners are the emails the bot made channel owners, in order.
func (s *Server) Owners() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.owners...)
}

// admit adds each requested email to set and to log. One already in set is
// answered as already there; one in refused fails with its reason.
//
//craft:ignore naked-any body is the request's JSON, and failed its answer's
func (s *Server) admit(body map[string]any, refused map[string]string, set map[string]bool, log *[]string) (added, already []string, failed []map[string]any) {
	emails, _ := body["emails"].([]any) //craft:ignore unchecked-type-assertion no emails adds no one
	added, already, failed = []string{}, []string{}, []map[string]any{}
	for _, email := range emails {
		address, ok := email.(string)
		reason, isRefused := refused[address]
		switch {
		case !ok:
		case isRefused:
			failed = append(failed, map[string]any{fieldEmail: address, "reason": reason})
		case set[address]:
			already = append(already, address)
		default:
			set[address] = true
			*log = append(*log, address)
			added = append(added, address)
		}
	}
	return added, already, failed
}

func (s *Server) joinedTo(slug string) map[string]bool { return setOf(s.joined, slug) }

func (s *Server) ownedIn(slug string) map[string]bool { return setOf(s.owned, slug) }

func setOf(sets map[string]map[string]bool, slug string) map[string]bool {
	if sets[slug] == nil {
		sets[slug] = map[string]bool{}
	}
	return sets[slug]
}

// unpromotable maps each address an owner appointment in slug fails for to its
// reason. Dispact promotes only a member of the channel, so a requested
// address that never joined fails as promote_failed.
//
//craft:ignore naked-any body is the request's JSON
func (s *Server) unpromotable(slug string, body map[string]any) map[string]string {
	out := maps.Clone(s.refused)
	maps.Copy(out, s.unpromoted)
	emails, _ := body["emails"].([]any) //craft:ignore unchecked-type-assertion no emails promotes no one
	for _, email := range emails {
		if address, ok := email.(string); ok && !s.joinedTo(slug)[address] {
			if _, known := out[address]; !known {
				out[address] = "promote_failed"
			}
		}
	}
	return out
}
