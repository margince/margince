// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The step the product already worked out, offered where the reader stands.

import { AppLink } from "../../design-system/applink";
import { Button } from "../../design-system/atoms";
import { faceClass } from "../../design-system/button";
import { ErrorLine } from "../../design-system/errorline";
import { SparksMark } from "../../design-system/sparksmark";
import { useT } from "../../i18n";
import { useCurrentMove } from "../../lib/currentmove";
import { opensElsewhere } from "../../lib/linkclick";
import { type Departure, fromHere } from "../../lib/navigatefrom";
import { parseHash } from "../../lib/router";
import { panelFor } from "../../lib/salesactions";
import { parseParams } from "../../lib/urlstate";
import { moveHref, moveLabel, moveOpensComposer } from "../../lib/worklistcopy";
import type { WorklistItem } from "./worklist.queries";
import { replyIsTheMove, taskConversation } from "./worklist.reply";

const MODEL_VERB = `btn ${faceClass("aiQuiet")}`;
const moveFace = (modelWrites: boolean) =>
  modelWrites ? MODEL_VERB : "btn btn-ghost";

// A message to answer whose record has no composer of its own: the reader
// answers it from the message itself.
function answeredInMail(
  item: WorklistItem,
  opensEmail: boolean,
): string | undefined {
  return item.move?.action === "draft_reply" &&
    opensEmail &&
    item.subject?.type !== "contact"
    ? (item.move.activity_id ?? undefined)
    : undefined;
}

/**
 * Whether the row draws its prepared step, and whether this reader may press
 * it. Absent where the row's own answer is that step already.
 */
export function moveState(
  item: WorklistItem,
  opensEmail: boolean,
): "ready" | "refused" | undefined {
  if (
    item.batch ||
    !panelFor(item) ||
    taskConversation(item) ||
    replyIsTheMove(item)
  ) {
    return undefined;
  }
  if (item.move?.task_id && item.move.blocker) return "refused";
  if (!answeredInMail(item, opensEmail) && !moveHref(item)) return undefined;
  return item.move?.blocked_reason === undefined ? "ready" : "refused";
}

/**
 * The prepared step as a control. The ✦ stands only where the press makes the
 * model write: the composer, which drafts on arrival, and the meeting brief.
 */
export function PreparedMove({
  item,
  onOpenEmail,
}: Readonly<{ item: WorklistItem; onOpenEmail?: (id: string) => void }>) {
  const t = useT();
  const check = useCurrentMove<
    { activityId: string } | { href: string; from: Departure }
  >((target) => {
    if ("activityId" in target) {
      onOpenEmail?.(target.activityId);
    } else {
      target.from.navigate(parseHash(target.href), parseParams(target.href));
    }
  });
  const state = moveState(item, onOpenEmail !== undefined);
  if (!state) return null;
  const message = answeredInMail(item, onOpenEmail !== undefined);
  const label = message ? t("worklist.verb.draft_reply") : moveLabel(item, t);
  if (state === "refused") {
    return (
      <Button
        action="writeEmail"
        reason={item.move?.blocked_reason ?? t("worklist.ask.task_unchecked")}
      >
        {label}
      </Button>
    );
  }
  if (message) {
    return (
      <>
        <Button
          action="writeEmail"
          pending={check.isPending}
          onClick={() =>
            check.mutate({
              receipt: item.move?.recommendation,
              operand: { activityId: message },
            })
          }
        >
          {label}
        </Button>
        <ErrorLine error={check.error} />
      </>
    );
  }
  const move = moveHref(item);
  if (!move) return null;
  const modelWrites =
    moveOpensComposer(item) || item.move?.action === "open_meeting_brief";
  return (
    <>
      <AppLink
        className={moveFace(modelWrites)}
        href={move}
        aria-busy={check.isPending}
        aria-disabled={check.isPending}
        onClick={(event) => {
          const receipt = item.move?.recommendation;
          if (!receipt || opensElsewhere(event)) return;
          event.preventDefault();
          if (check.isPending) return;
          check.mutate({ receipt, operand: { href: move, from: fromHere() } });
        }}
      >
        {modelWrites && <SparksMark />}
        {label}
      </AppLink>
      <ErrorLine error={check.error} />
    </>
  );
}
