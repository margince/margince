import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { chipInks } from "../../scripts/lib/chip-inks";
import { declaredValues, rulesOf } from "../../scripts/lib/css-rules";
import { CALLOUT_TONES } from "./callout";
import {
  channels,
  composite,
  contrastOf,
  luminance,
  luminanceOf,
  normalize,
  parseBlock,
  states,
  themes,
  tokenDecls,
  tokensCss,
} from "./tokens-testing";

// Pins the light-mode token layer to the canonical Ledger-Green values from the
// spec's design/mockups/app.css :root (design-language §2, ADR-0040). A value
// drifting from the design source of truth — or sliding back to Gradion orange
// or Dispact warm-stone — fails the build.

const here = dirname(fileURLToPath(import.meta.url));

// Values verbatim from the mockups; comparison normalizes case, whitespace and
// a leading zero before a decimal point so formatting is free but values are not.
//
// The SURFACE rungs and the two content borders are the values that no longer
// match the mockup, and deliberately: each carries --accent's hue at 0.08 of
// --accent's chroma, at the lightness the neutral rung already had. Hue is what
// makes one product out of a light theme and a dark theme whose grounds were
// already ink-green; holding lightness is what keeps the tint out of the
// ladder's steps, the contrast ratios below, and anything laid on top of these
// grounds. The mockups are retired on these seven; this table is what pins them
// in their place, and tokens.css carries the ladder and the contrast steps in
// prose. The derivation itself is not re-run here — the assertions that matter
// are the ordering and the contrast pairs further down, which a wrong tint
// fails whether or not the arithmetic is repeated.

