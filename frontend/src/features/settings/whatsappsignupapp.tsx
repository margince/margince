// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId } from "react";
import { ProviderListNote } from "../../design-system/providerrow";
import { useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { OAuthProviderRow } from "./oauth-apps-card";

/** The Meta app that WhatsApp's Connect with Meta signs customers in with, as a
 *  row of the WhatsApp card. Settings owns the app, so the page passes the row
 *  into the capture feature's card. */
export function WhatsAppSignupAppRow() {
  const t = useT();
  const canManage = useCanWrite("capture_settings", "update");
  const reason = useId();
  return (
    <>
      <OAuthProviderRow
        provider="meta"
        refusedBy={canManage ? undefined : reason}
      />
      {!canManage && (
        <ProviderListNote id={reason}>
          {t("oauthApp.noWriteReason")}
        </ProviderListNote>
      )}
    </>
  );
}
