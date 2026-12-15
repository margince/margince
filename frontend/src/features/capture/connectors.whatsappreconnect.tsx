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

/** The kind the number's last signup chose. A number entered by hand, or
 *  signed up before the kind was kept, has none, so the dialog asks. */
export function signupKindOf(
  account: Pick<BusinessAccount, "signupKind">,
): SignupKind | undefined {
  switch (account.signupKind) {
    case "coexistence":
      return "coexistence";
    case "cloud_api":
      return "standard";
    default:
      return undefined;
  }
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
