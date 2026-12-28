// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useState } from "react";
import { AccountAttention } from "../../components/accountattention";
import { Button } from "../../design-system/atoms";
import { Chapter } from "../../design-system/chapter";
import { ProviderRowFolds } from "../../design-system/providerrow";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { MessagingProvidersPanel } from "./messagingproviders";

/** Admin → Integrations → Messaging accounts: the company's team messaging
 *  service, and apart from it the accounts customers write to. A member's own
 *  Messenger sign-in is under You → Connections. The connector panels belong
 *  to the capture feature, so the page passes them in. Each connected account
 *  is one line until the reader opens it, and Expand all opens every one. */
export function MessagingAccountGroups({
  dispactBot,
  customerPanels,
  addCustomerChannel,
}: Readonly<{
  dispactBot: (setUpFacts?: MessageKey) => ReactNode;
  customerPanels: ReactNode;
  /** The one verb that adds an account customers write to. */
  addCustomerChannel?: ReactNode;
}>) {
  const t = useT();
  const [all, setAll] = useState({ round: 0, open: false });
  return (
    <AccountAttention>
      <ProviderRowFolds
        round={all.round}
        open={all.open}
        label={(name, open) =>
          t(open ? "messenger.rowHide" : "messenger.rowShow", { name })
        }
      >
        <Chapter
          id="team-messaging"
          title={t("messenger.serviceTitle")}
          answer={t("messenger.teamGroupAnswer")}
          action={
            <Button
              variant="link"
              onClick={() => setAll({ round: all.round + 1, open: !all.open })}
            >
              {t(all.open ? "messenger.collapseAll" : "messenger.expandAll")}
            </Button>
          }
        >
          <MessagingProvidersPanel dispactBot={dispactBot} />
        </Chapter>
        <Chapter
          id="customer-messaging"
          title={t("messenger.customerGroup")}
          answer={t("messenger.customerGroupAnswer")}
          action={addCustomerChannel}
        >
          {customerPanels}
        </Chapter>
      </ProviderRowFolds>
    </AccountAttention>
  );
}
