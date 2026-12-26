// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  createContext,
  type ReactNode,
  type RefObject,
  useContext,
  useId,
  useRef,
} from "react";
import { useT } from "../i18n";
import { opensRow } from "../lib/linkclick";
import { Heading, type HeadingElement } from "./heading";
import { InfoTip } from "./infotip";
import {
  type SectionDetail,
  type SectionState,
  SurfaceState,
} from "./surfacestate";
import { OnPaper } from "./voiceend";
import "./panel.css";

/**
 * The lead vocabulary, as a VALUE the type is read from — so the story that
 * draws every tone and the gate that holds a tone to tinting rather than
 * reshaping walk the same list the compiler enforces.
 *
 * The five states come first and say what the FINDING is; `accent` is the
 * ordinary brand ask with no finding behind it; `ai` is a claim about who wrote
 * the panel rather than about the account.
 */
export const PANEL_TONES = [
  "accent",
  "info",
  "success",
  "warning",
  "danger",
  "discovery",
  "ai",
] as const;

export type PanelTone = (typeof PANEL_TONES)[number];

// Which element the title takes at each level. A table rather than an element
// name built from the number, which would render a raw magnitude — and the
// SIZE is not in it, because the head's type does not step with the outline: a
// panel head is a panel head at either depth.
const TITLE_ELEMENT: Readonly<Record<2 | 3, HeadingElement>> = {
  2: "h2",
  3: "h3",
};

const PanelEdge = createContext<RefObject<HTMLElement | null> | null>(null);

/** The `Panel` a control is drawn in, for a popup that must stay inside it; null outside one. */
export function usePanelEdge(): RefObject<HTMLElement | null> | null {
  return useContext(PanelEdge);
}

/** The title of the `Panel` a dialog is drawn in, for its `returnFocusTo` when
 *  the dialog's own write removes the row that opened it. */
export function usePanelTitle(): () => HTMLElement | null {
  const edge = useContext(PanelEdge);
  return () => {
    const id = edge?.current?.getAttribute("aria-labelledby");
    return id ? document.getElementById(id) : null;
  };
}

/** Focus for a dialog whose write may remove its opener: `after` (the panel
 *  title by default) once `landed()` marks the write done, else the opener. A
 *  ref, not the mutation's state: the dialog reads its target from a render
 *  that state has not reached. */
export function usePanelFocusAfterWrite(
  after?: () => HTMLElement | null,
): Readonly<{
  landed: () => void;
  opened: () => void;
  target: () => HTMLElement | null;
}> {
  const panelTitle = usePanelTitle();
  const title = after ?? panelTitle;
  const wrote = useRef(false);
  return {
    landed: () => {
      wrote.current = true;
    },
    opened: () => {
      wrote.current = false;
    },
    target: () => (wrote.current ? title() : null),
  };
}

// Panels set on one shared ground open with flat heads, as sections of a sheet
// rather than cards. An agent's panel keeps its band: the band says who wrote it.
const FlatHeads = createContext(false);
export const FlatPanelHeads = FlatHeads.Provider;

// The level a panel title takes when its caller names none. A frame with its
// own h2, such as a chapter, sets 3 for every panel inside it.
const TitleLevel = createContext<2 | 3>(2);
export const PanelTitleLevel = TitleLevel.Provider;

/** A newspaper page's sections are its largest heads; a flat or sheeted pane's the smallest. */
const titleSize = (paper: boolean, small: boolean) =>
  paper ? "large" : small ? "small" : "medium";

