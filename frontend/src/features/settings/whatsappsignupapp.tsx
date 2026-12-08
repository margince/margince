// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId } from "react";
import { ProviderMark } from "../../design-system/provider-mark";
import { ProviderListNote, ProviderRow } from "../../design-system/providerrow";
import { useT } from "../../i18n";
import { useCan, useCanWrite } from "../../lib/capability";
import { useMe } from "../../lib/session";
import { OAuthProviderRow } from "./oauth-apps-card";

/** The Meta app that WhatsApp's Connect with Meta signs customers in with, as a
 *  row of the WhatsApp card. Settings owns the app, so the page passes the row
 *  into the capture feature's card. */
export function WhatsAppSignupAppRow() {
  const t = useT();
  const me = useMe();
  const canRead = useCan("capture_settings", "read");
  const canManage = useCanWrite("capture_settings", "update");
  const reason = useId();
  if (!me.isSuccess) return null;
  // The app's read answers 403 without the settings read, and a retry cannot
  // change that answer.
  if (!canRead)
    return (
      <ProviderRow
        mark={<ProviderMark providerKey="meta" />}
        name={t("oauthApp.meta.title")}
        status={{ tone: "default", label: t("state.withheld") }}
      />
    );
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
