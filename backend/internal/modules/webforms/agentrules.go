// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webforms

import (
	"context"
	"net/http"
	"slices"

	"github.com/margince/margince/backend/internal/platform/httperr"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// actingAgent reports whether an agent makes this call. A form's secret and its
// promises stay with a user, whichever door the agent comes through.
func actingAgent(ctx context.Context) bool {
	actor, ok := principal.Actor(ctx)
	return ok && actor.Type == principal.PrincipalAgent
}

// refuseAgentSecret keeps a form's secret with a user. An agent may set up the
// rest of a form, but a secret it chose would let it post leads as that form.
func refuseAgentSecret(ctx context.Context, setsSecret bool) error {
	if !setsSecret || !actingAgent(ctx) {
		return nil
	}
	return &httperr.DetailedError{
		Status: http.StatusForbidden, Code: "agent_sets_no_form_secret",
		Detail: "an agent does not set or clear a form's secret; ask the user to do it in the app",
	}
}

// refuseAgentPromiseChange keeps with a user what a form promises a visitor and
// where it takes posts from. Each has legal weight, or lets a site post leads.
func refuseAgentPromiseChange(ctx context.Context, current, next Form) error {
	if !actingAgent(ctx) {
		return nil
	}
	same := sameOrigins(current.AllowedOrigins, next.AllowedOrigins) &&
		current.ConsentRequired == next.ConsentRequired &&
		sameText(current.ConsentWording, next.ConsentWording) &&
		sameText(current.ConsentPolicyVersion, next.ConsentPolicyVersion) &&
		sameText(current.PrivacyNotice, next.PrivacyNotice) &&
		sameText(current.PrivacyNoticeURL, next.PrivacyNoticeURL)
	if same {
		return nil
	}
	return &httperr.DetailedError{
		Status: http.StatusForbidden, Code: "agent_sets_no_form_promise",
		Detail: "an agent does not change a form's origins, consent or privacy notice; ask the user to do it in the app",
	}
}

func sameText(a, b *string) bool {
	return (a == nil) == (b == nil) && (a == nil || *a == *b)
}

// sameOrigins compares two allowlists as sets, because their order means nothing.
func sameOrigins(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}
