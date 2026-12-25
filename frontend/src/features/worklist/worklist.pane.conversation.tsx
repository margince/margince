// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { useId } from "react";
import { Button } from "../../design-system/atoms";
import { ThreadState } from "../../design-system/emaildetail";
import {
  emailDetailKey,
  readEmailPresentation,
} from "../../design-system/emailmessage";
import { Eyebrow } from "../../design-system/eyebrow";
import { formatActivityWhen } from "../../format/activitywhen";
import { useLocale, useT } from "../../i18n";
import { useSourceOpener } from "../../lib/opensource";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import "./worklist.why.css";

/**
 * The messages behind a row, read through the email drawer's own thread
 * view. The newest message is open; older ones fold to one line each.
 */
export function ConversationPanel({
  activityId,
}: Readonly<{ activityId: string }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const viewerUserId = useViewerId();
  const openerFor = useSourceOpener();
  const reader = useId();
  const headingId = useId();
  // A message's content is an authorization result, so it is asked for on every
  // open, never kept, and never drawn from what another surface read.
  const read = useQuery({
    queryKey: [...emailDetailKey(activityId), reader],
    queryFn: () => readEmailPresentation(activityId),
    staleTime: 0,
    gcTime: 0,
  });
  // A withheld message opens nothing: the drawer would only repeat that.
  const open = openerFor({
    id: activityId,
    kind: "email",
    contentState: read.data?.access.content_state,
  });
  return (
    <section className="worklist-thread" aria-labelledby={headingId}>
      <div className="worklist-thread-head">
        <Eyebrow as="h3" size="xsmall" id={headingId}>
          {t("worklist.pane.conversation")}
        </Eyebrow>
        {open && (
          <Button variant="link" onClick={open}>
            {t("worklist.pane.openEmail")}
          </Button>
        )}
      </div>
      <ThreadState
        read={read}
        formatWhen={(at, precision) =>
          formatActivityWhen(at, precision, locale, zone)
        }
        viewerUserId={viewerUserId}
      />
    </section>
  );
}
