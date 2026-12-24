import {
  useCallback,
  useEffect,
  useEffectEvent,
  useMemo,
  useState,
} from "react";
import { routeHash } from "./router";
import { settingsHref } from "./settingsrouting";
import {
  currentParams,
  replaceDial,
  type UrlParams,
  useUrlParams,
} from "./urlstate";

/**
 * The address of ONE rights case, and the state that keeps a card's open row
 * and the URL bar saying the same thing.
 *
 * The worklist has named subject requests on their statutory clock since the
 * lane shipped, and its row links here — to the queue, not to the case. An
 * officer following it landed on a page of twenty rows with nothing saying
 * which one they had been sent to read, and the row they wanted was as likely
 * to be below the fold as on screen. Naming the case in the address is what
 * closes that gap.
 *
 * `case` rather than `dsr`: the address is read by whoever follows the link,
 * and the queue calls these cases in every sentence it draws.
 */
export const CASE_PARAM = "case";
export const NOTICE_CASE_PARAM = "notice_case";

/**
 * How far the queue chases a linked case before saying it is not here.
 *
 * Twenty rows a page, so this reaches two hundred — past every queue this
 * product has seen, and short of the unbounded walk an id naming no case would
 * otherwise start.
 */
const MAX_PAGES_CHASED = 10;

/** The address of the privacy queue with one case named. */
export function caseHref(id: string): string {
  return `${routeHash(settingsHref("privacy", "requests"))}?${CASE_PARAM}=${encodeURIComponent(id)}`;
}

/** The case the address names, or nothing. */
export function caseInParams(params: UrlParams): string | undefined {
  return params.get(CASE_PARAM);
}

/**
 * What the queue knows about the case it was sent to open.
 *
 * `absent` is the state worth the trouble. The list pages twenty at a time and
 * the linked case may be on none of the pages loaded so far, so a card that
 * merely seeded its expansion would leave the reader on an ordinary queue with
 * no sign their link had named anything — the exact hand-off the address was
 * added to remove. The card says so instead, and keeps saying it until more
 * pages arrive or the reader opens another row.
 */
export type LinkedCase =
  | { readonly kind: "none" }
  | { readonly kind: "loading"; readonly id: string }
  | { readonly kind: "shown"; readonly id: string }
  | { readonly kind: "absent"; readonly id: string };

type Chase = Readonly<{
  id: string | null;
  missing: boolean;
  lastLoaded: string | undefined;
  /** Pages asked for on this case's behalf, the one being asked for included. */
  pages: number;
}>;

function chasing(chase: Chase): boolean {
  return chase.missing && chase.pages <= MAX_PAGES_CHASED;
}

/**
 * The open row, and the address, as one value.
 *
 * The reader can arrive with a case named, open a different one, close it, or
 * page further into the queue until the named one loads. Every one of those
 * moves has to leave the URL describing what is on screen, or the link the
 * officer copies out is not the case they are looking at.
 *
 * Opening a row replaces the history entry rather than pushing one, as
 * lib/urlstate.ts does for every other dial. A reader who opened four cases in
 * a row still has one Back out of the queue.
 */
export function useLinkedCase(
  loadedIds: readonly string[],
  moreToLoad: boolean,
  loadMore?: () => void,
): {
  readonly expandedId: string | null;
  readonly linked: LinkedCase;
  readonly toggle: (id: string) => void;
} {
  const [params] = useUrlParams();
  // THE ADDRESS IS THE STATE, and there is deliberately no second copy of it
  // beside this. An open row mirrored into `useState` is a value that can
  // disagree with the URL bar — the reader closes a row and the link they copy
  // out still names it, or they follow a second link and the first row stays
  // open — and every one of those is invisible until somebody pastes the
  // address to a colleague. Writing the dial and reading it back is what makes
  // those states unrepresentable rather than merely tested for.
  const expandedId = caseInParams(params) ?? null;

  const loaded = useMemo(() => new Set(loadedIds), [loadedIds]);
  const missing = expandedId !== null && !loaded.has(expandedId) && moreToLoad;
  // One pull per page: a page landing moves the last row, and a read that ends,
  // refused included, turns `missing` back on. The count belongs to its case.
  const lastLoaded = loadedIds.at(-1);
  const [chase, setChase] = useState<Chase>({
    id: null,
    missing: false,
    lastLoaded: undefined,
    pages: 0,
  });
  if (
    chase.id !== expandedId ||
    chase.missing !== missing ||
    chase.lastLoaded !== lastLoaded
  ) {
    const pulled = chase.id === expandedId ? chase.pages : 0;
    setChase({
      id: expandedId,
      missing,
      lastLoaded,
      pages: missing ? pulled + 1 : pulled,
    });
  }

  const linked: LinkedCase = !expandedId
    ? { kind: "none" }
    : loaded.has(expandedId)
      ? { kind: "shown", id: expandedId }
      : chasing(chase)
        ? { kind: "loading", id: expandedId }
        : { kind: "absent", id: expandedId };

  // FETCH FORWARD until the case arrives, rather than telling the reader to
  // press Load more. The queue pages twenty at a time and the linked case can
  // be on any of them, so a notice saying "further down" would hand the work
  // back to the officer we sent the link to — and the row they were sent to
  // read is the only reason they are on this screen.
  //
  // BOUNDED, because an id naming no case at all would otherwise pull the whole
  // queue one page at a time looking for it. After the bound the reader is told
  // the case is not here, which is the honest answer and the one they can act
  // on. The counter resets when the address names a different case.
  const pull = useEffectEvent(() => loadMore?.());
  useEffect(() => {
    if (chasing(chase)) {
      pull();
    }
  }, [chase]);

  // Read outside the render rather than from the snapshot above. Two toggles
  // in one handler would both build on a stale copy, and the second would
  // discard the first. lib/urlstate.ts says the same about every dial.
  const toggle = useCallback((id: string) => {
    replaceDial(
      CASE_PARAM,
      caseInParams(currentParams()) === id ? undefined : id,
    );
  }, []);

  return { expandedId, linked, toggle };
}
