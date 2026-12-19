// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { useEffect, useEffectEvent, useRef, useState } from "react";
import { Button, EmptyState, Kbd } from "../../design-system/atoms";
import { CellStack } from "../../design-system/cellstack";
import { ThreadState } from "../../design-system/emaildetail";
import {
  emailDetailKey,
  readEmailPresentation,
} from "../../design-system/emailmessage";
import { Heading } from "../../design-system/heading";
import {
  type ActivityWhenFormatter,
  formatActivityWhen,
} from "../../format/activitywhen";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import type { HeldThread } from "./held-threads";
import { ArrivedAt, ThreadParticipants, WhyCell } from "./held-threads.cells";
import type { HeldDecide } from "./held-threads.decide";
import { StandInCaption } from "./held-threads.standin";

/**
 * The held list one thread at a time: the mail itself, and the two answers.
 * S shares, K keeps private and the right arrow skips. A backlog of a
 * hundred threads is then a hundred key presses, not a hundred drawers.
 *
 * A decided thread leaves at once, before the list's refresh comes back, so
 * the next one is on screen while the server is still writing.
 */
export function HeldReview({
  rows,
  decide,
  loading,
  failed,
  stale,
  onLoadMore,
  onClose,
}: Readonly<{
  rows: readonly HeldThread[];
  decide: HeldDecide;
  loading: boolean;
  /** The last read of the list failed: more is loaded only on the reader's press. */
  failed: boolean;
  /** The rows belong to the previous search, so no answer may act on them. */
  stale: boolean;
  onLoadMore?: () => void;
  onClose: () => void;
}>) {
  const root = useRef<HTMLDivElement>(null);
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const [passed, setPassed] = useState<ReadonlySet<string>>(new Set());
  const [sorted, setSorted] = useState(0);
  const waiting = rows.filter((row) => !passed.has(row.thread_key));
  const current = waiting.at(0);
  const pass = (row: HeldThread) =>
    setPassed((before) => new Set(before).add(row.thread_key));
  const answer = async (share: boolean) => {
    if (!current || stale) {
      return;
    }
    pass(current);
    const decided = await decide.run([current], share);
    if (decided.has(current.thread_key)) {
      setSorted((count) => count + 1);
      return;
    }
    // Not decided: the thread comes back to the front of the queue.
    setPassed((before) => {
      const after = new Set(before);
      after.delete(current.thread_key);
      return after;
    });
  };
  const onKey = useEffectEvent((event: KeyboardEvent) => {
    if (keyBelongsElsewhere(event, root.current)) {
      return;
    }
    const key = event.key.toLowerCase();
    if (key === "s" || key === "k") {
      event.preventDefault();
      void answer(key === "s");
    } else if (event.key === "ArrowRight" && current) {
      event.preventDefault();
      pass(current);
    }
  });
  useEffect(() => {
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);
  const needsMore =
    waiting.length < 3 && onLoadMore !== undefined && !loading && !failed;
  useEffect(() => {
    if (needsMore) {
      onLoadMore?.();
    }
  }, [needsMore, onLoadMore]);

  const back = (
    <Button variant="link" onClick={onClose}>
      {t("heldThreads.reviewBack")}
    </Button>
  );
  return (
    <div className="form-stack" ref={root}>
      <div className="held-review-head">
        {back}
        <span className="t-caption" aria-live="polite">
          {plural("heldThreads.reviewSorted", sorted, {
            count: formatNumber(sorted, locale),
          })}
        </span>
      </div>
      {current ? (
        <>
          <ReviewedThread row={current} />
          <UpNext rows={waiting.slice(1, 3)} />
          <div className="held-review-actions">
            <Button variant="ghost" onClick={() => pass(current)}>
              {t("heldThreads.skip")}
            </Button>
            <Button onClick={() => void answer(false)}>
              {t("heldThreads.keep")}
            </Button>
            <Button variant="primary" onClick={() => void answer(true)}>
              {t("heldThreads.share")}
            </Button>
          </div>
          <p className="t-caption held-review-keys">
            <Kbd>S</Kbd> {t("heldThreads.keyShare")} · <Kbd>K</Kbd>{" "}
            {t("heldThreads.keyKeep")} · <Kbd>→</Kbd> {t("heldThreads.keySkip")}
          </p>
        </>
      ) : (
        <EmptyState action={back}>
          {loading || decide.running !== null
            ? t("common.loading")
            : t("heldThreads.reviewDone")}
        </EmptyState>
      )}
    </div>
  );
}

// The thread under review, read as the mail drawer reads it: on every showing
// and kept nowhere. What the reader may see is the server's answer.
function ReviewedThread({ row }: Readonly<{ row: HeldThread }>) {
  const zone = useViewerZone();
  const { locale } = useLocale();
  const viewerUserId = useViewerId();
  const activityId = row.activity_id ?? "";
  const read = useQuery({
    queryKey: [...emailDetailKey(activityId), "held-review"],
    enabled: activityId !== "",
    staleTime: 0,
    gcTime: 0,
    queryFn: () => readEmailPresentation(activityId),
  });
  const formatWhen: ActivityWhenFormatter = (at, precision) =>
    formatActivityWhen(at, precision, locale, zone);
  return (
    <article className="held-review-mail">
      <CellStack>
        <Heading size="small">{row.subject}</Heading>
        <ThreadParticipants row={row} />
        <StandInCaption row={row} />
        <span className="held-review-facts">
          <WhyCell row={row} />
          <span className="t-caption">
            <ArrivedAt row={row} />
          </span>
        </span>
      </CellStack>
      <ThreadState
        read={read}
        formatWhen={formatWhen}
        viewerUserId={viewerUserId}
      />
    </article>
  );
}

function UpNext({ rows }: Readonly<{ rows: readonly HeldThread[] }>) {
  const t = useT();
  if (rows.length === 0) {
    return null;
  }
  return (
    <section className="held-review-next" aria-label={t("heldThreads.upNext")}>
      <Heading size="xsmall">{t("heldThreads.upNext")}</Heading>
      {rows.map((row) => (
        <div key={row.thread_key} className="held-review-next-row">
          <span className="held-review-next-subject">{row.subject}</span>
          <span className="t-caption">
            <ArrivedAt row={row} />
          </span>
        </div>
      ))}
    </section>
  );
}

// A held or chorded key answers no thread. Neither does a key typed into a field
// or into a modal opened over the review, such as a file preview.
function keyBelongsElsewhere(
  event: KeyboardEvent,
  review: Element | null,
): boolean {
  if (
    event.defaultPrevented ||
    event.repeat ||
    event.metaKey ||
    event.ctrlKey
  ) {
    return true;
  }
  const target = event.target;
  if (!(target instanceof Element)) {
    return false;
  }
  const modal = "[aria-modal='true']";
  const opened = target.closest(modal);
  return (
    target.closest("input, textarea, select, [contenteditable]") !== null ||
    (opened !== null && opened !== review?.closest(modal))
  );
}
