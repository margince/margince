// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package company360

// What a suggestion cites, and how a citation identifies the situation it
// fired on. The rules in suggestions.go say WHEN to advise; this file is the
// vocabulary of the receipt under the advice — the record's own words, the
// date they are dated, where they came from — and the fingerprint, which is
// deliberately blind to all of that.

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	commonapi "github.com/margince/margince/backend/internal/contracts/common"
)

// nonEmpty is a citation field that is either the record's own words or
// absent. An empty string on the wire would draw an empty quote block, which
// reads as a record that said nothing rather than as words this reader may
// not see.
func nonEmpty(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

// fingerprint identifies a suggestion by what it fired ON, not by what kind
// it is.
//
// That is what lets a dismissal be both durable and self-expiring: the same
// situation stays dismissed, and a changed one raises again on its own. A
// kind-keyed dismissal would bury every future stall on the account, and the
// surface would get quieter the longer it ran regardless of what happened.
func fingerprint(kind, subject string, evidence []commonapi.CompanyBriefEvidence) string {
	parts := []string{kind, subject}
	for _, cited := range evidence {
		parts = append(parts, string(cited.EntityType)+":"+cited.EntityId.String())
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}
