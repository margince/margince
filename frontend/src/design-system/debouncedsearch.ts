/**
 * A search box's four honest states, on a debounce.
 *
 * Nothing typed, in flight, an answer, a failure — a picker over a set too
 * large to enumerate has to say which of those it is in, because the one thing
 * it must never do is show an empty list and let that read as "there are none".
 *
 * Shared because the list toolbar's company filter and the filter builder's
 * company value are the same question asked on two surfaces, and a second
 * spelling is one that could quietly stop debouncing, stop cancelling, or start
 * clearing the menu out from under a reader while the next answer is still
 * coming back.
 *
 * The MARKUP is deliberately not shared. One renders menu items inside an open
 * chip, the other a value column inside a clause row; folding those together
 * would mean a component with a mode flag, which is two components wearing one
 * name.
 */

import { useEffect, useState } from "react";

/** One result, already carrying the label a reader should see. */
export type SearchResult = Readonly<{ value: string; label: string }>;

/**
 * Long enough that typing a company name is one request rather than eight,
 * short enough that the list arrives while the reader is still looking at the
 * box.
 *
 * The same rhythm as the list search (`SEARCH_DEBOUNCE_MS` in
 * listqueryparams.ts). It is a sibling copy, not an import: that one belongs to
 * screen binding and this one to the design system. The number is the
 * contract, and the module is not.
 */
export const SEARCH_DEBOUNCE_MS = 250;

/**
 * `typed`, held back until it has stood still for SEARCH_DEBOUNCE_MS: as a query
 * key it is one request per pause, where the raw text is one per keystroke.
 */
export function useSettledValue<T>(typed: T, restMs = SEARCH_DEBOUNCE_MS): T {
  const [settled, setSettled] = useState(typed);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(typed), restMs);
    return () => clearTimeout(timer);
  }, [typed, restMs]);
  return settled;
}

export type DebouncedSearch<R extends SearchResult = SearchResult> = Readonly<{
  results: readonly R[];
  pending: boolean;
  failed: boolean;
}>;

// `to` is the ask this answers: the same query asked twice is two asks.
type Answer<R extends SearchResult> = Readonly<{
  to: object | null;
  results: readonly R[];
  failed: boolean;
}>;

const NO_ANSWER: Answer<never> = { to: null, results: [], failed: false };

/**
 * Runs `search` for `query` on a debounce, reporting which state the answer is
 * in.
 *
 * A query in flight KEEPS the previous results: clearing them would empty the
 * menu under the reader on every keystroke, and an empty menu is the one thing
 * that reads as a confident "no matches". `pending` is reported alongside them
 * so a caller can say a newer answer is coming rather than leave the older one
 * standing as the settled one.
 *
 * A FAILED query drops them, which is the opposite call made for the opposite
 * reason: there is no newer answer coming, so hits from a query no longer on
 * screen would sit under an error line contradicting them. The box going back
 * to empty drops them too, where they would be results for a query nobody can
 * see any more.
 *
 * An in-flight answer that arrives after the query moved on is discarded rather
 * than shown — otherwise a slow response for "acme" lands on top of the results
 * for "acme corp" and the reader picks from the wrong list.
 */
export function useDebouncedSearch<R extends SearchResult = SearchResult>(
  search: ((query: string) => Promise<readonly R[]>) | undefined,
  query: string,
): DebouncedSearch<R> {
  const [asked, setAsked] = useState({ search, query });
  const [answer, setAnswer] = useState<Answer<R>>(NO_ANSWER);
  if (asked.search !== search || asked.query !== query) {
    setAsked({ search, query });
  }
  if (search && !query && answer !== NO_ANSWER) {
    setAnswer(NO_ANSWER);
  }

  useEffect(() => {
    if (!asked.search || !asked.query) {
      return;
    }
    let cancelled = false;
    const run = asked.search;
    const timer = setTimeout(() => {
      run(asked.query)
        .then((results) => {
          if (!cancelled) {
            setAnswer({ to: asked, results, failed: false });
          }
        })
        .catch(() => {
          if (!cancelled) {
            setAnswer({ to: asked, results: [], failed: true });
          }
        });
    }, SEARCH_DEBOUNCE_MS);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [asked]);

  return {
    results: answer.results,
    pending: Boolean(search && query) && answer.to !== asked,
    failed: answer.failed,
  };
}
