/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { Mail } from "lucide-react";
import { afterEach, describe, expect, it } from "vitest";
import { stable } from "../format/collate";
import { BADGE_JOBS, BADGE_TONES, Badge } from "./atoms";

const here = dirname(fileURLToPath(import.meta.url));

// happy-dom resolves no custom properties, so the fills themselves are held by
// tokens.test.ts, which measures every soft and primary pair in both themes.
// What is testable here is the class contract those rules key on, and the
// order of what the pill draws.

// The tone vocabulary is the one `Badge`'s type is read from, walked here
// rather than listed again: a list typed out in a test is a second copy of a
// closed vocabulary, and the copy that goes stale is always this one — it
// passes while the tone nobody added to it ships with no rule painting it.
// `default` is the absent class, so the painted tones are every other one.
const PAINTED = BADGE_TONES.filter((tone) => tone !== "default");

afterEach(cleanup);

function badgeFor(label: string): HTMLElement {
  const badge = screen.getByText(label).closest(".badge");
  if (!(badge instanceof HTMLElement)) {
    throw new Error(`no .badge carries "${label}"`);
  }
  return badge;
}

describe("Badge", () => {
  it("draws a soft neutral pill when given no variant and no tone", () => {
    render(<Badge>Open</Badge>);
    expect(badgeFor("Open").className).toBe("badge");
  });

  it("treats an undefined tone as the neutral one", () => {
    render(<Badge tone={undefined}>Open</Badge>);
    expect(badgeFor("Open").className).toBe("badge");
  });

  it("names each tone, and adds badge-primary only for the solid fill", () => {
    render(
      <>
        {PAINTED.map((tone) => (
          <Badge key={`soft-${tone}`} tone={tone}>
            {`soft ${tone}`}
          </Badge>
        ))}
        {PAINTED.map((tone) => (
          <Badge key={`primary-${tone}`} variant="primary" tone={tone}>
            {`primary ${tone}`}
          </Badge>
        ))}
        <Badge variant="primary">primary default</Badge>
      </>,
    );
    for (const tone of PAINTED) {
      expect(badgeFor(`soft ${tone}`).className).toBe(`badge badge-${tone}`);
      expect(badgeFor(`primary ${tone}`).className).toBe(
        `badge badge-primary badge-${tone}`,
      );
    }
    expect(badgeFor("primary default").className).toBe("badge badge-primary");
  });

  it("adds each job's class after the tone, and only when a job is given", () => {
    render(
      <>
        {BADGE_JOBS.map((job) => (
          <Badge key={job} job={job} tone="success">
            {`job ${job}`}
          </Badge>
        ))}
        <Badge job="count" variant="primary">
          7
        </Badge>
        <Badge tone="success">no job</Badge>
      </>,
    );
    for (const job of BADGE_JOBS) {
      expect(badgeFor(`job ${job}`).className).toBe(
        `badge badge-success badge-${job}`,
      );
    }
    expect(badgeFor("7").className).toBe("badge badge-primary badge-count");
    expect(badgeFor("no job").className).toBe("badge badge-success");
  });

  it("refuses a category in the solid fill, and a job outside the three", () => {
    const maybeCategory = BADGE_JOBS.find((job) => job !== "count");
    render(
      <>
        {/* @ts-expect-error a category sorts and never warns */}
        <Badge job="category" variant="primary">
          Filled
        </Badge>
        {/* @ts-expect-error a job that may be a category is one */}
        <Badge job={maybeCategory} variant="primary">
          Maybe filled
        </Badge>
        {/* @ts-expect-error a fourth job is a fourth pill */}
        <Badge job="lozenge">Fourth</Badge>
      </>,
    );
    expect(badgeFor("Filled")).toHaveClass("badge-category");
  });

  it("draws the icon before the label and hides it from assistive tech", () => {
    render(
      <Badge tone="success" icon={Mail}>
        Replied
      </Badge>,
    );
    const badge = badgeFor("Replied");
    const [glyph, label] = [...badge.children];
    expect(glyph?.tagName.toLowerCase()).toBe("svg");
    expect(glyph).toHaveAttribute("aria-hidden", "true");
    expect(label).toHaveClass("badge-label");
    expect(label).toHaveTextContent(/^Replied$/);
    expect(badge.children).toHaveLength(2);
  });

  it("wraps a label whose every word is read, and truncates every other", () => {
    render(
      <>
        <Badge wrap>Stored in the vault · Google Gemini</Badge>
        <Badge>Open</Badge>
      </>,
    );
    expect(badgeFor("Stored in the vault · Google Gemini")).toHaveClass(
      "badge-wrap",
    );
    expect(badgeFor("Open")).not.toHaveClass("badge-wrap");
    const css = readFileSync(join(here, "badge.css"), "utf8");
    expect(css).toMatch(
      /\.badge-wrap,\s*\.badge-wrap \.badge-label\s*\{\s*white-space:\s*normal;/,
    );
    expect(css).toMatch(/\.badge-wrap\s*\{\s*border-radius:\s*var\(--r-sm\);/);
  });

  it("holds the whole label in the one span that truncates", () => {
    render(<Badge>extensions/acme/routes/partner-portal/settings</Badge>);
    const label = screen.getByText(
      "extensions/acme/routes/partner-portal/settings",
    );
    expect(label).toHaveClass("badge-label");
    expect(label.parentElement).toHaveClass("badge");
  });

  it("reads an ai badge's detail after its word, and shows it on hover", () => {
    render(
      <>
        <Badge tone="ai" detail="Written by Margince">
          Summary
        </Badge>
        {/* @ts-expect-error only an ai badge has a sentence behind it */}
        <Badge detail="Nothing">Plain</Badge>
      </>,
    );
    const badge = badgeFor("Summary");
    expect(badge).toHaveTextContent(/^Summary Written by Margince$/);
    expect(badge).not.toHaveAttribute("tabindex");
    expect(screen.queryByRole("tooltip")).toBeNull();
    fireEvent.focus(badge);
    expect(screen.getByRole("tooltip")).toHaveTextContent(
      "Written by Margince",
    );
  });

  it("marks an ai badge with the sparks in both variants, and nothing else", () => {
    // A tone that arrives as an expression may still be ai.
    const arriving: readonly ("ai" | "success")[] = ["ai"];
    render(
      <>
        <Badge tone="ai">Drafted</Badge>
        <Badge variant="primary" tone="ai">
          Proposed
        </Badge>
        {/* @ts-expect-error an ai badge's glyph is not the caller's to choose */}
        <Badge tone="ai" icon={Mail}>
          Chosen
        </Badge>
        {/* @ts-expect-error nor may it breathe: provenance is not a live status */}
        <Badge tone="ai" live>
          Breathing
        </Badge>
        {/* @ts-expect-error a tone that may resolve to ai takes no dot either */}
        <Badge tone={arriving[0]} live>
          Arriving
        </Badge>
      </>,
    );
    for (const label of [
      "Drafted",
      "Proposed",
      "Chosen",
      "Breathing",
      "Arriving",
    ]) {
      const [glyph, text, ...rest] = [...badgeFor(label).children];
      expect(glyph, label).toHaveClass("sparks-mark");
      expect(glyph, label).toHaveAttribute("aria-hidden", "true");
      expect(text, label).toHaveClass("badge-label");
      expect(rest, label).toEqual([]);
    }
  });

  it("marks a live status with a leading dot, and an ordinary one without", () => {
    render(
      <>
        <Badge tone="success" live>
          Live
        </Badge>
        <Badge tone="success">Closed</Badge>
      </>,
    );
    const dot = badgeFor("Live").firstElementChild;
    expect(dot).toHaveClass("badge-live-dot");
    expect(dot).toHaveAttribute("aria-hidden");
    expect(badgeFor("Closed").querySelector(".badge-live-dot")).toBeNull();
  });

  it("rests the dot of a status that waits on the reader", () => {
    render(
      <Badge tone="warning" dot>
        Your move
      </Badge>,
    );
    const dot = badgeFor("Your move").firstElementChild;
    expect(dot).toHaveClass("badge-dot");
    expect(dot).not.toHaveClass("badge-live-dot");
    expect(dot).toHaveAttribute("aria-hidden");
  });

  it("refuses an icon and a live dot together, and the retired quiet prop", () => {
    render(
      <>
        {/* @ts-expect-error the leading slot holds one mark, not two */}
        <Badge icon={Mail} live>
          Both
        </Badge>
        {/* @ts-expect-error quiet is gone: soft is the column spelling */}
        <Badge quiet>Quiet</Badge>
      </>,
    );
    expect(badgeFor("Quiet")).not.toHaveClass("badge-quiet");
  });

  // happy-dom applies no stylesheet, so the look is held where it is written.
  // A soft badge draws a hairline in its tone and a primary one reserves the
  // same edge transparent, so mixed variants share a height; nothing else draws
  // an edge. The type is one declaration and the rest is the root's.
  describe("its stylesheet", () => {
    const sheet = readFileSync(join(here, "badge.css"), "utf8").replace(
      /\/\*[\s\S]*?\*\//g,
      "",
    );
    const rules = [...sheet.matchAll(/([^{}]*)\{([^{}]*)\}/g)]
      .filter(([, selector]) => /\.badge\b/.test(selector))
      .map(([, selector, body]) => ({
        selector: selector.trim(),
        declarations: new Map(
          body
            .split(";")
            .map((line) => line.split(":").map((part) => part.trim()))
            .filter((pair): pair is [string, string] => pair.length === 2),
        ),
      }));
    const AI_CHIP = ".badge.badge-ai";
    const declared = (selector: string, name: string) =>
      rules.find((rule) => rule.selector === selector)?.declarations.get(name);

    it("reads the badge rules it is pointed at", () => {
      expect(rules.length).toBeGreaterThan(5);
    });

    it("edges every soft tone in its own token, and primary in transparent", () => {
      expect(declared(".badge", "border")).toBe("1px solid var(--groundEdge)");
      const edges: Record<string, string> = {
        ".badge-info": "var(--infoBorder)",
        ".badge-success": "var(--successBorder)",
        ".badge-warning": "var(--warningBorder)",
        ".badge-danger": "var(--dangerBorder)",
        ".badge-accent": "var(--accentMed)",
        ".badge-discovery": "var(--discoveryBorder)",
        ".badge-primary": "transparent",
        ".badge-category": "transparent",
      };
      // Which token each tone edges in is a decision, so it is named. WHICH
      // tones must appear is not: the vocabulary decides that, and a tone added
      // to the type with no hairline of its own fails here rather than shipping
      // in the card's neutral edge.
      expect([...Object.keys(edges)].sort(stable)).toEqual(
        [
          ...PAINTED.filter((tone) => tone !== "ai").map(
            (tone) => `.badge-${tone}`,
          ),
          ".badge-primary",
          ".badge-category",
        ].sort(stable),
      );
      for (const [selector, colour] of Object.entries(edges)) {
        expect(declared(selector, "border-color"), selector).toBe(colour);
      }
      // The AI chip alone has no edge: its insets make up the 20px.
      expect(declared(AI_CHIP, "border")).toBe("0");
      expect(declared(AI_CHIP, "padding")).toBe("4.5px 8px 3.5px");
      const stray = rules.flatMap(({ selector, declarations }) =>
        [...declarations.keys()]
          .filter((name) =>
            /^(border(?!-radius)|outline|box-shadow)/.test(name),
          )
          .filter((name) =>
            name === "border"
              ? selector !== ".badge" && selector !== AI_CHIP
              : !(name === "border-color" && selector in edges),
          )
          .map((name) => `${selector} { ${name} }`),
      );
      expect(stray).toEqual([]);
    });

    // The other half of a tone: its solid fill. Without a rule of its own a
    // primary badge keeps `.badge-primary`'s neutral ink on the page's own
    // ground, which is a badge drawn in a tone it does not carry — and nothing
    // in the markup contract above can see it, because the class is there.
    it("gives every tone a solid fill of its own as well as a tint", () => {
      const missing = PAINTED.filter(
        (tone) =>
          declared(`.badge-primary.badge-${tone}`, "background") === undefined,
      );
      expect(missing).toEqual([]);
    });

    it("paints every ground as one plain colour, never a gradient", () => {
      const layered = rules.flatMap(({ selector, declarations }) =>
        [...declarations]
          .filter(
            ([name, value]) =>
              /^background/.test(name) && /gradient|,/.test(value),
          )
          .map(([name, value]) => `${selector} { ${name}: ${value} }`),
      );
      expect(layered).toEqual([]);
    });

    // A type declaration beside a whole rung is that rung half worn. A job may
    // swap in the rung named below, and a count may line up its digits.
    it("wears one whole rung per rule and declares nothing else about type", () => {
      const type =
        /^(font-|letter-spacing|word-spacing|line-height|text-transform|text-decoration)/;
      // Which rung each rule wears is a decision, so it is named.
      const rungs = new Map([
        [".badge", "var(--fontBodySmall)"],
        [".badge-status", "var(--fontHeadingXXSmall)"],
        [AI_CHIP, "var(--fontAiChip)"],
      ]);
      for (const [selector, rung] of rungs) {
        expect(declared(selector, "font"), selector).toBe(rung);
      }
      // S's 1rem line in two 1px edges stands 18px; 20px gives mixed variants one height.
      expect(declared(".badge", "min-block-size")).toBe("20px");
      // What a rule may say beside its rung, and what it must say there.
      const beside = new Map([
        [".badge-count", { "font-variant-numeric": "tabular-nums" }],
        [
          AI_CHIP,
          { "letter-spacing": "0.02em", "text-transform": "uppercase" },
        ],
      ]);
      const allowed = [...beside].flatMap(([selector, says]) =>
        Object.entries(says).map(([name, value]) => {
          expect(declared(selector, name), `${selector} ${name}`).toBe(value);
          return `${selector} ${name}`;
        }),
      );
      const spelled = rules.flatMap(({ selector, declarations }) =>
        [...declarations]
          .filter(([name, value]) =>
            name === "font"
              ? rungs.get(selector) !== value
              : type.test(name) && !allowed.includes(`${selector} ${name}`),
          )
          .map(([name, value]) => `${selector} { ${name}: ${value} }`),
      );
      expect(spelled).toEqual([]);
    });

    it("gives the ai tone one look, whatever the job", () => {
      const split = rules
        .map(({ selector }) => selector)
        .filter(
          (selector) =>
            selector.includes(".badge-ai") &&
            BADGE_JOBS.some((job) => selector.includes(`.badge-${job}`)),
        );
      expect(split).toEqual([]);
    });

    // A job with no rule of its own ships as the plain pill. The class
    // contract above cannot see that.
    it("gives every job a rule of its own", () => {
      const bare = BADGE_JOBS.filter(
        (job) => !rules.some(({ selector }) => selector === `.badge-${job}`),
      );
      expect(bare).toEqual([]);
    });

    // A container that must not squeeze its badge (a panel's head band) says
    // so at zero specificity; a `flex` here would override it on sheet order.
    it("caps itself at its container and leaves shrinking to the container", () => {
      const badge = rules.find(({ selector }) => selector === ".badge");
      const label = rules.find(({ selector }) => selector === ".badge-label");
      expect(badge?.declarations.get("box-sizing")).toBe("border-box");
      expect(badge?.declarations.get("max-inline-size")).toBe("100%");
      expect(badge?.declarations.get("min-inline-size")).toBe("0");
      expect([...(badge?.declarations.keys() ?? [])]).not.toContain("flex");
      expect(label?.declarations.get("text-overflow")).toBe("ellipsis");
      expect(label?.declarations.get("min-inline-size")).toBe("0");
    });
  });
});
