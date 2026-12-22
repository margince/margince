// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The strip that chooses which body of a record is open.
//
// A record's tabs are not a segmented control. A segmented control offers a
// SETTING — two or three equal alternatives, one of which is on — and draws
// itself as a pill so it reads as one control. A record has eight bodies of
// unequal size, several of them counted, and the strip that chooses between
// them is a place a reader navigates rather than a switch they flip. Drawn as
// a pill it became a row of buttons wide enough to push the page's own content
// below the fold; drawn as a rule with the current one underlined it is the
// same shape every record tool uses, and the reader already knows it.
//
// Its own component rather than a variant of SegmentedControl: the two share
// their props and nothing else, and folding this in as a `variant` would put
// two unrelated layouts behind one name for the sake of one shared signature.

import { ChevronDown } from "lucide-react";
import { type ReactNode, useEffect, useRef } from "react";
import { useT } from "../i18n";
import { offsetShowingStrip, stripPlace } from "../lib/reveal";
import {
  dropKeptPlace,
  keepPlaceOnNextMove,
  seekScrollTop,
} from "../lib/scrollmemory";
import { Button, OptionCount } from "./atoms";
import { OverflowMenu } from "./overflowmenu";
import { useFocusKeptOnFold, useFoldedTabs } from "./recordtabs.fold";
import {
  type ClippedEdges,
  clippedClass,
  useClippedEdges,
} from "./scrollregion";
import "./recordtabs.css";

// What every strip carries, whatever it chooses between.
type RecordTabsCommon<Option extends string> = Readonly<{
  value: Option;
  labels: Record<Option, string>;
  // How much is behind each tab. Partial and per-option on purpose: a tab
  // whose count is absent draws none, which is what a body that is not a list
  // of things (the brief, a form) needs — and it is NOT the same as a zero. A
  // zero is a fact about the account and prints; a missing count is a fact
  // about the section and does not.
  //
  // Inside the tab, so the figure joins its accessible name and a screen
  // reader announces "Contacts 10" rather than leaving it to a sighted reader
  // alone.
  counts?: Partial<Record<Option, number>>;
  // Tabs whose count is a floor, drawn "25+": the read stopped at a bound.
  floors?: Partial<Record<Option, boolean>>;
  // What a tab's count counts, where the tab's name does not say it.
  countLabels?: Partial<Record<Option, string>>;
  // Something waits behind this tab that nobody has taken up — a lookup never
  // run, an answer never read. A dot rather than a figure, because the thing
  // waiting has no count: it is a state, and the surface behind the tab says it
  // in words. `aria-hidden`, and never the only carrier of the fact: a mark is
  // what a screen reader cannot read and a colour-blind reader may not see.
  marks?: Partial<Record<Option, boolean>>;
  // What this strip chooses BETWEEN, for a reader who meets the tabs without
  // the record around them.
  label?: string;
  // What sits at the row's far end, outside the strip: the control that opens
  // the record's details column. It rides the tab row because it chooses what
  // stands BESIDE the body the tabs choose, and a control for the page's
  // columns belongs in the page, not among the record's verbs.
  trailing?: ReactNode;
  // Where the tabs stand in their row. A record's strip starts at the column
  // edge; a page that names its sections under a centred title centres them.
  align?: "start" | "center";
}>;

// A record read in more than one body: each tab is a button, and the strip has
// somewhere to route the press.
type RecordTabsChoice<Option extends string> = Readonly<{
  options: readonly Option[];
  onChange: (next: Option) => void;
  // A record's tabs: a press keeps the reader's offset in the page pane, or
  // raises it just enough to show the strip. Elsewhere a new tab opens at top.
  keepPlace?: boolean;
}>;

// A record read in ONE body: the lone tab names the page the reader is already
// on, so it is drawn as a LABEL and there is nothing to press. It takes no
// handler because it would never fire one, and a button that routes nowhere is
// a dead control rather than a harmless one.
//
// The shape is bought with a one-element tuple: a strip built from a list whose
// length is decided at runtime is the choice shape and carries its handler,
// even on the day the list holds one entry.
type RecordTabsLone<Option extends string> = Readonly<{
  options: readonly [Option];
  onChange?: never;
  keepPlace?: never;
}>;

/**
 * RecordTabs is one row of tabs, with the current one marked.
 *
 * The strip draws no rule of its own; the page that places it decides whether
 * a hairline runs under it, and how far.
 *
 * A strip with a single body draws that body as a label rather than a button:
 * it still wears the tab's box and the current tab's underline, so the row
 * reads the same on a record with one body as on a record with eight, and the
 * control at its far end stands where a reader has learned to find it.
 */
