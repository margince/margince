// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import { Button } from "../../design-system/atoms";
import { useT } from "../../i18n";
import type { BusinessAccount } from "./connectors.businessapi";
import {
  type SignupKind,
  WhatsAppSignupStart,
} from "./connectors.whatsappsignup";

/** The kind a connected number was signed up as, where its row proves it. Meta
 *  sends back replies typed in the WhatsApp Business app only for a Coexistence
 *  number. Nothing on the row proves a Cloud API number, so the dialog asks. */
export function signupKindOf(
  account: Pick<BusinessAccount, "lastEchoAt">,
): SignupKind | undefined {
  return account.lastEchoAt ? "coexistence" : undefined;
}

/** Connect with Meta again, the one fix for a number whose Meta access ends.
 *  Picking the same number after Meta's login renews its connection in place. */
export function WhatsAppReconnectButton({
  primary,
  kind,
}: Readonly<{ primary?: boolean; kind?: SignupKind }>) {
  const t = useT();
  const [open, setOpen] = useState(false);
  return (
    <>
      <Button
        aria-haspopup="dialog"
        variant={primary ? "primary" : undefined}
        onClick={() => setOpen(true)}
      >
        {t("connectors.whatsapp.reconnect")}
      </Button>
      {open && (
        <WhatsAppSignupStart known={kind} onClose={() => setOpen(false)} />
      )}
    </>
  );
}
