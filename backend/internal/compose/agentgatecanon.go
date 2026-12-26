// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package compose

// The canonicalization the REST agent gate hashes for staging and redemption.
//
// Split from agentgate.go on the 500-line cap, along a boundary already
// implicit in the file. agentgate.go decides admission. This is the one
// thing stageOrRedeem (agentgatestaging.go) hashes a call through.
// Keeping it together matters. A caller that diverges on operation, path,
// headers or body diverges on the identity a staged approval binds to.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"unicode/utf8"

	"github.com/margince/margince/backend/internal/platform/httperr"
)

// canonicalHeaders is the one request header that changes what a staged call
// executes without the gate itself already deciding it. Idempotency-Key says
// whether a retry is a fresh effect, a replay or a conflict, and it reaches
// the handler as the caller sent it. The refused attempt performed nothing,
// and only a 2xx settles a claim (idempotency.go), so the retry can send it again.
//
// If-Match is deliberately NOT here, though it is also execution-relevant.
// On the redemption path the gate OVERWRITES the caller's If-Match with the
// version pin taken at staging time (agentgatestaging.go, redeemIfPresented).
// It does so before the handler ever reads it. Hashing If-Match would
// make the retry unredeemable by the version the agent just saw.
// It would protect nothing the server-side pin does not already protect.
//
// Every other header (Authorization, User-Agent, tracing headers, …) is
// excluded for the same reason it always was: hashing one would make an
// approval unredeemable from a different client, which is a worse bug than
// the one this guards against.
func canonicalHeaders(h http.Header) map[string]string {
	out := map[string]string{}
	if v := h.Get(idempotencyKeyHeader); v != "" {
		out[idempotencyKeyHeader] = v
	}
	return out
}

// canonicalRESTCall canonicalizes the request into the bytes both staging
// and redemption hash: decoding into maps and re-marshaling sorts keys at
// every depth and folds equivalent number spellings ("1" vs "1.0" vs "1e0")
// to the same value, so "identical call" is a property of content, not of
// the client's serialization habits. The decode into `any` also draws the
// one-value boundary this tree already draws elsewhere (httperr.Decode,
// modules/agents/badargs.go): a body carrying trailing content after the
// JSON value — `{"a":1} garbage`, `{"a":1}{"b":2}` — is refused rather than
// silently truncated to its first value.
//
// The `headers` member is present only when canonicalHeaders found
// something to carry: a call presenting no hashed header canonicalizes
// byte-for-byte as it did before this member existed, so a REST-agent
// approval or redemption token minted before headers joined the hash stays
// redeemable. Adding the empty member unconditionally would have changed
// the hash of every call, headered or not.
//
// UTF-8 is checked on both sides of the decode, matching the tool door's
// two-halved check (modules/agents/reserved.go): utf8.Valid on the raw
// bytes catches malformed encoding BEFORE the decode destroys the evidence
// (encoding/json replaces an invalid byte with U+FFFD, so two different
// wire bodies would arrive as one string); the replacement-rune scan on the
// canonical form catches an escaped unpaired surrogate (`"\udcff"`), which
// is valid UTF-8 on the wire and still decodes to U+FFFD, so the byte check
// cannot see it.
//
// That scan runs PER MEMBER rather than over the finished object, because the
// object is where the three inputs stop being distinguishable: json.Marshal
// coerces the path, the body and the header values into one string, so a
// replacement rune from any of them was reported as `body`. A caller told to
// fix a body that is already clean has been handed a task it cannot perform.
func canonicalRESTCall(op, path string, headers http.Header, body []byte) (json.RawMessage, string, error) {
	if !utf8.Valid(body) {
		return nil, "", httperr.Validation("body", "invalid_utf8", "request body must be valid UTF-8")
	}
	var payload any
	if len(bytes.TrimSpace(body)) > 0 {
		if err := json.Unmarshal(body, &payload); err != nil {
			return nil, "", httperr.Validation("body", "invalid_json", "request body must be valid JSON")
		}
	}
	fields := map[string]any{"operation": op, "path": path, "body": payload}
	if hdrs := canonicalHeaders(headers); len(hdrs) > 0 {
		fields["headers"] = hdrs
	}
	canonical, err := json.Marshal(fields)
	if err != nil {
		return nil, "", err
	}
	if err := refuseReplacementRune(path, payload, fields["headers"]); err != nil {
		return nil, "", err
	}
	sum := sha256.Sum256(canonical)
	return canonical, hex.EncodeToString(sum[:]), nil
}

// refuseReplacementRune names WHICH caller-supplied member carries U+FFFD.
//
// Each is marshalled on its own, because the escaped-unpaired-surrogate case
// this catches (`"\udcff"`) is valid UTF-8 on the wire and only becomes the
// replacement rune once encoded — so a scan of the raw input cannot see it, and
// a scan of the assembled object cannot say where it came from.
//
// `operation` is not among them: it is the route's own declared id, supplied by
// this server, so a caller cannot put anything in it and being told to fix it
// would be advice about a value they never sent.
//
//craft:ignore naked-any the members ARE arbitrary decoded JSON — the body is open by operation and the headers map is assembled here — so a concrete type would be a claim about payload shape this must not make
func refuseReplacementRune(path string, body, headers any) error {
	for _, member := range []struct {
		field string
		value any
	}{
		{"path", path},
		{"body", body},
		{"headers", headers},
	} {
		if member.value == nil {
			continue
		}
		encoded, err := json.Marshal(member.value)
		if err != nil {
			return err
		}
		if bytes.ContainsRune(encoded, utf8.RuneError) {
			return httperr.Validation(member.field, "invalid_utf8",
				"the request's "+member.field+" contains the Unicode replacement character, "+
					"which makes two different calls indistinguishable")
		}
	}
	return nil
}
