// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Reads the stylesheet inside a PixilUI icon: what each part does on hover,
// and which parts only show in a state this app never sets.

export type Keyframes = Map<string, string>;
export type Animation = {
  name: string;
  /** Milliseconds, as the file has them. */
  duration: number;
  delay: number;
  curve: string;
  times: number;
  fill: boolean;
};
type Rule = { selector: string; declarations: [string, string][] };
export type Sheet = {
  frames: Keyframes;
  /** Rules that start on hover, by the class they name. */
  hover: Rule[];
  rest: Rule[];
  /** Whether a part with these classes shows only in a state we never set. */
  hidden: (classes: readonly string[]) => boolean;
};

// PixilUI's curves by the rung in tokens.css that holds each.
const CURVES: Readonly<Record<string, string>> = {
  "cubic-bezier(.23,1,.32,1)": "var(--ease-icon-settle)",
  "cubic-bezier(.45,0,.2,1)": "var(--ease-icon-glide)",
  "cubic-bezier(.55,0,1,.45)": "var(--ease-icon-leave)",
  "cubic-bezier(.34,1.56,.64,1)": "var(--ease-icon-pop)",
  "cubic-bezier(.3,1.35,.5,1)": "var(--ease-icon-swing)",
  "ease-in": "var(--ease-icon-leave)",
  "ease-in-out": "var(--ease-in-out)",
  "ease-out": "var(--ease-out)",
  ease: "var(--ease-in-out)",
  linear: "linear",
  "steps(1)": "steps(1)",
};
const ANIMATED =
  /^(?:transform|opacity|stroke-dashoffset|animation-timing-function)$/;
const PLAIN_VALUE = /^[\w\s().,%*+-]+$/;
/**
 * What a drawn part may hold at rest. The module keeps none of it but the dash
 * and the origin, so any other value would change the drawing without a word.
 */
const RESTING: Readonly<Record<string, RegExp>> = {
  "transform-box": /^(?:fill-box|view-box)$/,
  "transform-origin": PLAIN_VALUE,
  // A first dash as long as the path draws it whole.
  "stroke-dasharray": /^1(?: \.4)?$/,
  // The state "resting", which is the one this app draws.
  opacity: /^(?:1|var\(--pxi-re,1\))$/,
  // It runs from one state to another, and the app sets none.
  transition: /^/,
};
/** The same for the `<svg>` itself, whose stroke lineicon.tsx sets. */
const RESTING_ROOT: Readonly<Record<string, RegExp>> = {
  "stroke-width": /^var\(--pxi-stroke,1\.5\)$/,
  overflow: /^visible$/,
};

/** Splits at separators outside parentheses. */
function split(value: string, separator: string): string[] {
  const parts: string[] = [];
  let depth = 0;
  let from = 0;
  for (let at = 0; at < value.length; at++) {
    if (value[at] === "(") depth++;
    else if (value[at] === ")") depth--;
    else if (depth === 0 && value[at] === separator) {
      parts.push(value.slice(from, at));
      from = at + 1;
    }
  }
  return [...parts, value.slice(from)].map((p) => p.trim()).filter(Boolean);
}

function declarations(body: string): [string, string][] {
  return split(body, ";").map((one) => {
    const at = one.indexOf(":");
    return [one.slice(0, at).trim(), one.slice(at + 1).trim()];
  });
}

/** Each block of a stylesheet, with `@media` opened. */
function blocks(id: string, css: string): { head: string; body: string }[] {
  const found: { head: string; body: string }[] = [];
  let at = 0;
  while (css.indexOf("{", at) >= 0) {
    const open = css.indexOf("{", at);
    let close = open + 1;
    for (let depth = 1; depth > 0; close++) {
      if (close >= css.length) throw new Error(`${id}: a block never closes`);
      if (css[close] === "{") depth++;
      if (css[close] === "}") depth--;
    }
    const head = css.slice(at, open).trim();
    const body = css.slice(open + 1, close - 1);
    if (head.startsWith("@media")) found.push(...blocks(id, body));
    else found.push({ head, body });
    at = close;
  }
  return found;
}

function curve(id: string, value: string): string {
  const known = CURVES[value];
  if (!known) throw new Error(`${id}: no motion token for ${value}`);
  return known;
}

function frameText(id: string, body: string): string {
  return blocks(id, body)
    .map(({ head, body: inner }) => {
      const lines = declarations(inner).map(([property, value]) => {
        if (!ANIMATED.test(property) || !PLAIN_VALUE.test(value))
          throw new Error(`${id}: a keyframe sets ${property}: ${value}`);
        const written =
          property === "animation-timing-function" ? curve(id, value) : value;
        return `    ${property}: ${written};\n`;
      });
      // A copied file may name one step twice, as in `0%,0%`.
      const steps = [...new Set(split(head, ","))].join(",");
      return `  ${steps} {\n${lines.join("")}  }\n`;
    })
    .join("");
}