const canonical: Record<string, string> = {
  "--bgPage": "#eff6f3",
  "--bgElevated": "#fbfcfb",
  "--bgInset": "#eaedeb",
  "--bgHover": "#d7ede5",
  "--accent": "#045647",
  "--accentLight": "#d7ede5",
  "--accentMed": "rgba(4,86,71,.17)",
  "--textPrimary": "#182c28",
  "--textSecondary": "#55645f",
  "--textOnAccent": "#fff",
  "--borderSubtle": "#E3EAE6",
  "--borderStrong": "#D1D8D4",
  "--teal": "#0E7490",
  "--bgInkField": "#13231D",
  "--ai": "#6526B9",
  "--aiLight": "rgba(100,43,180,.08)",
  "--aiChip": "rgba(100,43,180,.145)",
  "--aiMed": "rgba(100,43,180,.32)",
  "--aiChipGround": "color-mix(in srgb, #642bb4 15.4%, var(--bgElevated))",
  "--textOnAi": "#fff",
  "--voiceWash": "color-mix(in srgb, #642bb4 8%, var(--bgElevated))",
  "--voiceMark": "var(--ai)",
  // The five states, light. Only the BASE of each is a choice; every other
  // member is derived from it, and the derivation itself is asserted further
  // down rather than repeated here — this table is the pin that says a value
  // moved at all.
  "--info": "#0485f7",
  "--infoText": "#005eb5",
  "--infoSurface": "color-mix(in srgb, var(--info) 12%, var(--bgElevated))",
  "--infoBg": "color-mix(in srgb, var(--info) 12%, transparent)",
  "--infoBorder": "color-mix(in srgb, var(--info) 45%, transparent)",
  "--success": "#17c964",
  "--successText": "#007132",
  "--successSurface":
    "color-mix(in srgb, var(--success) 12%, var(--bgElevated))",
  "--successBg": "color-mix(in srgb, var(--success) 12%, transparent)",
  "--successBorder": "color-mix(in srgb, var(--success) 45%, transparent)",
  "--warning": "#f5a524",
  "--warningText": "#885700",
  "--warningSurface":
    "color-mix(in srgb, var(--warning) 16%, var(--bgElevated))",
  "--warningBg": "color-mix(in srgb, var(--warning) 16%, transparent)",
  "--warningBorder": "color-mix(in srgb, var(--warning) 45%, transparent)",
  "--danger": "#ff383c",
  "--dangerText": "#c2001a",
  "--dangerSurface": "color-mix(in srgb, var(--danger) 10%, var(--bgElevated))",
  "--dangerBg": "color-mix(in srgb, var(--danger) 10%, transparent)",
  "--dangerBorder": "color-mix(in srgb, var(--danger) 45%, transparent)",
  // Discovery's light ramp is given as hexes by the design source; no share of
  // #964ac0 over --bgElevated reaches #eed7fc, which is bluer than the ground
  // it would have to be mixed into. The hue gate below is what holds them to
  // the same family the other four derive into.
  "--discovery": "#964ac0",
  "--discoveryText": "#48245d",
  "--discoverySurface": "#eed7fc",
  "--discoveryBg": "color-mix(in srgb, var(--discovery) 12%, transparent)",
  "--discoveryBorder": "#d8a0f7",
  "--bgNoticeInfo": "color-mix(in oklab, var(--info) 12%, var(--bgElevated))",
  "--borderNoticeInfo":
    "color-mix(in oklab, var(--info) 30%, var(--bgElevated))",
  "--bgNoticeSuccess":
    "color-mix(in oklab, var(--success) 12%, var(--bgElevated))",
  "--borderNoticeSuccess":
    "color-mix(in oklab, var(--success) 30%, var(--bgElevated))",
  "--bgNoticeWarning":
    "color-mix(in oklab, var(--warning) 12%, var(--bgElevated))",
  "--borderNoticeWarning":
    "color-mix(in oklab, var(--warning) 30%, var(--bgElevated))",
  "--bgNoticeDanger":
    "color-mix(in oklab, var(--danger) 12%, var(--bgElevated))",
  "--borderNoticeDanger":
    "color-mix(in oklab, var(--danger) 30%, var(--bgElevated))",
  "--bgNoticeDiscovery":
    "color-mix(in oklab, var(--discovery) 12%, var(--bgElevated))",
  "--borderNoticeDiscovery":
    "color-mix(in oklab, var(--discovery) 30%, var(--bgElevated))",
  "--bgNoticeAi": "color-mix(in srgb, #642bb4 10%, var(--bgElevated))",
  "--borderNoticeAi": "color-mix(in srgb, #642bb4 26%, var(--bgElevated))",
  "--r-xs": "4px",
  "--r-sm": "8px",
  "--r-control": "var(--r-sm)",
  "--r-md": "var(--r-sm)",
  "--r-lg": "var(--r-sm)",
  "--r-full": "9999px",
  "--fontFamilyHeading": '"Outfit",system-ui,sans-serif',
  "--fontFamilyBody": '"Geist",system-ui,sans-serif',
  "--fontFamilyMono": '"Geist Mono",ui-monospace,monospace',
  "--fontFamilySerif": '"Aleo",ui-serif,serif',
  "--fontFamilyPaper": '"Newsreader",ui-serif,serif',
};

// A media query opened INSIDE :root ends the block early, and every token
// declared below it is stranded in that query — present on the devices the
// query matches and simply absent everywhere else. Nothing else in the tree can
// see it: the property is still declared, so check-space-tokens is satisfied;
// the file still balances, so the formatter is; jsdom resolves no custom
// properties, so no unit test is; and the type checker never reads CSS. The
// only symptom is a page whose spacing, type scale and fonts quietly vanish —
// which is how a `@media (pointer: coarse)` block written to raise the control
// height took the whole --space-* scale down with it, and how the sign-in
// screen's wordmark ended up sitting on top of its own heading.
describe("the token block's shape", () => {
  it("closes :root before any media query opens", () => {
    const rootStart = tokensCss.indexOf(":root {");
    expect(rootStart).toBeGreaterThanOrEqual(0);
    let depth = 0;
    for (let i = rootStart; i < tokensCss.length; i += 1) {
      const char = tokensCss[i];
      if (char === "{") depth += 1;
      if (char === "}") {
        depth -= 1;
        // The block closed cleanly with no @media seen inside it.
        if (depth === 0) return;
      }
      if (depth > 0 && tokensCss.startsWith("@media", i)) {
        const line = tokensCss.slice(0, i).split("\n").length;
        throw new Error(
          `tokens.css:${line} opens a @media inside :root. Every token declared ` +
            `after it is stranded in that query. Put the override AFTER the ` +
            `:root block closes.`,
        );
      }
    }
    throw new Error("tokens.css: the :root block never closes");
  });

  // The scale the whole product measures itself in has to be in the block every
  // document gets, not in one a device may not match. The TYPE half of the same
  // obligation is type-tokens.test.ts's, which reads this same :root block.
  it("declares the layout scale unconditionally", () => {
    const light = parseBlock(tokenDecls, ":root");
    for (const name of [
      "--space-1",
      "--space-6",
      "--space-16",
      "--phoneNavClearance",
    ]) {
      expect(light[name], `${name} missing from :root`).toBeTruthy();
    }
  });
});

