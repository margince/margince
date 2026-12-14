// The app's components, as the standalone views build them.
//
// A view carries no React, so it cannot render <Panel>, <Badge> or <Avatar>.
// What it can do is emit the same markup those components emit, wearing the
// same classes, and import the same sheets through view.css. That is what
// this module is: one builder per component, each a mirror of the component
// named beside it, so a panel in a host's frame is the app's panel rather
// than a look of its own. The badge's builder is badge.ts, alone, because it
// is the one the badge-spelling gate has to exempt by file.
//
// Every builder composes el() and heading() from bridge.ts. Text arrives as
// text and never as markup, so the containment property stated there holds
// for every node built here too.
//
// NO GLYPHS. The app's callout icon and the Sparkles on an AI badge are SVG,
// and an SVG element is only built through its namespace URI — a string the
// admission check refuses in a view, as it refuses every absolute URL. So a
// view's callout and AI badge carry their meaning in their words alone, which
// the components already guarantee they do.

import {
  type AvatarKind,
  avatarShapeOf,
  monogramOf,
  toneOf,
} from "../design-system/avatarfallback";
import type { PanelTone } from "../design-system/panel";
import type { StrengthBand } from "../design-system/strengthmeter";
import { el, heading, onResult } from "./bridge";
import { NO_CALL, type ToolCall, type Warning } from "./types";
import { hostLang } from "./words";

let nextTitleID = 1;

/**
 * panel mirrors `Panel`: a section named by the title in its head band, with
 * an optional badge or count at the band's far end. The caller appends rows,
 * a body or a foot after it.
 */
export function panel(
  title: string,
  opts?: Readonly<{
    tone?: PanelTone;
    level?: "h1" | "h2";
    action?: HTMLElement;
  }>,
): HTMLElement {
  const section = el(
    "section",
    opts?.tone === undefined ? "panel" : `panel panel-${opts.tone}`,
  );
  const id = `panel-title-${nextTitleID++}`;
  section.setAttribute("aria-labelledby", id);
  const head = el("header", "panel-head panel-head-flat");
  const name = heading("medium", title, {
    as: opts?.level ?? "h2",
    className: "panel-title",
  });
  name.id = id;
  head.appendChild(name);
  if (opts?.action !== undefined) head.appendChild(opts.action);
  section.appendChild(head);
  return section;
}

/** panelBody mirrors `PanelBody`. */
export function panelBody(): HTMLElement {
  return el("div", "panel-body");
}

/**
 * avatar mirrors `Avatar`: the initials in the kind's outline, on the tone keyed
 * by the record's own id. So a colleague is one chip in the app and in a host's
 * panel: `sm` in a list row, `md` in a record's head. Hidden from assistive
 * technology, because the name beside it already says who it is.
 */
export function avatar(
  name: string,
  identity: string,
  size: "sm" | "md" = "sm",
  kind: AvatarKind = "human",
): HTMLElement {
  const node = el(
    "span",
    `avatar avatar-fallback avatar-${size}`,
    monogramOf(name, kind),
  );
  node.dataset.tone = toneOf(identity || name);
  node.dataset.shape = avatarShapeOf(kind);
  node.setAttribute("aria-hidden", "true");
  return node;
}

/**
 * button mirrors `Button`: the same `btn` classes the app's sheet draws, as a
 * plain button because a view has no form to submit. `onPress` is the whole
 * behaviour, and `busy` mirrors `pending` — aria-disabled rather than disabled,
 * so focus stays where the reader put it while the write is out.
 */
export function button(
  label: string,
  variant: "primary" | "ghost",
  onPress: () => void,
  busy = false,
): HTMLElement {
  const node = el("button", `btn btn-${variant}`, label);
  node.setAttribute("type", "button");
  if (busy) {
    node.setAttribute("aria-busy", "true");
    node.setAttribute("aria-disabled", "true");
    return node;
  }
  node.addEventListener("click", onPress);
  return node;
}

/** rowAction is a row's way on, drawn as a text action; view.css adds its arrow. */
export function rowAction(label: string, onPress: () => void): HTMLElement {
  const action = el("button", "row-action", label);
  action.setAttribute("type", "button");
  action.addEventListener("click", onPress);
  return action;
}

/**
 * keepFocus runs a renderer that rebuilds the whole card and puts focus back on
 * the button the reader was on, matched by its label. A press re-renders for its
 * busy state, and a rebuilt document would otherwise drop a keyboard or
 * screen-reader user to the top of the page mid-action.
 */
export function keepFocus(root: HTMLElement, draw: () => void): void {
  const active = document.activeElement;
  const label =
    active instanceof HTMLButtonElement && root.contains(active)
      ? nameOf(active)
      : null;
  draw();
  if (label === null) return;
  const same = [...root.querySelectorAll("button")].find(
    (b) => nameOf(b) === label,
  );
  same?.focus();
}

/** nameOf is a button's accessible name: its label, or its words. */
function nameOf(button: HTMLButtonElement): string {
  return button.getAttribute("aria-label") ?? button.textContent;
}

/**
 * arrowAction is a row's way on, drawn as a round arrow. Its label names the
 * row, so each arrow has a name of its own for assistive technology and focus.
 */
export function arrowAction(label: string, onPress: () => void): HTMLElement {
  const action = el("button", "attention-ask");
  action.setAttribute("type", "button");
  action.setAttribute("aria-label", label);
  action.addEventListener("click", onPress);
  return action;
}

/** A view's draw: the card for one result, rebuilt under root. */
type Draw = (
  root: HTMLElement,
  data: unknown,
  warnings: Warning[],
  call: ToolCall,
) => void;

/** What a view exports to redraw its card, the host's call left optional. */
export type Render = (
  root: HTMLElement,
  data: unknown,
  warnings: Warning[],
  call?: ToolCall,
) => void;

/**
 * viewRenderer wraps a view's draw so a redraw keeps the reader's place, and
 * draws every result the host pushes into the document's #root.
 */
export function viewRenderer(draw: Draw): Render {
  const render: Render = (root, data, warnings, call = NO_CALL) => {
    document.documentElement.lang = hostLang();
    keepFocus(root, () => draw(root, data, warnings, call));
  };
  onResult((data, warnings, call) => {
    const root = document.getElementById("root");
    if (root !== null) render(root, data, warnings, call);
  });
  return render;
}

/** strengthMeter mirrors `StrengthMeter`: three rising bars beside the word. */
export function strengthMeter(band: StrengthBand, word: string): HTMLElement {
  const node = el("span", "strength-meter");
  node.dataset.band = band;
  const bars = el("span", "strength-meter-bars");
  bars.setAttribute("aria-hidden", "true");
  for (let i = 0; i < 3; i++) bars.appendChild(el("i"));
  node.append(bars, word);
  return node;
}

/** eyebrow mirrors `Eyebrow` in its label use: the small title over a line. */
export function eyebrow(text: string): HTMLElement {
  return el("span", "t-eyebrow", text);
}