// The head holds a title and its verbs, never a description; padded text goes
// in `PanelBody` and edge-to-edge rows in `PanelRow`, as siblings.
export function Panel({
  title,
  help,
  titleAction,
  tone,
  titleLevel,
  flatHead,
  actions,
  footer,
  children,
  className,
}: Readonly<{
  title?: ReactNode;
  // What the section shows, where its data comes from and what the reader can
  // do with it, behind a "?" beside the title. Not a description line.
  help?: string;
  // Rendered right-aligned in the header, beside the title — a badge, a
  // button, a count. Absent leaves the title alone in its row.
  titleAction?: ReactNode;
  // The LEAD panel's tint: the one card on a page that ASKS FOR A MOVE rather
  // than reporting state, drawn with a tinted border, a tinted header band and
  // the title in the tone's own ink, so a reader finds it before the panels
  // around it. A tone only TINTS — the band's measure and the title's size are
  // the head's, whatever the tone. This is not a palette either: a second
  // tinted panel on the same page is two leads, which is none.
  //
  // The tones are kinds of lead, not colours to choose from. "accent" is the
  // ordinary ask, with no finding behind it. The five states say what the
  // FINDING is — "warning" for the bad news that can still be stopped, "danger"
  // for the one that cannot, "success" for the lead whose finding is that the
  // thing landed, "info" for the neutral report and the work still running,
  // "discovery" for a capability this reader has not met — where the tone is the
  // reading rather than decoration on it. And "ai" is a panel a MACHINE wrote or
  // read, which is a fact about its authorship rather than about the account.
  // That last one is why "ai" is not simply a second accent. A violet band means
  // "Margince did this" everywhere in the product. So it never makes an ordinary
  // panel look important.
  //
  // It is a prop rather than a class a screen sheet adds because the tint has
  // to reach `.panel-head` and `.panel-foot`, which are this component's own
  // internals: a screen reaching into them is a second author for a rhythm
  // this file owns, and the two drift the first time either moves.
  tone?: PanelTone;
  // Which heading level the title takes. A panel names a section of the page,
  // so h2 is right on a page — and wrong inside a dialog, where the dialog's
  // own title is already the h2 these sit under. A caller that knows its
  // surrounding outline says so rather than leaving a reader on a screen
  // reader two h2s that are not siblings.
  //
  // It moves the ELEMENT and nothing else. The band is one measure and its
  // title is one size, so a nested panel does not announce its depth by
  // shrinking — the outline says where it sits.
  titleLevel?: 2 | 3;
  // The head as one line over the body, with no band: the title at the small
  // rung beside its action, and no rule under them. For a card that reads as a
  // list under a verdict rather than as a zone of its own (`OverviewCard`).
  flatHead?: boolean;
  // Verbs that CHANGE this panel, in their own band under the body — not one
  // more row, and not a footer, which reports rather than acts. A caller
  // renders them only when the panel's content is real: an "add a deal"
  // button under a section whose read failed offers a write nobody can say
  // makes sense.
  actions?: ReactNode;
  // A figure or a link that belongs to the SECTION rather than to any one row
  // — a lifetime total, a "see all" link — so it sits below the rows in its
  // own band rather than as one more row.
  footer?: ReactNode;
  children: ReactNode;
  className?: string;
}>) {
  // A titled panel is a LANDMARK, named by the title a reader already sees. A
  // page of panels is then a list of regions a screen-reader user jumps
  // between by name, which is the same way a sighted reader scans the column
  // of titles. A bare `<section>` has no role at all until it has an
  // accessible name, so without this the zones were invisible to that jump.
  //
  // The name comes from the title element rather than from a label prop: one
  // source, so the spoken name and the printed one cannot disagree. An
  // UNTITLED panel claims no landmark — it is a container the caller has
  // chosen not to name, and a nameless region in the list is worse than none.
  const titleId = useId();
  const edge = useRef<HTMLElement>(null);
  // On a newspaper page a pane is a section under a rule, and no card.
  const paper = useContext(OnPaper);
  const sheet = useContext(FlatHeads);
  const defaultLevel = useContext(TitleLevel);
  const flat = flatHead || (sheet && tone !== "ai");
  return (
    <section
      ref={edge}
      className={["panel", tone ? `panel-${tone}` : "", className ?? ""]
        .filter(Boolean)
        .join(" ")}
      data-paper={paper || undefined}
      aria-labelledby={title ? titleId : undefined}
    >
      <PanelEdge.Provider value={edge}>
        {title && (
          <header
            className={flat ? "panel-head panel-head-flat" : "panel-head"}
          >
            {/* The title is the row's far-end push: it absorbs the free space, so
              a titleAction lands at the end of the band whatever the title's
              length. */}
            <Heading
              size={titleSize(paper, flat || sheet)}
              as={TITLE_ELEMENT[titleLevel ?? defaultLevel]}
              className="panel-title"
              id={titleId}
              tabIndex={-1}
            >
              {title}
            </Heading>
            {help && <SectionHelp help={help} />}
            {titleAction}
          </header>
        )}
        {children}
        {actions && <div className="panel-actions">{actions}</div>}
        {footer && <footer className="panel-foot">{footer}</footer>}
      </PanelEdge.Provider>
    </section>
  );
}