const frameName = (name: string) => `icon-${name.replace(/^pxi-/, "")}`;

const tailOf = (selector: string) =>
  selector.slice(Math.max(selector.lastIndexOf(" "), 0)).trim();
const classesOf = (tail: string) =>
  [...tail.matchAll(/\.([\w-]+)/g)].map(([, name]) => name);

/** Whether a selector for `.pxi-<id> .<part>` names one of these classes. */
function names(
  selector: string,
  classes: readonly string[],
  measured = false,
): boolean {
  return split(selector, ",").some((one) => {
    const tail = tailOf(one);
    if (tail === "[pathLength]") return measured;
    return classesOf(tail).some((name) => classes.includes(name));
  });
}

/** Stops at a resting style that would draw a part some other way than we do. */
export function refuseUnknownRest(
  id: string,
  sheet: Sheet,
  drawn: ReadonlySet<string>,
): void {
  const known = (tail: string, property: string, value: string) => {
    if (tail === `.pxi-${id}`) return RESTING_ROOT[property]?.test(value);
    // Every part gets these two from motion.css.
    if (tail === "*")
      return /^transform-(?:box:fill-box|origin:center)$/.test(
        `${property}:${value}`,
      );
    return RESTING[property]?.test(value);
  };
  for (const { selector, declarations: all } of sheet.rest)
    for (const tail of split(selector, ",").map(tailOf)) {
      const classes = classesOf(tail);
      const isRoot = tail === `.pxi-${id}`;
      if (classes.length > 0 && !isRoot && !classes.some((c) => drawn.has(c)))
        continue;
      for (const [property, value] of all)
        if (!known(tail, property, value))
          throw new Error(
            `${id}: ${tail} rests at ${property}: ${value}, which we do not draw`,
          );
    }
}

/** A dash is a share of the path only under pathLength="1"; else it is a unit. */
export function refuseUnmeasuredDash(
  id: string,
  sheet: Sheet,
  part: Readonly<{ classes: readonly string[]; measured: boolean }>,
): void {
  const dashed = sheet.rest
    .filter((rule) => names(rule.selector, part.classes))
    .some((rule) => rule.declarations.some(([p]) => p === "stroke-dasharray"));
  if (dashed && !part.measured)
    throw new Error(`${id}: a dashed part has no pathLength="1"`);
}

