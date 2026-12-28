// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package releasefeed

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"testing"
	"time"
)

func TestAReleaseMustBeCurrentSignedAndNewer(t *testing.T) {
	public, secret, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	example := Release{Version: "v1.10.0", Severity: "high", Advisory: "GHSA-2345-6789-2345", Issued: now, Expires: now.Add(24 * time.Hour)}
	encode := func(v any) []byte {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	payload := encode(example)
	signed := map[string][]byte{"payload": payload, "signature": ed25519.Sign(secret, payload)}
	valid := encode(signed)
	notice, err := verified(valid, public, now)
	if err != nil || notice.available("1.9.0", now) == nil || notice.available("v1.9.0", now) == nil || notice.Advisory != example.Advisory || notice.Severity != "high" {
		t.Fatalf("notice %v: %v", notice, err)
	}
	for _, installed := range []string{"dev", example.Version, "v2.0.0"} {
		if notice.available(installed, now) != nil {
			t.Errorf("offered update to %s", installed)
		}
	}
	for _, at := range []time.Time{now.Add(-time.Hour), example.Expires} {
		if _, err := verified(valid, public, at); err == nil {
			t.Errorf("accepted stale or future feed at %s", at)
		}
	}
	example.Severity = "low"
	signed["payload"] = encode(example)
	if _, err := verified(encode(signed), public, now); err == nil {
		t.Error("accepted altered severity")
	}
}
