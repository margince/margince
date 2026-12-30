// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useState } from "react";
import { Button } from "../design-system/atoms";
import { Callout } from "../design-system/callout";
import { CloudOff, type LineIcon, WifiOff } from "../design-system/icons";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import {
  type Connectivity,
  type Outage,
  useConnectivity,
} from "../lib/connectivity";
import { useSessionDoubt } from "../lib/session";

/** `unconfirmed`: Margince answers, and its last read of the session failed. */
export type Condition = Connectivity | "unconfirmed";

const NOTICE: Readonly<
  Record<
    Outage | "unconfirmed",
    { icon: LineIcon; title: MessageKey; body: MessageKey }
  >
> = {
  offline: {
    icon: WifiOff,
    title: "connectivity.offline.title",
    body: "connectivity.offline.body",
  },
  unreachable: {
    icon: CloudOff,
    title: "connectivity.unreachable.title",
    body: "connectivity.unreachable.body",
  },
  unconfirmed: {
    icon: CloudOff,
    title: "connectivity.unconfirmed.title",
    body: "connectivity.unconfirmed.body",
  },
};

export function ConnectivityBanner() {
  const connectivity = useConnectivity();
  const { doubted, recheck } = useSessionDoubt();
  // An outage explains the failed read, so it speaks alone.
  const unconfirmed = connectivity === "online" && doubted;
  return (
    <ConnectivityNotice
      state={unconfirmed ? "unconfirmed" : connectivity}
      onRetry={unconfirmed ? recheck : undefined}
    />
  );
}

/** The condition while it holds, and no dismiss: it is a state, and it goes
 *  when the connection comes back. */
export function ConnectivityNotice({
  state,
  onRetry,
}: Readonly<{ state: Condition; onRetry?: () => void }>) {
  const t = useT();
  const [shown, setShown] = useState(state);
  const [restored, setRestored] = useState(false);
  if (state !== shown) {
    setShown(state);
    // An unconfirmed session had its connection all along.
    setRestored(state === "online" && shown !== "unconfirmed");
  }
  const notice = state === "online" ? null : NOTICE[state];
  return (
    // Mounted before its words arrive, since a region inserted with them is not
    // reliably read; the notice inside is `standing`, so it is heard only once.
    <div
      className={notice === null ? undefined : "appbanner"}
      aria-live="polite"
      aria-atomic="true"
    >
      {notice !== null && (
        // `warning` and not `danger`: nothing is lost yet, and the write that
        // does fail says so in its own danger line.
        <Callout
          tone="warning"
          kind="standing"
          icon={notice.icon}
          title={t(notice.title)}
          actions={
            onRetry && <Button onClick={onRetry}>{t("common.retry")}</Button>
          }
        >
          {t(notice.body)}
        </Callout>
      )}
      {notice === null && restored && (
        <span className="sr-only">{t("connectivity.restored")}</span>
      )}
    </div>
  );
}
