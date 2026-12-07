// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId } from "react";
import {
  PanelBody,
  PanelGroupHead,
  PanelIntro,
} from "../../design-system/panel";
import { ProviderList } from "../../design-system/providerrow";
import { useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { OAuthProviderRow } from "./oauth-apps-card";

/** The Meta app that WhatsApp's Connect with Meta signs customers in with, as a
 *  group of the WhatsApp card. Settings owns the app, so the page passes the
 *  group into the capture feature's card. */
export function WhatsAppSignupAppGroup() {
  const t = useT();
  const canManage = useCanWrite("capture_settings", "update");
  const reason = useId();
  return (
    <>
      <PanelGroupHead level="h4" title={t("connectors.channel.metaGroup")} />
      <PanelBody>
        <PanelIntro>{t("oauthApp.meta.sub")}</PanelIntro>
        {!canManage && <p id={reason}>{t("oauthApp.noWriteReason")}</p>}
        <ProviderList headingLevel="h4">
          <OAuthProviderRow
            provider="meta"
            refusedBy={canManage ? undefined : reason}
          />
        </ProviderList>
      </PanelBody>
    </>
  );
}
