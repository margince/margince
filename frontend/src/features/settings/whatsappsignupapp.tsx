// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId } from "react";
import { Panel, PanelBody, PanelIntro } from "../../design-system/panel";
import { ProviderList } from "../../design-system/providerrow";
import { useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import { OAuthProviderRow } from "./oauth-apps-card";

/** The Meta app that WhatsApp's Connect with Meta signs customers in with. */
export function WhatsAppSignupAppPanel() {
  const t = useT();
  const canManage = useCanWrite("capture_settings", "update");
  const canConnect = useCanWrite("channel_connection", "update");
  const reason = useId();
  if (!canConnect) return null;
  return (
    <Panel title={t("oauthApp.meta.title")}>
      <PanelBody>
        <PanelIntro>{t("oauthApp.meta.sub")}</PanelIntro>
        {!canManage && <p id={reason}>{t("oauthApp.noWriteReason")}</p>}
        <ProviderList>
          <OAuthProviderRow
            provider="meta"
            refusedBy={canManage ? undefined : reason}
          />
        </ProviderList>
      </PanelBody>
    </Panel>
  );
}
