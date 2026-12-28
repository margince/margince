// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  CalendarDays,
  LogIn,
  Mail,
  MessagesSquare,
} from "../design-system/icons";
import { Chip } from "../design-system/readings";
import { useT } from "../i18n";
import type { Vendor } from "../lib/oauth-app";
import { drawerCopy, messagingOnly } from "./oauth-app-copy";

/** What the app opens up for every user once it is saved, said once for the
 *  setup drawer and the app's row. `dense` fits the row's line of facts. */
export function AppUnlocks({
  provider,
  dense,
}: Readonly<{ provider: Vendor; dense?: boolean }>) {
  const t = useT();
  const messaging = messagingOnly(provider);
  return (
    <>
      <span className={dense ? undefined : "t-caption"}>
        {t("oauthApp.unlocks")}
      </span>
      <Chip icon={messaging ? MessagesSquare : Mail} dense={dense}>
        {t(drawerCopy[provider].unlockMail)}
      </Chip>
      {!messaging && (
        <>
          <Chip icon={CalendarDays} dense={dense}>
            {t("oauthApp.unlock.calendar")}
          </Chip>
          <Chip icon={LogIn} dense={dense}>
            {t("oauthApp.unlock.signIn")}
          </Chip>
        </>
      )}
    </>
  );
}