// SectionHelp is the "?" beside a section's title. It sits inside the region
// the title names, so "About this section" is heard in that section.
export function SectionHelp({ help }: Readonly<{ help: string }>) {
  const t = useT();
  return <InfoTip mark="help" label={t("section.help")} text={help} />;
}

// PanelPlate is the recessed plate inside a panel, inset from its edges: what
// IS, set apart from what to DO. The device is the whole point of it — the
// rows below run full-bleed on the panel's own ground and read as pressable,
// the plate does not, and a reader can tell the two halves apart before
// reading a word of either. It holds context, never a control.
export function PanelPlate({
  children,
  className,
}: Readonly<{ children: ReactNode; className?: string }>) {
  return (
    <div className={["panel-plate", className ?? ""].filter(Boolean).join(" ")}>
      {children}
    </div>
  );
}

// Two rungs under the pane's title, at the size of its rows, so the groups
// read as parts of one pane.
export function PanelGroupHead({
  title,
  level,
  action,
  id,
}: Readonly<{
  title: ReactNode;
  // Where the group sits in the outline: one under whatever heads the pane.
  level: "h3" | "h4";
  // The verb that opens one of these. Absent on a record nobody may write to.
  action?: ReactNode;
  // For a table or region in the group to be named by this heading.
  id?: string;
}>) {
  return (
    <PanelBody className="panel-grouphead">
      <Heading size="xsmall" as={level} id={id}>
        {title}
      </Heading>
      {action}
    </PanelBody>
  );
}

// PanelBody is the padded content slot: text, a form, a FieldGrid — anything
// that is not a row and wants the panel's inner margin. Rows are passed as
// Panel's direct children instead, so they can run full-bleed against the
// panel's own edges.
export function PanelBody({
  children,
  className,
}: Readonly<{ children: ReactNode; className?: string }>) {
  return (
    <div className={["panel-body", className ?? ""].filter(Boolean).join(" ")}>
      {children}
    </div>
  );
}

// PanelIntro is the one descriptive line a panel may carry: the sentence that
// says what the zone is, standing first in a `PanelBody`, above the form or the
// rows it describes. A BODY child and never a prop, because the head is a title
// and the verbs that act on it. A description up there is a head at two
// heights; `panelhead.test.tsx` and `census/rules/panelhead.census.ts` hold
// that. Two may stack, a reading and the posture a reader holds over it,
// and the second is still one of these.
//
// The interval below it belongs to this component rather than to the screen
// writing the line: seventy-odd of these were spaced from one screen sheet, and
// three screens had each spelled a correction to that margin of their own.
export function PanelIntro({
  children,
  className,
}: Readonly<{ children: ReactNode; className?: string }>) {
  return (
    <p className={["panel-intro", className ?? ""].filter(Boolean).join(" ")}>
      {children}
    </p>
  );
}

