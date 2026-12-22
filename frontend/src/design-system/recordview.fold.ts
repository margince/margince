// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId, useLayoutEffect, useState } from "react";
import { useHash, useLiveHash } from "../lib/router";
import { foldLeftAt, keepFoldAt, useHistoryEntryId } from "../lib/scrollmemory";
import { usePhoneViewport } from "../lib/viewport";

const FOLDING_PARTS = ["pulse", "meta", "badges", "aside"] as const;
export type FoldingPartName = (typeof FOLDING_PARTS)[number];

export type HeadFold = Readonly<{
  foldable: boolean;
  folded: boolean;
  toggle: () => void;
  idOf: (part: FoldingPartName) => string;
  /** The ids of the parts this record draws, for the chevron's `aria-controls`. */
  controls: string;
}>;

/** Whether a part has content: one with none draws nothing, so the chevron must not name it. */
export const draws = (content: ReactNode) => Boolean(content);

// Not `useFold`: it moves the height over time, and the tab strip reads its
// place in the commit that changes the tab.
export function useHeadFold(
  identity: string,
  pastOverview: boolean,
  parts: Readonly<Record<FoldingPartName, ReactNode>>,
): HeadFold {
  const phone = usePhoneViewport();
  const headId = useId();
  const { opened, toggle } = useHeadOpened(identity, pastOverview);
  const idOf = (part: FoldingPartName) => `${headId}-${part}`;
  const drawn = FOLDING_PARTS.filter((part) => draws(parts[part]));
  const foldable = phone && pastOverview && drawn.length > 0;
  return {
    foldable,
    folded: foldable && !opened,
    toggle,
    idOf,
    controls: drawn.map(idOf).join(" "),
  };
}

// Set during render, not in an effect: the tab strip and the scroll restore
// measure the commit that shows the tab.
function useHeadOpened(identity: string, pastOverview: boolean) {
  const place = useHeadPlace(identity, pastOverview);
  const [head, setHead] = useState(() => ({
    identity,
    place,
    opened: leftOpen(place) ?? false,
  }));
  if (head.identity !== identity || (place !== null && head.place !== place)) {
    const inherited = head.identity === identity && head.opened;
    setHead({ identity, place, opened: leftOpen(place) ?? inherited });
  }
  useLayoutEffect(() => {
    if (head.place !== null) {
      keepFoldAt(head.place, head.opened);
    }
  }, [head]);
  return {
    opened: head.opened,
    toggle: () => setHead({ ...head, opened: !head.opened }),
  };
}

const leftOpen = (place: string | null) =>
  place === null ? undefined : foldLeftAt(place);

// Null where there is no fold to remember: on Overview, and on a page held on
// screen after the browser has moved to an entry that is not its own.
function useHeadPlace(identity: string, pastOverview: boolean): string | null {
  const entry = useHistoryEntryId();
  const onItsEntry = useHash() === useLiveHash();
  // The record too, since a page can show the last record while the next loads.
  return pastOverview && onItsEntry ? `${entry}:${identity}` : null;
}
