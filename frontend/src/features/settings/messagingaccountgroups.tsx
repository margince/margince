// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import { Chapter } from "../../design-system/chapter";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { MessagingProvidersPanel } from "./messagingproviders";

/** Admin → Integrations → Messaging accounts: the company's team messaging
 *  service, and apart from it the accounts customers write to. A member's own
 *  Messenger sign-in is under You → Connections. The connector panels belong
 *  to the capture feature, so the page passes them in. */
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
  return (
    <>
      <Chapter
        id="team-messaging"
        title={t("messenger.serviceTitle")}
        answer={t("messenger.teamGroupAnswer")}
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
    </>
  );
}
