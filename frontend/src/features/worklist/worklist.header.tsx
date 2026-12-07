// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The head of the Worklist: what the day holds, whose day it is, and which cut
// of it is in view.
//
// Its own file because it owns the LANE VOCABULARY as well as the markup —
// the cuts, the dial's name in the address, and the reading of an address that
// names a lane this build has not learnt. Those three and the strip that draws
// them are one thing: a lane the strip offers and the address cannot spell, or
// the reverse, is a link somebody pastes that opens the wrong day.

import { type RefObject, useLayoutEffect, useRef, useState } from "react";
import { SegmentedControl } from "../../design-system/atoms";
import { FilterPills } from "../../design-system/filterpills";
import { useLocale, useT } from "../../i18n";
import { WORKLIST_FILTER_PARAM } from "../../lib/worklistrouting";
import type { WorklistView } from "../../lib/worklistviews";
import { completenessText, loadedFigure } from "./worklist.completeness";
import { DrawerTypeBar, DrawerViewTabs } from "./worklist.drawerhead";
import { OwnerPicker } from "./worklist.manager";
import type {
  Worklist,
  WorklistFilter,
  WorklistItem,
  WorklistScope,
} from "./worklist.queries";
import {
  VIEW_PILLS,
  type ViewPill,
  viewHeadline,
  WorklistViewPicker,
} from "./worklist.views";
import "./worklist.css";

// The cuts through the queue, as one view draws them (`VIEW_PILLS`). The two
// old category values `decisions` and `system` stay addressable: a link naming
// one opens that view.
const FILTERS = [
  ...VIEW_PILLS.today,
  "decisions",
  "system",
] as const satisfies readonly WorklistFilter[];

// The narrowings that are reachable by ADDRESS but are not pills.
//
// Each is the destination of a count on another screen — Brief's urgent
// reading, its feed footer, its overnight notice — and each exists so that
// count and its link read ONE filter. None is a lane a reader picks:
// `urgent` is a level rather than a kind of work and already has a figure that
// sends them here, `except_decisions` is a complement that only means something
// on a screen already drawing its own decisions, and `changed_since_brief`
// describes a moment. Offered as pills they would be three cuts nobody asked
// for, so the row stays the eight kinds plus `all` and these arrive by link.
const LINKED_ONLY = [
  "prospecting",
  "urgent",
  "except_decisions",
  "changed_since_brief",
] as const satisfies readonly WorklistFilter[];

/** A narrowing that only a link can ask for. */
type LinkedOnlyFilter = (typeof LINKED_ONLY)[number];

/** Every filter this build can be addressed with — the pills and the links. */
const ADDRESSABLE: readonly WorklistFilter[] = [...FILTERS, ...LINKED_ONLY];

export {
  WORKLIST_VIEW_PARAM,
  worklistLaneHref,
} from "../../lib/worklistrouting";

export { WORKLIST_FILTER_PARAM };

/**
 * The lane the address asks for, or the default.
 *
 * An unknown value reads as `all` rather than as an error: the vocabulary grows
 * on the server, and a pasted link naming a lane this build has not learnt
 * should show the day rather than an empty screen or a crash.
 *
 * Read against ADDRESSABLE, not the pill row. A link-only narrowing checked
 * against the pills would fall through to `all` — the door would open the whole
 * queue while the count that sent the reader named a part of it, which is the
 * exact defect these two values were added to fix.
 */
export function worklistFilterFrom(
  params: ReadonlyMap<string, string>,
): WorklistFilter {
  const asked = params.get(WORKLIST_FILTER_PARAM);
  return ADDRESSABLE.find((value) => value === asked) ?? "all";
}

/**
 * Whether this narrowing arrived by link rather than off the pill row.
 *
 * A type guard, so the caption below can spell `worklist.filter.linked.<value>`
 * and have the compiler check that both link-only values have copy — the same
 * protection the pill row gets from FILTERS being `as const`.
 */
