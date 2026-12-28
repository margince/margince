// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package storekit

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/margince/margince/backend/internal/platform/mailidentity"
	"github.com/margince/margince/backend/internal/platform/mailrole"
)

// MailRoleProof describes a message at receipt. It never grants read or write access.
type MailRoleProof struct {
	Role, Source string
	Since        time.Time
}

// MailEnvelope carries the mailbox and delivery time needed to test address ownership.
type MailEnvelope struct {
	Seat, Connection                               string
	At                                             time.Time
	From, To, Copies                               []string
	Shared, List, VerifiedSender, VerifiedDelegate bool
}

// MailRoleAt requires ownership at delivery and refuses ambiguous claims.
func MailRoleAt(ctx context.Context, tx pgx.Tx, envelope MailEnvelope) (MailRoleProof, error) {
	if !envelope.canResolve() {
		return resolveMailRole(nil, envelope), nil
	}
	records, err := readMailSeatIdentities(ctx, tx)
	if err != nil {
		return MailRoleProof{}, err
	}
	return resolveMailRole(records, envelope), nil
}

func resolveMailRole(records []mailSeatIdentity, e MailEnvelope) MailRoleProof {
	unknown := MailRoleProof{Role: "unknown"}
	switch {
	case e.Shared:
		return MailRoleProof{Role: "shared"}
	case e.List:
		return MailRoleProof{Role: "list"}
	case !e.canResolve():
		return unknown
	}
	match := mailRoleMatcher(records, e)
	if p := match(e.From); p.Role != "" {
		return p
	} else if p.Source != "" {
		if !e.VerifiedSender || len(e.From) != 1 {
			return unknown
		}
		p.Role = "author"
		if e.VerifiedDelegate {
			p.Role = "delegate"
		}
		return p
	}
	if p := match(e.To); p.Role != "" {
		return p
	} else if p.Source != "" {
		p.Role = "direct"
		if len(e.To) != 1 {
			p.Role = "multiple"
		}
		return p
	}
	if p := match(e.Copies); p.Role != "" {
		return p
	} else if p.Source != "" {
		p.Role = "copy"
		return p
	}
	return unknown
}

func mailRoleMatcher(records []mailSeatIdentity, e MailEnvelope) func([]string) MailRoleProof {
	claims := mailSeatClaims(records)
	return func(labels []string) MailRoleProof {
		var proof MailRoleProof
		for _, label := range labels {
			key := mailidentity.SeatAddressKey(label, "")
			if key == "" || claims[key] != e.Seat {
				continue
			}
			if _, role := mailrole.Match(label); role {
				return MailRoleProof{Role: "shared"}
			}
			for _, r := range records {
				if r.seat != e.Seat || r.validFrom == nil || e.At.Before(*r.validFrom) || mailidentity.SeatAddressKey(r.label, "") != key {
					continue
				}
				if r.provedMailbox && r.mailbox == e.Connection {
					return MailRoleProof{Source: provedMailboxSource, Since: *r.validFrom}
				}
				if r.source == "user" && (proof.Since.IsZero() || r.validFrom.After(proof.Since)) {
					proof = MailRoleProof{Role: "declared", Source: r.source, Since: *r.validFrom}
				}
			}
		}
		return proof
	}
}

func (e MailEnvelope) canResolve() bool {
	return !e.List && !e.Shared && e.Seat != "" && e.Connection != "" && !e.At.IsZero()
}