describe("Ledger-Green token layer (B-EP09.1)", () => {
  const light = parseBlock(tokenDecls, ":root");

  it("exports every canonical §2 token with the exact mockup value", () => {
    for (const [name, want] of Object.entries(canonical)) {
      expect(light[name], `${name} missing from :root`).toBeDefined();
      expect(normalize(light[name]), name).toBe(normalize(want));
    }
  });

  it("keeps the deep-teal accent — not Gradion orange, not Dispact warm-stone", () => {
    expect(normalize(light["--accent"])).toBe("#045647");
    expect(normalize(light["--bgInkField"])).toBe("#13231d");
    const all = normalize(Object.values(light).join(" "));
    expect(all).not.toContain("#ff6b00"); // Gradion orange
  });

  it("keeps the brand teal and success grass-green tonally distinct (§2)", () => {
    expect(normalize(light["--accent"])).not.toBe(
      normalize(light["--success"]),
    );
  });

  // The surface ladder is a set of relations, not four independent colours, and
  // every one of them carries weight: a card well sits below the page ground,
  // and the elevated surface sits above it. A retune that keeps all four values
  // plausible and inverts one pair breaks a state the eye reads without
  // breaking anything a value test can see. So the ordering is asserted rather
  // than the values, in both themes, from the sheet itself.
  //
  // Dark is not a mirror of light and must not be asserted as one: on a dark
  // ground every surface lifts toward the light, so the ladder runs the other
  // way and only the DIRECTION of each step is shared. Each theme therefore
  // states its own expected order, and both are checked the same way.
  describe("the surface ladder holds its order", () => {
    // Darkest first, as measured. The two themes differ: dark puts
    // the page lowest and lifts every other ground above it.
    const ladders = {
      light: [
        "--ladder4",
        "--bgHover",
        "--bgInset",
        "--bgStrip",
        "--ladder3",
        "--bgPage",
        "--bgWell",
        "--ladder2",
        "--bgElevated",
        "--ladder1Solid",
      ],
      dark: [
        "--bgPage",
        "--bgStrip",
        "--bgWell",
        "--bgElevated",
        "--ladder1Solid",
        "--ladder2",
        "--bgInset",
        "--ladder3",
        "--bgHover",
        "--ladder4",
      ],
    } as const;
    // Every ground a surface paints, whichever theme orders it; a tint or a
    // control can land on any of them.
    const grounds = [...new Set(Object.values(ladders).flat())];
    // The tint surfaces.css mixes over a level's ground for a hovered or striped row.
    const wash = (pal: Record<string, string>, kind: "hover" | "strip") => {
      const [r, g, b] = channels(pal[`--${kind}Shade`]);
      const share = Number.parseFloat(pal[`--${kind}Share`]) / 100;
      return `rgba(${r}, ${g}, ${b}, ${share})`;
    };

    for (const [theme, rungs] of Object.entries(ladders)) {
      it(`${theme}: each rung is strictly lighter than the one below it`, () => {
        const block = themes[theme as keyof typeof ladders];
        const measured = rungs.map((name) => {
          expect(block[name], `${name} missing`).toBeDefined();
          return { name, l: luminanceOf(block[name]) };
        });
        for (let i = 1; i < measured.length; i += 1) {
          const below = measured[i - 1];
          const above = measured[i];
          expect(
            above.l,
            `${above.name} (${block[above.name]}) must be lighter than ` +
              `${below.name} (${block[below.name]}) — the ladder inverted`,
          ).toBeGreaterThan(below.l);
        }
      });
    }

    // Light deepens and dark lifts at every level; dark stops where the state
    // chips' AA below still holds.
    it("steps each level of the nesting ladder off the one it lies in", () => {
      const levels = ["--ladder1Solid", "--ladder2", "--ladder3", "--ladder4"];
      for (const [theme, pal] of Object.entries(themes)) {
        for (let at = 1; at < levels.length; at += 1) {
          const ratio = contrastOf(pal[levels[at]], pal[levels[at - 1]]);
          expect(
            ratio,
            `${theme}: ${levels[at]} on ${levels[at - 1]}`,
          ).toBeGreaterThanOrEqual(1.03);
        }
      }
      const dark = levels.map((name) => luminance(themes.dark[name]));
      expect([...dark].sort((a, b) => a - b)).toEqual(dark);
      const lit = levels.map((name) => luminance(themes.light[name]));
      expect([...lit].sort((a, b) => b - a)).toEqual(lit);
    });

    it("draws each level's edge off its ground, firmer below level 1", () => {
      for (const [theme, pal] of Object.entries(themes)) {
        const ratios = [1, 2, 3, 4].map((level) => {
          const ground =
            pal[level === 1 ? "--ladder1Solid" : `--ladder${level}`];
          const edge = composite(pal[`--ladder${level}Edge`], ground);
          return contrastOf(edge, ground);
        });
        // Level 2's ground already parts it from the card, so its edge is the faintest.
        for (const [at, ratio] of ratios.entries()) {
          const floor = at === 1 ? 1.05 : 1.15;
          expect(ratio, `${theme}: level ${at + 1} edge`).toBeGreaterThan(
            floor,
          );
        }
        const deep = ratios.slice(1);
        expect(
          [...deep].sort((a, b) => a - b),
          theme,
        ).toEqual(deep);
      }
    });

    // surfaces.css mixes each level's hover and strip from these shades; level 1
    // must land where the page tokens stand.
    it("shades hover and strip off every level's ground, both themes", () => {
      const levelGrounds = [
        "--bgElevated",
        "--ladder1Solid",
        "--ladder2",
        "--ladder3",
        "--ladder4",
      ];
      const failures: string[] = [];
      for (const [theme, pal] of Object.entries(themes)) {
        for (const kind of ["hover", "strip"] as const) {
          const tint = wash(pal, kind);
          const token = pal[`--bg${kind[0].toUpperCase()}${kind.slice(1)}`];
          const level1 = composite(tint, pal["--ladder1Solid"]);
          expect(contrastOf(level1, token), `${theme} ${kind}`).toBeLessThan(
            1.01,
          );
          const lifts = theme === "dark" && kind === "hover";
          for (const ground of levelGrounds) {
            const shaded = composite(tint, pal[ground]);
            const step = contrastOf(shaded, pal[ground]);
            const lighter = luminanceOf(shaded) > luminanceOf(pal[ground]);
            if (lighter !== lifts || step < 1.06) {
              failures.push(
                `${theme} ${kind} over ${ground}: ${step.toFixed(3)}`,
              );
            }
            for (const role of [
              "--textPrimary",
              "--textSecondary",
              "--accentText",
            ]) {
              const ratio = contrastOf(pal[role], shaded);
              if (ratio < 4.5) {
                failures.push(
                  `${theme} ${role} on ${kind} over ${ground}: ${ratio.toFixed(2)}`,
                );
              }
            }
          }
        }
      }
      expect(failures.join("\n")).toBe("");
    });

    it("lifts a pressed segment above its chip track on every level", () => {
      for (const [theme, pal] of Object.entries(themes)) {
        for (const ground of [
          "--bgPage",
          "--bgElevated",
          "--ladder1Solid",
          "--ladder2",
          "--ladder3",
          "--ladder4",
        ]) {
          const track = composite(pal["--bgChip"], pal[ground]);
          expect(
            luminanceOf(pal["--segmentPressed"]),
            `${theme} on ${ground}`,
          ).toBeGreaterThan(luminanceOf(track));
        }
      }
    });

    it("makes level 1 opaque without moving it", () => {
      for (const pal of Object.values(themes)) {
        expect(composite(pal["--ladder1Solid"], pal["--bgPage"])).toBe(
          composite(pal["--pane"], pal["--bgPage"]),
        );
      }
    });

    // The grounds a callout's words sit on, read from the sheet that paints them.
    const calloutWashes = rulesOf([join(here, "callout.css")])
      .flatMap((rule) => declaredValues(rule.body, "--callout-wash"))
      .map((value) => /^var\((--[\w-]+)\)$/.exec(value)?.[1] ?? value);

    it("reads one declared wash per callout tone", () => {
      expect(new Set(calloutWashes).size).toBe(CALLOUT_TONES.length);
      for (const ground of calloutWashes) {
        expect(themes.light[ground], `${ground} is not a token`).toBeDefined();
      }
    });

    // The lesson that produced this whole block, as a gate. Darkening the
    // grounds by a few percent dropped SEVENTEEN text/ground pairs under
    // 4.5:1 — and the tokens themselves all still looked reasonable in
    // isolation, because a contrast failure is never in a value, it is in a
    // pair. axe on the e2e routes caught two of the seventeen, which is what a
    // route sample can do: it sees the combinations those pages happened to
    // render. This derives the obligation from the palette instead, so the next
    // contact who retunes a ground finds out here rather than from a user.
    //
    // Only TEXT roles, and only against grounds they can actually sit on.
    it("every text role clears AA on every ground it sits on, both themes", () => {
      // The status Text tokens are in this list and their bases are not, which
      // is the split the family is built on: --successText and its siblings ARE
      // read roles — a form error, a badge's ink, a stat card's figure — while
      // --success is a fill, a bar and a dot, seen with nothing read on it.
      const prose = [
        "--textPrimary",
        "--textSecondary",
        "--accentText",
        "--tealText",
        ...states.map((state) => `--${state}Text`),
      ];
      // Per ground, the roles that can actually be read on it — not a cross
      // product. A ground that carries less than everything is the reason this
      // is a map: the status fills and tints below carry only their own ink.
      const carries: Record<string, string[]> = {
        "--bgPage": prose,
        "--bgElevated": prose,
        "--bgField": prose,
        "--bgInset": prose,
        "--bgHover": prose,
        "--bgStrip": prose,
        "--bgWell": prose,
        "--ladder1Solid": prose,
        "--ladder2": prose,
        "--ladder3": prose,
        "--ladder4": prose,
        // A FILLED control or a primary badge is a ground too, its label read
        // on the fill, and so is the opaque Surface a soft badge letters on.
        // A state's fill is its TEXT token, never its base: no one ink sits on
        // the five bases (white pays 2.04:1 on --warning, a near-black 3.19:1
        // on --discovery) and the dark danger base takes neither, which is how
        // a button filled with --danger shipped as an axe failure. The ink
        // FLIPS with the theme, because the ground under it does.
        ...Object.fromEntries(
          states.flatMap((state) => [
            [`--${state}Text`, ["--textOnStatusControl"]],
            [`--${state}Surface`, [`--${state}Text`]],
          ]),
        ),
        ...Object.fromEntries(
          calloutWashes.map((ground) => [ground, ["--textPrimary"]]),
        ),
        "--segmentPressed": ["--textPrimary"],
        "--accent": ["--textOnAccentControl"],
        "--ai": ["--textOnAi"],
        "--aiChipGround": ["--ai"],
        "--textPrimary": ["--bgPage", "--textInverse"],
      };
      const failures: string[] = [];
      for (const [theme, pal] of Object.entries(themes)) {
        for (const [ground, roles] of Object.entries(carries)) {
          for (const role of roles) {
            const ratio = contrastOf(pal[role], pal[ground]);
            if (ratio < 4.5) {
              failures.push(
                `${theme}: ${role} (${pal[role]}) on ${ground} ` +
                  `(${pal[ground]}) = ${ratio.toFixed(2)}:1, needs 4.5:1`,
              );
            }
          }
        }
      }
      expect(failures.join("\n")).toBe("");
    });

    // An alpha tint has no ground of its own: --accentLight over the page and
    // the same tint over a card are two different colours behind the same text,
    // and the second one is always the worse. So each tinted pair is measured
    // COMPOSITED, over every ground the tint can be painted on.
    it("tinted chips clear AA over every ground they composite on", () => {
      // Every family that tints, each paired with the ink its tint needs: a
      // family left off this list is a contrast pair nothing measures.
      const pairs = [
        ["--accentText", "--accentLight"],
        ["--ai", "--aiLight"],
        ...states.map((state) => [`--${state}Text`, `--${state}Bg`]),
        // --bgChip is the NEUTRAL member, whose ink its family does not fix:
        // it carries whatever the chip's rule sets, so every role that lands
        // on one is measured over it.
        ...chipInks.map((ink) => [ink, "--bgChip"]),
        // A control face is a light wash in dark, so it composites like a tint.
        ["--textPrimary", "--bgControl"],
        ["--accentText", "--bgControl"],
      ] as const;
      const failures: string[] = [];
      for (const [theme, pal] of Object.entries(themes)) {
        for (const [role, tint] of pairs) {
          for (const ground of grounds) {
            const behind = composite(pal[tint], pal[ground]);
            const ratio = contrastOf(pal[role], behind);
            if (ratio < 4.5) {
              failures.push(
                `${theme}: ${role} (${pal[role]}) on ${tint} over ${ground} ` +
                  `= ${behind} = ${ratio.toFixed(2)}:1, needs 4.5:1`,
              );
            }
          }
        }
      }
      expect(failures.join("\n")).toBe("");
    });

    // The AI chip carries words on a pane, and on a pane inside one.
    it("reads the AI ink on its own chip, both themes", () => {
      for (const [theme, pal] of Object.entries(themes)) {
        for (const ground of ["--ladder1Solid", "--ladder2", "--ladder3"]) {
          expect(
            contrastOf(pal["--ai"], composite(pal["--aiChip"], pal[ground])),
            `${theme} on ${ground}`,
          ).toBeGreaterThanOrEqual(4.5);
        }
      }
    });

    // Tinted grounds known to hold a field, named by hand: which box holds a
    // field is a fact of the markup, not of the sheet. The warning strip holds
    // a Select; the AI band holds the Purpose line and the language Select.
    const washedBoxes = [".compose-strip-warning", ".compose-aiband"];
    const composeRules = rulesOf([join(here, "../features/mail/compose.css")]);
    const washOf = (box: string) =>
      composeRules
        .filter((rule) => rule.selector.trim() === box)
        .flatMap((rule) => declaredValues(rule.body, "background"))
        .map((value) => /^var\((--[\w-]+)\)$/.exec(value)?.[1] ?? value);
    const fieldWashes = washedBoxes.flatMap(washOf);

    // WCAG 1.4.11: a control's edge is often all that parts it from its ground.
    // So it holds 3:1 on every ground, bare, hovered or striped, and under its face.
    it("draws a control's border at 3:1 on every ground, both themes", () => {
      for (const box of washedBoxes) {
        expect(washOf(box), `${box} paints no wash`).not.toEqual([]);
      }
      const failures: string[] = [];
      for (const [theme, pal] of Object.entries(themes)) {
        const border = pal["--borderControl"];
        expect(border, `${theme}: --borderControl missing`).toBeDefined();
        for (const ground of [...grounds, "--bgField"]) {
          expect(pal[ground], `${theme}: ${ground} missing`).toBeDefined();
          const rows: [string, string][] = [
            [ground, pal[ground]],
            ...(["hover", "strip"] as const).map((kind): [string, string] => [
              `${kind} over ${ground}`,
              composite(wash(pal, kind), pal[ground]),
            ]),
          ];
          // The field on a wash is filled, so the wash is measured bare.
          const behinds = [
            ...rows.flatMap(([named, painted]): [string, string][] => [
              [named, painted],
              [
                `--bgControl over ${named}`,
                composite(pal["--bgControl"], painted),
              ],
            ]),
            ...fieldWashes.map((tint): [string, string] => [
              `${tint} over ${ground}`,
              composite(pal[tint], pal[ground]),
            ]),
          ];
          for (const [named, behind] of behinds) {
            const ratio = contrastOf(border, behind);
            expect(Number.isFinite(ratio), `${theme}: ${named}`).toBe(true);
            if (ratio < 3) {
              failures.push(
                `${theme}: --borderControl (${border}) on ${named} ` +
                  `= ${ratio.toFixed(2)}:1, needs 3:1`,
              );
            }
          }
        }
      }
      expect(failures.join("\n")).toBe("");
    });

    // The edge is what says a toggle is on (WCAG 1.4.11). A resting one shows
    // its own hairline there, or the ground it lies on.
    it("gives every pressed control one ground, and an edge 3:1 from a resting one, both themes", () => {
      const rules = rulesOf(
        ["filterpills.css", "base.css", "listtable.css", "richtext.css"].map(
          (sheet) => join(here, sheet),
        ),
      );
      const tokenOf = (value: string) =>
        /var\((--[\w-]+)\)/.exec(value)?.[1] ?? value;
      const tokensOf = (selector: string, properties: readonly string[]) =>
        rules
          .filter((rule) => rule.selector === selector)
          .flatMap(({ body }) =>
            properties.flatMap((property) => declaredValues(body, property)),
          )
          .map(tokenOf);
      const resting = [
        ...tokensOf(".filterpill", ["border"]),
        ...tokensOf(".btn-ghost", ["--ghostEdge"]),
      ];
      expect(resting).toHaveLength(2);
      const isPressed = /(?:\[aria-pressed="true"\]|\.lt-pager button\.on)$/;
      const pressed = rules
        .map(({ selector }) => selector)
        .filter((selector) => isPressed.test(selector));
      expect(pressed).toEqual(
        expect.arrayContaining([
          '.filterpill[aria-pressed="true"]',
          '.btn-ghost[aria-pressed="true"]',
          '.lt-vtoggle[aria-pressed="true"]',
          ".lt-pager button.on",
          '.richtext-btn[aria-pressed="true"]',
        ]),
      );
      const failures: string[] = [];
      for (const selector of pressed) {
        const edges = tokensOf(selector, ["border-color", "box-shadow"]);
        expect(edges, `${selector} draws no edge`).not.toEqual([]);
        // A ghost paints its ground through --btnFill.
        expect(
          tokensOf(selector, ["--btnFill", "background"]).filter(
            (ground) => ground !== "--btnFill",
          ),
          `${selector} ground`,
        ).toEqual(["--bgInset"]);
        for (const [theme, pal] of Object.entries(themes)) {
          for (const edge of edges) {
            for (const behind of [...resting, ...grounds]) {
              const ratio =
                edge in pal ? contrastOf(pal[edge], pal[behind]) : 1;
              if (ratio < 3) {
                failures.push(
                  `${theme}: ${selector} ${edge} against ${behind} ` +
                    `= ${ratio.toFixed(2)}:1, needs 3:1`,
                );
              }
            }
          }
        }
      }
      expect(failures.join("\n")).toBe("");
    });

    // Focus doubles a field's edge in width (--focus-field); this ratio is the
    // rest of the signal, so focus never rests on hue alone.
    it("parts a focused field's edge from its resting edge, both themes", () => {
      for (const [theme, pal] of Object.entries(themes)) {
        expect(
          pal["--focusEdge"],
          `${theme}: --focusEdge missing`,
        ).toBeDefined();
        const ratio = contrastOf(pal["--focusEdge"], pal["--borderControl"]);
        expect(
          ratio,
          `${theme}: --focusEdge on --borderControl`,
        ).toBeGreaterThanOrEqual(1.5);
      }
      expect(normalize(light["--focus-field"])).toMatch(
        /^0001pxvar\(--focusedge\),/,
      );
    });
  });

  // The material overlays are the ONLY non-canon literals in this file, and they
  // are here because check-ds-purity.sh excludes tokens.css and nothing else.
  // Pinned so a later "tidy-up" cannot quietly turn them into brand colours.
  it("ships the two material overlays as pure white and pure black", () => {
    expect(normalize(light["--overlayLight"])).toBe("#ffffff");
    expect(normalize(light["--overlayDark"])).toBe("#000000");
  });

  describe("dark palette (data-theme toggle)", () => {
    const dark = parseBlock(tokenDecls, '[data-theme="dark"]');

    it("lifts the accent so it reads on a dark ground", () => {
      expect(normalize(dark["--accent"])).toBe("#48a58f");
    });

    it("overrides only tokens the light theme defines — no orphan knobs", () => {
      for (const name of Object.keys(dark)) {
        expect(light[name], `${name} exists only in dark`).toBeDefined();
      }
    });

    it("pins the dark grounds the ladder is measured from", () => {
      const dark = parseBlock(tokenDecls, '[data-theme="dark"]');
      expect(normalize(dark["--bgPage"])).toBe("#111816");
    });

    // A scrim sets a dialog apart by dimming the page it covers, in both
    // themes. census/rules/overlayscrim.census.ts holds every layer to it.
    it("dims the page behind an overlay in both themes", () => {
      for (const [theme, pal] of Object.entries(themes)) {
        const ground = pal["--bgPage"];
        const covered = composite(pal["--overlayScrim"], ground);
        expect(luminanceOf(covered), theme).toBeLessThan(
          luminanceOf(ground) * 0.6,
        );
      }
    });

    // The two neutrals, pinned in dark because dark is where they diverge most
    // from the light values and where the sweeps read them against near-black.
    it("pins both neutral inks", () => {
      const dark = parseBlock(tokenDecls, '[data-theme="dark"]');
      expect(normalize(dark["--textPrimary"])).toBe("#e1e8e6");
      expect(normalize(dark["--textSecondary"])).toBe("#adb9b6");
    });

    it("keeps the ink field one plate in both themes", () => {
      expect(dark["--bgInkField"]).toBeUndefined();
    });

    // A document nobody stamped — an MCP App view whose host stated no theme —
    // gets its dark palette from the platform-preference arm instead, and two
    // copies of one palette are only one palette for as long as somebody
    // checks. Drift here is invisible in both themes of the SPA, which never
    // reads that arm, and shows up only on the surface nobody has open.
    it("answers a dark platform preference with the same palette as the toggle", () => {
      const preferred = parseBlock(
        tokenDecls,
        ':root:not([data-theme="light"])',
      );
      // Normalized on both sides: the two arms sit at different indents, so the
      // formatter wraps a long value in one and not the other. That is where
      // the line broke, not what the colour is.
      const shape = (block: Record<string, string>) =>
        Object.fromEntries(
          Object.entries(block).map(([name, value]) => [
            name,
            normalize(value),
          ]),
        );
      expect(shape(preferred)).toEqual(shape(dark));
    });

    // The guard is the half that has to keep the SPA exactly as it renders
    // today: a reader who chose light must stay light on a dark operating
    // system, and only this exclusion makes the media arm lose to that choice.
    it("excludes an explicit light choice from the platform arm", () => {
      const arm = tokenDecls.slice(
        tokenDecls.indexOf("@media (prefers-color-scheme: dark)"),
      );
      expect(arm).toContain(':root:not([data-theme="light"])');
    });
  });
});