export function isLinkedOnlyFilter(
  filter: WorklistFilter,
): filter is LinkedOnlyFilter {
  return (LINKED_ONLY as readonly WorklistFilter[]).includes(filter);
}

/**
 * Whether this head stands in the LANES COLUMN beside the day, or across the
 * page above it. The stylesheet decides (worklist.css): the columns wrapper
 * is a grid where the page is wide enough for lanes beside rows, and it
 * dissolves on a phone. The head reads that decision off the wrapper's
 * computed display, so the cuts and the columns cannot disagree — a
 * breakpoint spelled again here in pixels could, and the head's own width
 * cannot tell a lanes column from a narrow page. The cuts are a list in the
 * column and a strip across the page. Nine rows of lanes over a phone's queue
 * would push the first row past the fold the phone rules keep it above.
 *
 * The head's own box is what the observer watches: it changes width when the
 * layout flips and stands still otherwise, and a wrapper that has dissolved
 * has no box to observe. Where the observer is unavailable (jsdom) the answer
 * is read once, for the render that just happened, and a head outside the
 * columns reads as across the page.
 */
function useLanesColumn(): [RefObject<HTMLDivElement | null>, boolean] {
  const head = useRef<HTMLDivElement>(null);
  const [inColumn, setInColumn] = useState(false);
  useLayoutEffect(() => {
    const element = head.current;
    if (!element) {
      return;
    }
    const measure = () => {
      const columns = element.closest(".worklist-columns");
      setInColumn(
        columns !== null && getComputedStyle(columns).display === "grid",
      );
    };
    measure();
    if (typeof ResizeObserver === "undefined") {
      return;
    }
    const observer = new ResizeObserver(measure);
    observer.observe(element);
    return () => observer.disconnect();
  }, []);
  return [head, inColumn];
}

/**
 * The day's own head: the sentence, the dials over it, the cuts under it.
 *
 * Three tiers, and the order is what each one is ABOUT: what the whole day
 * holds, then whose day and how wide, then which slice of it is on screen.
 */
