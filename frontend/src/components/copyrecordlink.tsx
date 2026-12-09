// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useEffect, useEffectEvent } from "react";
import { Button } from "../../design-system/button";
import { useClipboardCopy } from "../../design-system/clipboardcopy";
import { useOwnToast, useToast } from "../../design-system/toast";
import { useT } from "../../i18n";
import { appHref } from "../../lib/recordaddress";
import { type Route, routeHash } from "../../lib/router";

type RefusalSlot = ReturnType<typeof useOwnToast>;

// A record's shareable link, as a menu row. The address bar names a record by
// its fragment alone; this copies the link a chat preview can read.
//
// The menu closes on the press, so both answers go to a toast, and a refusal
// stays until it is read. One refusal at a time: a new press withdraws it. A
// surface whose rows remount, such as a board, passes its own slot.
export function CopyRecordLink({
  route,
  refusal,
}: Readonly<{ route: Route; refusal?: RefusalSlot }>) {
  const t = useT();
  const toast = useToast();
  const ownRefusal = useOwnToast();
  const slot = refusal ?? ownRefusal;
  const link = `${globalThis.location.origin}${appHref(routeHash(route))}`;
  const clipboard = useClipboardCopy(
    link,
    {
      copy: t("record.copyLink"),
      copied: t("record.linkCopied"),
      remedy: t("record.copyLinkFailed"),
    },
    () => toast.show(t("record.linkCopied")),
  );
  const failed = clipboard.notice !== null;
  const refuse = useEffectEvent(() =>
    slot.show(t("record.copyLinkFailed"), { tone: "danger", sticky: true }),
  );
  useEffect(() => {
    if (failed) {
      refuse();
    }
  }, [failed]);
  return (
    <Button
      action="copyLink"
      onClick={() => {
        slot.withdraw();
        clipboard.copy();
      }}
    >
      {t("record.copyLink")}
    </Button>
  );
}