export function RecordTabs<Option extends string>({
  options,
  value,
  onChange,
  labels,
  counts,
  floors,
  countLabels,
  marks,
  label,
  trailing,
  keepPlace,
  align = "start",
}: RecordTabsCommon<Option> &
  (RecordTabsChoice<Option> | RecordTabsLone<Option>)) {
  const t = useT();
  const stripRef = useRef<HTMLFieldSetElement>(null);
  const edges = useClippedEdges(stripRef);
  // A lone body has nothing to fold, and a strip without a handler has nowhere
  // to send a folded tab.
  const { folded, least } = useFoldedTabs(
    stripRef,
    onChange ? options : [],
    value,
  );
  const keepFocus = useFocusKeptOnFold(stripRef, folded, value);
  const rowRef = useRef<HTMLDivElement>(null);
  const pressed = useRef<{
    option: Option;
    place: { pane: HTMLElement; below: number };
  } | null>(null);
  const valueShown = useRef(value);
  // After the commit, not at the press. The new tab can change what stands
  // above the strip, and its body can be too short for the offset.
  useEffect(() => {
    // Only a change of tab spends the press. A press can land before this
    // effect's first run, which must leave it for the run after.
    if (valueShown.current === value) return;
    valueShown.current = value;
    const press = pressed.current;
    pressed.current = null;
    const strip = rowRef.current;
    if (press?.option !== value || !strip) return;
    const { pane, below } = press.place;
    const offset = measuredUnstuck(strip, pane, () =>
      offsetShowingStrip(pane, strip, below),
    );
    return seekScrollTop(pane, offset);
  }, [value]);
  const choose = (option: Option) => {
    const place =
      keepPlace && option !== value && rowRef.current
        ? stripPlace(rowRef.current)
        : null;
    pressed.current = place && { option, place };
    if (place) keepPlaceOnNextMove();
    const before = globalThis.location.hash;
    onChange?.(option);
    // A tab kept in state moves no address, so no move would spend the mark.
    if (place && globalThis.location.hash === before) dropKeptPlace();
  };
  const tabBody = (option: Option) => {
    const count = counts?.[option];
    return (
      <>
        <span className="recordtabs-label" data-label={labels[option]}>
          {labels[option]}
        </span>
        {count !== undefined && (
          <OptionCount
            count={count}
            floor={floors?.[option]}
            label={countLabels?.[option]}
          />
        )}
        {marks?.[option] && (
          <span className="recordtabs-mark" aria-hidden="true" />
        )}
      </>
    );
  };

  return (
    <div
      className="recordtabs"
      data-align={align === "center" ? "center" : undefined}
    >
      <div className="recordtabs-row" ref={rowRef}>
        {/* A fieldset, like every other group of controls here: a tablist
            would promise arrow-key navigation between the tabs and panels
            wired to them by id, and these are buttons that route to a page.
            A group of pressable buttons is what they are — and, where the
            record has one body, a group holding the label that names it. */}
        <fieldset
          ref={stripRef}
          className={stripClass(edges)}
          // Below this the trailing control wraps under the strip, because
          // folding cannot make the strip narrower than its open tab and More.
          style={least > 0 ? { minInlineSize: least } : undefined}
          aria-label={label ?? t("record.tabs")}
          {...keepFocus}
        >
          {options
            .filter((option) => !folded.includes(option))
            .map((option) =>
              // No handler is the lone-body shape above. There the tab is
              // where the reader stands, so `aria-current` marks it. A button
              // with `aria-pressed` would answer nothing.
              onChange === undefined ? (
                <span
                  key={option}
                  className="recordtabs-tab"
                  aria-current="page"
                >
                  {tabBody(option)}
                </span>
              ) : (
                <button
                  key={option}
                  type="button"
                  className="recordtabs-tab"
                  data-tab={option}
                  aria-pressed={option === value}
                  onClick={() => choose(option)}
                >
                  {tabBody(option)}
                </button>
              ),
            )}
          {/* Drawn even when nothing folds, unseen, so the strip knows how
              much room the control takes before it needs it. */}
          {onChange !== undefined && (
            <span
              className="recordtabs-more"
              data-idle={folded.length === 0 || undefined}
              aria-hidden={folded.length === 0 || undefined}
            >
              {/* A new menu once nothing folds, so one left open closes
                  with its last entry instead of trapping focus. */}
              <OverflowMenu
                key={folded.length === 0 ? "idle" : "folded"}
                label={t("record.tabs.moreLabel")}
                text={t("record.tabs.more")}
                icon={<ChevronDown aria-hidden="true" />}
                align="start"
                glyphs="none"
              >
                {folded.map((option) => (
                  <Button key={option} onClick={() => choose(option)}>
                    {tabBody(option)}
                  </Button>
                ))}
              </OverflowMenu>
            </span>
          )}
        </fieldset>
        {trailing != null && (
          <div className="recordtabs-trailing">{trailing}</div>
        )}
      </div>
    </div>
  );
}

// A sticky ancestor draws the strip where the pane starts, not where its body
// does. So the new tab's offset is taken unstuck.
function measuredUnstuck<T>(
  strip: HTMLElement,
  pane: HTMLElement,
  measure: () => T,
): T {
  let held = strip.parentElement;
  while (held && held !== pane) {
    if (getComputedStyle(held).position === "sticky") break;
    held = held.parentElement;
  }
  if (!held || held === pane) return measure();
  const { position } = held.style;
  held.style.position = "static";
  try {
    return measure();
  } finally {
    held.style.position = position;
  }
}

// The strip hides its scrollbar, so an end that hides tabs fades instead. A tab
// cut at that edge then reads as one of more, not as the last.
function stripClass(edges: ClippedEdges) {
  return clippedClass("recordtabs-strip", edges);
}