export function WorklistHeader({
  day,
  loaded,
  scope,
  view,
  filter,
  onScope,
  onView,
  onFilter,
  owner,
  onOwner,
  embedded = false,
}: Readonly<{
  day: Worklist;
  // The cards on screen, which grow as the reader pages.
  loaded: readonly WorklistItem[];
  scope: WorklistScope;
  view: WorklistView;
  onView: (next: WorklistView) => void;
  filter: WorklistFilter;
  owner: string;
  onScope: (next: WorklistScope) => void;
  onFilter: (next: WorklistFilter) => void;
  onOwner: (next: string) => void;
  // Home's drawer draws its own head (worklist.drawerhead.tsx).
  embedded?: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const scopes = day.scope_options;
  const completeness = completenessText(day, filter, t, locale, loaded, view);
  const pills: readonly ViewPill[] = VIEW_PILLS[view];
  const [head, inColumn] = useLanesColumn();
  if (embedded) {
    const props = { day, loaded, scope, view, filter, owner };
    const handlers = { onScope, onView, onFilter, onOwner };
    return (
      <div className="worklist-drawerhead" ref={head}>
        <DrawerViewTabs {...props} {...handlers} />
        <DrawerTypeBar {...props} {...handlers} />
        <UnassignedHint scope={scope} owner={owner} />
        <CutCaptions
          filter={filter}
          onFilter={onFilter}
          completeness={completeness}
        />
      </div>
    );
  }
  const dials = (
    <div className="worklist-header-dials">
      {/* Drawn only when there is a choice: a rep who can see only their
        own work is never offered a switch that would refuse when
        pressed. */}
      {scopes.length > 1 && (
        <SegmentedControl
          options={scopes}
          value={scope}
          onChange={onScope}
          label={t("worklist.scope.label")}
          labels={{
            mine: t("worklist.scope.mine"),
            unassigned: t("worklist.scope.unassigned"),
            team: t("worklist.scope.team"),
            all: t("worklist.scope.all"),
          }}
        />
      )}
      {/* Whose queue. Offered on the same tier the server admits a named
          owner on — `team` in the options means this reader reaches past
          themselves — so the control and the refusal cannot disagree. The
          scope switch stays beside it: pressing a scope clears the owner, so
          the request never carries both. */}
      {scopes.includes("team") && (
        <OwnerPicker owner={owner} onOwner={onOwner} scope={scope} />
      )}
    </div>
  );
  return (
    // The stack the lanes column takes is keyed on this class rather than on a
    // width: `useLanesColumn` reads the wrapper's own computed display, which
    // is what decides it, and a breakpoint spelled again in the stylesheet was
    // a second answer that disagreed with this one in the queue drawer.
    <div
      className={
        inColumn ? "worklist-header worklist-header-column" : "worklist-header"
      }
      ref={head}
    >
      {/* The facts line and the dials on one line: what the day holds, and
          whose day. A dial belongs beside the sentence it changes rather than
          under it, where it read as a control over the pills below. */}
      <div className="worklist-header-line">
        {/* The view's own headline, counted by the server over the whole view.
            Only a floor moves as rows load, so it never reads below them. */}
        <p className="t-h3 worklist-lead">
          {viewHeadline(day, view, locale, loaded)}
        </p>
        {/* BOTH scope controls at the trailing end of the header's own line, in
            one group so they share the sentence's line rather than each
            claiming a row of the page. The owner picker was full width under
            the sentence, where a control as wide as the page read as a switch
            over the pills below it rather than as a dial on the day above. */}
        {dials}
      </div>
      <UnassignedHint scope={scope} owner={owner} />
      {/* The cuts, and the sentence about what they left out, as one block: the
          caption qualifies the pills, so it sits a step under them rather than
          at the header's own interval, where it read as a third control in the
          strip. */}
      <div className="worklist-header-cuts">
        <WorklistViewPicker
          day={day}
          loaded={loaded}
          view={view}
          onView={onView}
        />
        {pills.length > 0 && (
          <FilterPills
            pills={pills.map((value) => ({
              value,
              label: t(`worklist.filter.${value}` as const),
              ...loadedFigure(day, value, loaded, view),
            }))}
            value={filter}
            onChange={onFilter}
            label={t("worklist.filter.label")}
            layout={inColumn ? "list" : "row"}
          />
        )}
        <CutCaptions
          filter={filter}
          onFilter={onFilter}
          completeness={completeness}
        />
      </div>
    </div>
  );
}

// Work nobody owns yet is a pile to take from, which the bare scope name does
// not say.
function UnassignedHint({
  scope,
  owner,
}: Readonly<{ scope: WorklistScope; owner: string }>) {
  const t = useT();
  if (scope !== "unassigned" || owner !== "") return null;
  return (
    <p className="worklist-completeness">
      {t("worklist.scope.unassignedHint")}
    </p>
  );
}

// The sentences that qualify the cuts: a narrowing that came by link, and what
// the page is not showing.
function CutCaptions({
  filter,
  onFilter,
  completeness,
}: Readonly<{
  filter: WorklistFilter;
  onFilter: (next: WorklistFilter) => void;
  completeness: string | null;
}>) {
  const t = useT();
  return (
    <>
      {/* A narrowing that came by LINK names itself, because no pill is
            pressed to name it. Without this the reader arrives from Brief at a
            short queue with the whole row unselected and nothing saying why —
            which reads as a broken page rather than a narrowed one. The way
            back out is the same control, so the sentence carries it. */}
      {isLinkedOnlyFilter(filter) && (
        <p className="worklist-completeness">
          {t(`worklist.filter.linked.${filter}` as const)}{" "}
          <button
            type="button"
            className="link-button"
            onClick={() => onFilter("all")}
          >
            {t("worklist.filter.linked.clear")}
          </button>
        </p>
      )}
      {/* What the page is not showing. Drawn only when there is a difference
            to report: on a day the queue carries whole, "12 of 12" is noise. */}
      {completeness !== null && (
        <p className="worklist-completeness">{completeness}</p>
      )}
    </>
  );
}
