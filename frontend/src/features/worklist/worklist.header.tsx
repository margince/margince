// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The head of the Worklist: what the day holds, whose day it is, and which cut
// of it is in view.
//
// `lib/worklistaddress.ts` holds which filters an address can name.

import {
  type ReactNode,
  type RefObject,
  useLayoutEffect,
  useRef,
  useState,
} from "react";
import { SegmentedControl } from "../../design-system/atoms";
import { FilterPills } from "../../design-system/filterpills";
import { useLocale, useT } from "../../i18n";
import { isLinkedOnlyFilter } from "../../lib/worklistaddress";
import {
  VIEW_PILLS,
  type ViewPill,
  type WorklistView,
} from "../../lib/worklistviews";
import { completenessText, loadedFigure } from "./worklist.completeness";
import { DrawerTypeBar, DrawerViewTabs } from "./worklist.drawerhead";
import { OwnerPicker } from "./worklist.manager";
import type {
  Worklist,
  WorklistFilter,
  WorklistItem,
  WorklistScope,
} from "./worklist.queries";
import { viewHeadline, WorklistViewPicker } from "./worklist.views";
import "./worklist.css";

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
      const columns = element.closest<HTMLElement>(".worklist-columns");
      // A sticky group heading stands under this head, whatever it wraps to.
      const lanes = element.closest(".worklist-lanes");
      columns?.style.setProperty(
        "--worklist-head",
        `${lanes?.getBoundingClientRect().height ?? 0}px`,
      );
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
  tools,
  embedded = false,
}: Readonly<{
  /** What acts on the whole list: Select, and a view's own way in. */
  tools?: ReactNode;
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
        <DrawerTypeBar {...props} {...handlers} tools={tools} />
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
      {tools}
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
