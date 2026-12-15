// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useEffect, useRef } from "react";
import type { components } from "../../api/schema";
import { AppLink } from "../../design-system/applink";
import { Button } from "../../design-system/atoms";
import { useLocale, useT } from "../../i18n";
import { approvalHref } from "../../lib/approvalhref";
import { itemTitle } from "../../lib/worklistcopy";
import { usePutDown } from "../../lib/worklistputdown";

type WorklistItem = components["schemas"]["WorklistItem"];

/** Dismiss is the Worklist's "not mine": it leaves this list and no other. */
const DISMISS = "not_mine";

/**
 * The five things a piece of Other work can do, drawn once for its Home row and
 * for the queue drawer's panel. Open and Review leave the item where it is.
 * One opens the item, the other opens the decision. Done, Snooze and Dismiss
 * are the Worklist's own write (usePutDown). Both places share its
 * one-write-at-a-time lock, its refusal texts, its receipts with Undo and its
 * Done for each source. The write takes the item off Home's cached read.
 *
 * A reply or a meeting outcome has its own verbs in the Worklist. It gets Open,
 * which opens the item's detail, where the seller does it today.
 */
export function useOtherVerbs(
  item: WorklistItem,
  onOpen: (item: WorklistItem) => void,
  onHold?: (item: WorklistItem, held: boolean) => void,
  /** The drawer's panel: its main verb is filled and carries this class. A row's is outlined. */
  className?: string,
  /** The task's own view already has Done and Snooze, so only Dismiss is left to offer. */
  onlyDismiss?: boolean,
): Readonly<{ action: ReactNode; aside: ReactNode }> {
  const t = useT();
  const { locale } = useLocale();
  const write = usePutDown(item);
  const title = itemTitle(item, t, locale);
  const { offered, put, writing } = write;
  const busy = writing !== undefined;
  // Released when the write answers, so only its flip to idle counts.
  const latest = useRef({ item, onHold });
  useEffect(() => {
    latest.current = { item, onHold };
  });
  useEffect(() => {
    if (!busy) latest.current.onHold?.(latest.current.item, false);
  }, [busy]);
  const press = (...args: Parameters<typeof put>) => {
    onHold?.(item, true);
    put(...args);
  };
  const named = (verb: string) => t("home.row.verbFor", { verb, title });
  const decides = item.source === "approval" && item.actions.includes("decide");
  const completes = item.source === "task" && offered.includes("handled");
  const face = className ? "primary" : "ghost";
  const main = className ? `btn btn-primary ${className}` : "btn btn-ghost";
  const action = decides ? (
    <AppLink
      className={main}
      href={approvalHref(item.id)}
      aria-label={named(t("home.other.review"))}
    >
      {t("home.other.review")}
    </AppLink>
  ) : completes ? (
    <Button
      variant={face}
      className={className}
      pending={writing?.disposition === "handled"}
      aria-label={named(t("home.other.done"))}
      onClick={() => press("handled")}
    >
      {t("home.other.done")}
    </Button>
  ) : (
    <Button
      variant={face}
      className={className}
      aria-label={named(t("home.other.open"))}
      onClick={() => onOpen(item)}
    >
      {t("home.other.open")}
    </Button>
  );
  const aside = (
    <>
      {!onlyDismiss && offered.includes("snooze") && (
        <button
          type="button"
          className="link-button"
          disabled={busy}
          aria-label={named(t("home.other.snooze"))}
          onClick={() => press("snooze")}
        >
          {t("home.other.snooze")}
        </button>
      )}
      {offered.includes(DISMISS) && (
        <button
          type="button"
          className="link-button"
          disabled={busy}
          aria-label={named(t("home.other.dismiss"))}
          onClick={() => press(DISMISS)}
        >
          {t("home.other.dismiss")}
        </button>
      )}
    </>
  );
  return { action, aside };
}
