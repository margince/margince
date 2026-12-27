// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package webhooks

import (
	"context"
	"net/url"
	"strings"

	"github.com/margince/margince/backend/internal/platform/auth"
	"github.com/margince/margince/backend/internal/shared/kernel/principal"
)

// forReader is a subscription as its caller may see it. A receiver's address
// and body template can carry the receiver's own credential. Examples are a
// capability path, or a token in the query or in a static field. Every role may
// list subscriptions, so only a caller who could change one sees them. The rest
// see the receiver's origin, which is enough to tell subscriptions apart.
func forReader(ctx context.Context, s Subscription) Subscription {
	if auth.AllowsWrite(ctx, rbacObject, principal.ActionUpdate) {
		return s
	}
	s.TargetURL = targetOrigin(s.TargetURL)
	s.BodyTemplate = nil
	return s
}

// deliveryForReader is a delivery as its caller may see it. A stored transport
// failure can quote the receiver's whole address, so a caller who could not
// change the subscription sees only that the request failed.
func deliveryForReader(ctx context.Context, d Delivery) Delivery {
	if d.LastError == nil || auth.AllowsWrite(ctx, rbacObject, principal.ActionUpdate) {
		return d
	}
	for _, prefix := range []string{buildFailedPrefix, requestFailedPrefix} {
		if strings.HasPrefix(*d.LastError, prefix) {
			cause := strings.TrimSuffix(prefix, ": ")
			d.LastError = &cause
		}
	}
	return d
}

// targetOrigin is the scheme and host of a receiver's address, with the user
// info, path, query and fragment dropped. An address that does not parse names
// no origin. The retirement blocker preview names a subscription by the same
// text in SQL, so the two stay one answer.
func targetOrigin(target string) string {
	u, err := url.Parse(target)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host
}