// PanelRow runs to the panel's edges, with a hairline against the row above.
// A plain row takes no hover, because the controls inside it draw their own.
//
// `interactive`: the whole row is one press target. `record`: a row of a list
// of things, which hovers like a table row.
export function PanelRow({
  interactive,
  record,
  onOpen,
  label,
  children,
  className,
}: Readonly<{
  // Names the row as a group, for a row that holds several controls of its own.
  label?: string;
  // The fill shows that a press anywhere in the row hits the same target.
  interactive?: boolean;
  // A list of things reads as a table, so its rows hover like one.
  record?: boolean;
  // A press on no control inside the row opens it; its chevron is the keyboard path.
  onOpen?: () => void;
  children: ReactNode;
  className?: string;
}>) {
  return (
    // biome-ignore lint/a11y/noStaticElementInteractions: a pointer shortcut; the row's own chevron is the control.
    // biome-ignore lint/a11y/useKeyWithClickEvents: the keyboard reaches the same verb through the row's chevron.
    <div
      {...(label ? { role: "group", "aria-label": label } : {})}
      className={[
        "panel-row",
        interactive ? "panel-row-interactive" : "",
        record ? "panel-row-record" : "",
        onOpen ? "panel-row-opens" : "",
        className ?? "",
      ]
        .filter(Boolean)
        .join(" ")}
      onClick={
        onOpen
          ? (event) => {
              if (opensRow(event)) onOpen();
            }
          : undefined
      }
    >
      {children}
    </div>
  );
}

/**
 * RailPanel is a Panel that knows the difference between "there is nothing
 * here" and "you may not read this" — the distinction that makes a record page
 * honest. A section the caller's role cannot read is ABSENT from the payload
 * and named in `sections_omitted`, so the card says "hidden from you" instead
 * of drawing an empty list that reads as "there is none".
 *
 * The message states (empty, withheld, unavailable, loading, failed) are
 * SurfaceState verbatim, padded in a PanelBody; `ready` is left to the caller,
 * so rows passed as children run edge to edge the way Panel is built to take
 * them.
 */
/**
 * The states a RailPanel can render.
 *
 * `stale` and `partial` are deliberately absent. SurfaceState renders each of
 * them as a caveat WITH the rows beside it — "as of Tuesday" over the figures,
 * "4 more" under them — and RailPanel hands its rows to Panel undecorated on
 * `ready` alone. A RailPanel asked for `stale` therefore showed the caveat over
 * an EMPTY card, which reads as "there is nothing here" rather than "this is
 * old": the opposite of what the state means, and the same "a refusal is not an
 * absence" mistake the seats rail was built to stop making.
 *
 * Narrowed rather than forwarded. Passing `children` through would light up the
 * rows and still drop the footer, which this component shows on `ready`/`empty`
 * only — half-supporting a state is how it stays broken quietly. A caller that
 * genuinely needs a stale rail gets a compile error and a decision instead.
 */
export type RailPanelState = Exclude<SectionState, "stale" | "partial">;

export function RailPanel({
  title,
  state,
  emptyLabel,
  detail,
  footer,
  children,
}: Readonly<{
  title: string;
  state: RailPanelState;
  emptyLabel: string;
  detail?: SectionDetail;
  // A figure belonging to the whole card rather than to one row. Shown only
  // on `ready`/`empty` — the states RailPanel's callers ever reach — because a
  // withheld or unavailable section has no figure to report either.
  footer?: ReactNode;
  children: ReactNode;
}>) {
  const present = state === "ready" || state === "empty";
  return (
    <Panel title={title} footer={present ? footer : undefined}>
      {state === "ready" ? (
        children
      ) : (
        <PanelBody>
          {/* The panel's own title is what it is waiting for, so the caller is
              not asked to say it twice. Every other SurfaceState takes the
              label from whoever knows; here the wrapper knows. */}
          <SurfaceState
            state={state}
            emptyLabel={emptyLabel}
            loadingLabel={title}
            detail={detail}
          >
            {null}
          </SurfaceState>
        </PanelBody>
      )}
    </Panel>
  );
}
