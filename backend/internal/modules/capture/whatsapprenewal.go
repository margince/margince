// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

package capture

// Which connected numbers Connect with Meta again renews in place. A renewal
// gives the number the signup's token, which Meta ends, and the Meta app's
// secret. So it fits only a number a signup through that same app connected.

import (
	"context"

	"github.com/margince/margince/backend/internal/modules/capture/whatsapp"
	"github.com/margince/margince/backend/internal/shared/kernel/ids"
)

// WhatsAppRenewal says whether a signup renews a connected number, or why not.
type WhatsAppRenewal string

const (
	// RenewalRenews is a number a signup through the Meta app connected.
	RenewalRenews WhatsAppRenewal = "renews"
	// RenewalEnteredByHand is a number whose token was pasted. Such a token may
	// never end, and the signup's would end it.
	RenewalEnteredByHand WhatsAppRenewal = "entered_by_hand"
	// RenewalOwnApp is a number a signup through another Meta app connected.
	// That app keeps sending its deliveries, signed with its own secret.
	RenewalOwnApp WhatsAppRenewal = "own_app"
)

// whatsappRenewalOf decides by the Meta app's id, never its secret, which an
// admin may reset in Meta while every number keeps the old one.
//
// A number stored before signups kept the app id has none. Only a signup
// records a token end, so such a number with one is renewed. Its signup ran
// through this installation's Meta app, and the renewal records that app's id.
func whatsappRenewalOf(conn WhatsAppConnection, stored whatsappSecrets, app whatsapp.SignupApp) WhatsAppRenewal {
	switch {
	case stored.AppID != "" && stored.AppID != app.ID:
		return RenewalOwnApp
	case stored.AppID != "", conn.TokenExpiresAt != nil:
		return RenewalRenews
	default:
		return RenewalEnteredByHand
	}
}

// refusal is the setup error of a verdict that does not renew, nil otherwise.
func (r WhatsAppRenewal) refusal() error {
	switch r {
	case RenewalOwnApp:
		return &WhatsAppSetupError{Code: SetupNumberOnOwnApp}
	case RenewalEnteredByHand:
		return &WhatsAppSetupError{Code: SetupNumberEnteredByHand}
	default:
		return nil
	}
}

// whatsappRenewal reads a connected number's verdict for a signup through app.
func (s *ChannelStore) whatsappRenewal(ctx context.Context, id ids.UUID, app whatsapp.SignupApp) (WhatsAppRenewal, error) {
	conn, stored, _, err := s.whatsappHook(ctx, id, "")
	if err != nil {
		return "", err
	}
	return whatsappRenewalOf(conn, stored, app), nil
}
