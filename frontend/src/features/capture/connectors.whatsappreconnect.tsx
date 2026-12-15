// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import { Button } from "../../design-system/atoms";
import { useT } from "../../i18n";
import { WhatsAppSignupStart } from "./connectors.whatsappsignup";

/** Connect with Meta again, the one fix for a number whose Meta access ends.
 *  Picking the same number after Meta's login renews its connection in place. */
export function WhatsAppReconnectButton({
  primary,
}: Readonly<{ primary?: boolean }>) {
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
      {open && <WhatsAppSignupStart onClose={() => setOpen(false)} />}
    </>
  );
}