export function sheetOf(id: string, css: string): Sheet {
  const frames: Keyframes = new Map();
  const hover: Rule[] = [];
  const rest: Rule[] = [];
  for (const { head, body } of blocks(
    id,
    css.replace(/\/\*[\s\S]*?\*\//g, ""),
  )) {
    if (head.startsWith("@keyframes")) {
      frames.set(frameName(head.slice(10).trim()), frameText(id, body));
      continue;
    }
    if (head.includes(":hover")) {
      hover.push({ selector: head, declarations: declarations(body) });
      continue;
    }
    // One rule may name a part at rest beside the same part in a state.
    const selector = split(head, ",")
      .filter((one) => !/\[(?:data-|aria-)/.test(one))
      .join(",");
    if (selector) rest.push({ selector, declarations: declarations(body) });
  }
  // PixilUI turns each state on with a number: done, failed, waiting, working,
  // and resting. The app sets none, so all but resting stay at 0.
  const shownInStates = (value: string) =>
    /^(?:0|var\(--pxi-(?:do|fa|wa|wo),0\)|calc\((?:var\(--pxi-(?:do|fa|wa|wo),0\)(?: \+ )?)+\)|calc\(1 - var\(--pxi-re,1\)\))$/.test(
      value,
    );
  return {
    frames,
    hover,
    rest,
    hidden: (classes) =>
      rest
        .filter((rule) => names(rule.selector, classes))
        .flatMap((rule) => rule.declarations)
        .some(
          ([property, value]) => property === "opacity" && shownInStates(value),
        ),
  };
}

/** Reads sums, products and `min()` of plain numbers, one token at a time. */
class Arithmetic {
  readonly #tokens: string[];

  constructor(text: string) {
    this.#tokens = text.match(/min|\d*\.?\d+(?:e-?\d+)?|[-+*(),]|\S/g) ?? [];
  }

  /** The value of the whole text, or NaN when any of it cannot be read. */
  value(): number {
    const value = this.#sum();
    return this.#tokens.length > 0 ? Number.NaN : value;
  }

  #take(token: string): boolean {
    if (this.#tokens[0] !== token) return false;
    this.#tokens.shift();
    return true;
  }

  #sum(): number {
    let value = this.#product();
    for (;;) {
      if (this.#take("+")) value += this.#product();
      else if (this.#take("-")) value -= this.#product();
      else return value;
    }
  }

  #product(): number {
    let value = this.#atom();
    while (this.#take("*")) value *= this.#atom();
    return value;
  }

  #atom(): number {
    if (this.#take("min")) return this.#take("(") ? this.#group() : Number.NaN;
    if (this.#take("(")) return this.#group();
    return Number(this.#tokens.shift() ?? Number.NaN);
  }

  #group(): number {
    const values = [this.#sum()];
    while (this.#take(",")) values.push(this.#sum());
    return this.#take(")") ? Math.min(...values) : Number.NaN;
  }
}

/** Milliseconds of a time, a `calc()` or a `min()` over `var(--i)`. */
function milliseconds(
  id: string,
  source: string,
  style: Readonly<Record<string, string>>,
): number {
  const text = source
    .replace(/var\((--[\w-]+)\)/g, (_, name: string) => style[name] ?? "?")
    .replace(/(\d*\.?\d+)(ms|s)\b/g, (_, n: string, unit: string) =>
      String(Number(n) * (unit === "s" ? 1000 : 1)),
    )
    .replace(/calc/g, "");
  const value = new Arithmetic(text).value();
  if (Number.isNaN(value)) throw new Error(`${id}: cannot work out ${source}`);
  return value;
}

function animation(
  id: string,
  source: string,
  style: Readonly<Record<string, string>>,
): Animation {
  const made: Animation = {
    name: "",
    duration: 0,
    delay: 0,
    curve: "var(--ease-in-out)",
    times: 1,
    fill: false,
  };
  const durations: number[] = [];
  for (const word of split(source, " ")) {
    if (word in CURVES) made.curve = curve(id, word);
    else if (/^(?:calc|min)\(|^\d*\.?\d+m?s$/.test(word))
      durations.push(milliseconds(id, word, style));
    else if (/^\d+$/.test(word)) made.times = Number(word);
    else if (word === "both" || word === "backwards") made.fill = true;
    else if (/^[a-z][\w-]*$/.test(word) && !made.name && word !== "infinite")
      made.name = frameName(word);
    else throw new Error(`${id}: cannot read "${word}" in ${source}`);
  }
  [made.duration = 0, made.delay = 0] = durations;
  return made;
}

/** What starts on a part with these classes when its control is hovered. */
export function hoverAnimations(
  id: string,
  sheet: Sheet,
  classes: readonly string[],
  style: Readonly<Record<string, string>>,
): Animation[] {
  let found: Animation[] = [];
  for (const rule of sheet.hover) {
    if (!names(rule.selector, classes)) continue;
    for (const [property, value] of rule.declarations) {
      if (property !== "animation")
        throw new Error(`${id}: hover sets ${property}`);
      found = split(value, ",").map((one) => animation(id, one, style));
    }
  }
  for (const { name } of found)
    if (!sheet.frames.has(name))
      throw new Error(`${id}: no @keyframes ${name}`);
  return found;
}

const share = (value: number) =>
  value === 1
    ? "var(--dur-icon)"
    : `calc(var(--dur-icon) * ${Number(value.toFixed(4))})`;

/** The declarations of one moving part, its times as shares of `--dur-icon`. */
export function cssOf(
  sheet: Sheet,
  part: Readonly<{
    classes: string[];
    style: Record<string, string>;
    measured: boolean;
  }>,
  animations: readonly Animation[],
  total: number,
): string {
  const rest = new Map(
    sheet.rest
      .filter((rule) => names(rule.selector, part.classes, part.measured))
      .flatMap((rule) => rule.declarations)
      .filter(([property]) =>
        /^(?:transform-(?:box|origin)|stroke-dasharray)$/.test(property),
      ),
  );
  const lines: string[] = [];
  for (const [property, value] of rest) {
    if (!PLAIN_VALUE.test(value)) throw new Error(`cannot copy ${value}`);
    if (property !== "stroke-dasharray") lines.push(`${property}: ${value}`);
  }
  // A dash at rest can leave a hairline gap, so it is set only while a part draws.
  if (rest.has("stroke-dasharray"))
    lines.push(`--icon-dash: ${rest.get("stroke-dasharray")}`);
  for (const [name, value] of Object.entries(part.style))
    if (name !== "--i") lines.push(`${name}: ${value}`);
  const moves = animations.map((one) => {
    const delay = one.delay > 0 ? [share(one.delay / total)] : [];
    const times = one.times === 1 ? [] : [String(one.times)];
    return [
      one.name,
      share(one.duration / total),
      one.curve,
      ...delay,
      ...times,
      ...(one.fill ? ["backwards"] : []),
    ].join(" ");
  });
  lines.push(`--icon-move: ${moves.join(", ")}`);
  return lines.map((line) => `  ${line};\n`).join("");
}