// brand.css is the derived layer, and "derived" is the whole guarantee: a literal
// there would be a brand colour the spec has never seen, following neither the
// dark-theme accent lift nor any future palette change. Comments are stripped
// first — the file's own header quotes the accent lift's two hex values, and
// documenting the canon is not inventing a colour.
describe("the derived brand layer", () => {
  const brandCss = readFileSync(join(here, "brand.css"), "utf8").replace(
    /\/\*[\s\S]*?\*\//g,
    "",
  );

  it("invents no colour — every value derives from a canonical token", () => {
    const literal = /#[0-9a-fA-F]{3,8}\b|\b(?:rgba?|hsla?|oklch)\(/;
    for (const [index, line] of brandCss.split("\n").entries()) {
      expect(
        literal.test(line),
        `brand.css line ${index + 1} carries a colour literal — derive it from a token`,
      ).toBe(false);
    }
  });

  it("declares every derived token as a color-mix of a token", () => {
    const declarations = [...brandCss.matchAll(/(--[\w-]+)\s*:\s*([^;]+);/g)];
    expect(declarations.length).toBeGreaterThan(0);
    for (const [, name, value] of declarations) {
      expect(value, `${name} is not derived`).toMatch(/color-mix\(/);
      expect(value, `${name} mixes no token`).toMatch(/var\(--/);
    }
  });
});
