// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package activities

import (
	"strings"
	"time"

	"github.com/margince/margince/backend/internal/platform/database/storekit"
	"github.com/margince/margince/backend/internal/platform/owndomain"
	"github.com/margince/margince/backend/internal/shared/apperrors"
	"github.com/margince/margince/backend/internal/shared/kernel/correspondence"
)

// MailHideSelect names mail by thread keys, one sender address or one domain.
// One of the three is set.
type MailHideSelect struct {
	// Any selects every thread the state allows, for the hidden-mail list.
	Any        bool
	ThreadKeys []string
	Sender     string
	Domain     string
}

// MailThread is one thread as a hide or restore page shows it.
type MailThread struct {
	ThreadKey       string
	Messages        int
	LastAt          time.Time
	Subject         *string
	Protected       bool
	ProtectedReason string
	HiddenAt        *time.Time
}

// MailHideOutcome is what a change reached and what it left alone.
type MailHideOutcome struct {
	Changed []MailThread
	Skipped []string
}

// Scope names the selection's scope.
func (sel MailHideSelect) Scope() string {
	switch {
	case sel.Sender != "":
		return MailHideScopeSender
	case sel.Domain != "":
		return MailHideScopeDomain
	default:
		return MailHideScopeThread
	}
}

// selector renders the thread filter on alias. Messages named by a sender or
// domain pull in their whole thread, because the thread is what is hidden.
func (sel MailHideSelect) selector(alias string, arg func(any) int) (string, error) {
	if sel.Any {
		return sqlAll, nil
	}
	named := 0
	for _, set := range []bool{len(sel.ThreadKeys) > 0, sel.Sender != "", sel.Domain != ""} {
		if set {
			named++
		}
	}
	if named != 1 || len(sel.ThreadKeys) > MailHidePageMax {
		return "", apperrors.ErrInvalidArgument
	}
	switch sel.Scope() {
	case MailHideScopeSender:
		sender := correspondence.Fold(strings.TrimSpace(sel.Sender))
		if strings.Count(sender, "@") != 1 || strings.HasPrefix(sender, "@") || strings.HasSuffix(sender, "@") {
			return "", apperrors.ErrInvalidArgument
		}
		return alias + `.thread_key IN (SELECT m.thread_key FROM activity m WHERE m.kind = 'email'
		  AND m.restricted_at IS NULL AND m.thread_key IS NOT NULL AND m.counterparty_email = $` + itoa(arg(sender)) + `)`, nil
	case MailHideScopeDomain:
		domain := owndomain.Fold(strings.TrimPrefix(strings.TrimSpace(sel.Domain), "@"))
		if domain == "" || strings.Contains(domain, "@") || !strings.Contains(domain, ".") {
			return "", apperrors.ErrInvalidArgument
		}
		folded := owndomain.StoredOfAddress("x@" + domain)
		if folded == nil {
			return "", apperrors.ErrInvalidArgument
		}
		// A sent record may carry only its counterparty address and no address
		// participant, so the address itself is matched too.
		like := "%@" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(domain)
		return alias + `.thread_key IN (SELECT m.thread_key FROM activity m
		  WHERE m.kind = 'email' AND m.restricted_at IS NULL AND m.thread_key IS NOT NULL AND (lower(m.counterparty_email) LIKE $` + itoa(arg(like)) + `
		   OR EXISTS (SELECT 1 FROM activity_participant p WHERE p.activity_id = m.id AND p.address = m.counterparty_email
		     AND p.address_domain_folded = $` + itoa(arg(*folded)) + `)))`, nil
	}
	return alias + `.thread_key = ANY($` + itoa(arg(sel.ThreadKeys)) + `)`, nil
}

// sqlAll is the selector that names every thread.
const sqlAll = "true"

func itoa(n int) string { return storekit.SQLf("%d", n) }
