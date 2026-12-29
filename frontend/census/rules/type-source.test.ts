// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { parseSource } from "../../scripts/lib/source-tree";
import { stable } from "../../src/format/collate";
import { plantedFindings, srcDir } from "../tree";
import {
  AI_CHIP,
  bareSerifFindings,
  cssFindings,
  fieldClasses,
  fieldFindings,
  inlineFindings,
  RESETS,
  rule,
  serifTokens,
  styledSerifFindings,
  uppercasingFindings,
} from "./type-source.census";

describe("the gate sees what it claims to see", () => {
  const sheet = "src/screens/fixture.css";

  it.each([
    ["font-size", "0.875rem"],
    ["line-height", "1.25rem"],
    ["letter-spacing", "0.02em"],
    ["text-transform", "uppercase"],
  ])("refuses a %s by value and accepts inherit", (property, value) => {
    expect(cssFindings(sheet, `.a { ${property}: ${value}; }`)).toEqual([
      `${sheet}:1: ${property}: ${value}`,
    ]);
    expect(cssFindings(sheet, `.a { ${property}: inherit; }`)).toEqual([]);
  });

  it("lets a reset hand back the platform's casing, and nobody else", () => {
    const declaration = ".a { text-transform: none; }";
    expect(cssFindings(RESETS[0], declaration)).toEqual([]);
    expect(cssFindings(sheet, declaration)).toEqual([
      `${sheet}:1: text-transform: none`,
    ]);
  });

  it("lets a reset stop a footnote ordinal growing its line, and nobody else", () => {
    const neutralised = "sub,\nsup {\n  line-height: 0;\n}";
    expect(cssFindings(RESETS[0], neutralised)).toEqual([]);
    expect(cssFindings(RESETS[1], neutralised)).toEqual([]);
    // Same declaration, same file, a selector that is not sub/sup.
    expect(
      cssFindings(RESETS[0], ".pdigest-ref {\n  line-height: 0;\n}"),
    ).toEqual([`${RESETS[0]}:2: line-height: 0`]);
    // A third element added to the list does not come with it.
    expect(
      cssFindings(RESETS[0], "sub,\nsup,\nspan {\n  line-height: 0;\n}"),
    ).toEqual([`${RESETS[0]}:4: line-height: 0`]);
    // Same selector, a leading of somebody's choosing rather than none.
    expect(
      cssFindings(RESETS[0], "sub,\nsup {\n  line-height: 1.2;\n}"),
    ).toEqual([`${RESETS[0]}:3: line-height: 1.2`]);
    // Same declaration, same selector, a sheet that is not a reset.
    expect(cssFindings(sheet, neutralised)).toEqual([
      `${sheet}:3: line-height: 0`,
    ]);
    // And a rule nested in an @media reads its own selector, not the query's.
    expect(
      cssFindings(
        sheet,
        "@media print {\n  sub {\n    line-height: 0;\n  }\n}",
      ),
    ).toEqual([`${sheet}:3: line-height: 0`]);
  });

  it("lets the AI chip's one rule set its capitals, and nothing beside it", () => {
    const chip = "letter-spacing: 0.02em;\n  text-transform: uppercase;";
    const both = (file: string) => [
      `${file}:2: letter-spacing: 0.02em`,
      `${file}:3: text-transform: uppercase`,
    ];
    const drawn = (selector: string, file: string = AI_CHIP.file) =>
      cssFindings(file, `${selector} {\n  ${chip}\n}`);
    expect(drawn(AI_CHIP.selector)).toEqual([]);
    // Another selector in the same sheet, one listed beside the chip's, one
    // narrower than it, and the chip's own rule in another sheet.
    for (const selector of [
      ".badge",
      ".badge-ai",
      ".badge.badge-ai, .badge-info",
      ".badge.badge-ai > .badge-label",
    ]) {
      expect(drawn(selector), selector).toEqual(both(AI_CHIP.file));
    }
    expect(drawn(AI_CHIP.selector, sheet)).toEqual(both(sheet));
    // The chip's rule, saying anything else by value.
    for (const declaration of [
      "letter-spacing: 0.1em",
      "text-transform: capitalize",
      "font-size: 10px",
      "line-height: 12px",
    ]) {
      expect(
        cssFindings(AI_CHIP.file, `${AI_CHIP.selector} { ${declaration}; }`),
        declaration,
      ).toEqual([`${AI_CHIP.file}:1: ${declaration}`]);
    }
  });

  it("takes the serif's letter space and a return to none", () => {
    for (const value of ["var(--letterSpacingSerif)", "normal"]) {
      expect(cssFindings(sheet, `.a { letter-spacing: ${value}; }`)).toEqual(
        [],
      );
    }
    expect(
      cssFindings(sheet, ".a { letter-spacing: var(--space-1); }"),
    ).toEqual([`${sheet}:1: letter-spacing: var(--space-1)`]);
  });

  describe("a rule that sets the serif", () => {
    const serif = serifTokens(
      `:root {
        --fontFamilySerif: "Aleo";
        --fontAlias: var(--fontPrint);
        --fontPrint: 400 1rem / 1.5rem
          var(--fontFamilySerif);
        --fontBody: 400 1rem var(--fontFamilyBody);
      }`,
    );
    const wears =
      "letter-spacing: var(--letterSpacingSerif); font-feature-settings: var(--fontFeaturesSerif);";
    const bare = (text: string) => bareSerifFindings(sheet, text, serif);

    it("is known by every token built on the family", () => {
      expect([...serif].sort(stable)).toEqual([
        "--fontAlias",
        "--fontFamilySerif",
        "--fontPrint",
      ]);
    });

    it("wears the letter space and the features, there or in a later rule", () => {
      expect(bare(`.a { font: var(--fontPrint); ${wears} }`)).toEqual([]);
      expect(
        bare(
          `.a { font: var(--fontPrint); } .b, .a { ${wears} } .c { font: var(--fontBody); }`,
        ),
      ).toEqual([]);
    });

    it("is refused without them", () => {
      const missing = [
        `${sheet}: .a sets the serif without letter-spacing: var(--letterSpacingSerif)`,
        `${sheet}: .a sets the serif without font-feature-settings: var(--fontFeaturesSerif)`,
      ];
      expect(bare(".a { font: var(--fontAlias); }")).toEqual(missing);
      expect(bare(".a { font-family: var(--fontFamilySerif); }")).toEqual(
        missing,
      );
      expect(bare(`.a { font: var(--fontPrint); } .b { ${wears} }`)).toEqual(
        missing,
      );
    });

    it("is refused where a later font shorthand resets the features", () => {
      expect(
        bare(
          `.a { font: var(--fontPrint); ${wears} }
          @container (inline-size < 20rem) { .a { font: var(--fontAlias); } }`,
        ),
      ).toHaveLength(2);
      expect(bare(`.a { ${wears} font: var(--fontPrint); }`)).toEqual([
        `${sheet}: .a sets the serif without font-feature-settings: var(--fontFeaturesSerif)`,
      ]);
    });

    it("is covered only by a later rule that always applies with it", () => {
      const narrow = "@container (inline-size < 20rem)";
      const face = ".a { font: var(--fontPrint); }";
      expect(bare(`${face} ${narrow} { .a { ${wears} } }`)).toHaveLength(2);
      expect(bare(`${narrow} { ${face} } .a { ${wears} }`)).toEqual([]);
      expect(
        bare(`${narrow} { ${face} } ${narrow} { .a { ${wears} } }`),
      ).toEqual([]);
    });

    it("is known through a name of the sheet's own", () => {
      const named = ".a { --mine: var(--fontPrint); font: var(--mine); }";
      expect(bare(named)).toHaveLength(2);
      expect(bare(".a { --fontPrint: var(--fontAlias); }")).toEqual([]);
    });

    it("matches a selector however it is spaced, and an important value", () => {
      const important = wears.replaceAll(";", " !important;");
      expect(
        bare(
          `.a > :is(.b, .c) { font: var(--fontPrint); }
          .d,\n.a>:is( .b,.c ) { ${important} }`,
        ),
      ).toEqual([]);
      expect(cssFindings(sheet, `.a { ${important} }`)).toEqual([]);
      expect(
        bare(`.a .b { font: var(--fontPrint); } .a.b { ${wears} }`),
      ).toHaveLength(2);
    });

    it("is refused on a style object", () => {
      const styled = (text: string) =>
        styledSerifFindings("src/screens/fixture.tsx", text, serif);
      expect(styled('const s = { font: "var(--fontPrint)" };')).toEqual([
        'src/screens/fixture.tsx:1: font: "var(--fontPrint)" sets the serif on a style object: use a class',
      ]);
      expect(
        styled('const s = { fontFamily: "var(--fontFamilySerif)" };'),
      ).toHaveLength(1);
      expect(styled('const s = { font: "var(--fontBody)" };')).toEqual([]);
      expect(
        styled('const s = { "--fontPrint": "var(--fontAlias)" };'),
      ).toEqual([]);
      expect(
        styled(
          '// never font: "var(--fontPrint)"\nconst s = 1; /* font: "var(--fontPrint)" */',
        ),
      ).toEqual([]);
      expect(
        styled('const u = "https://a.test", s = { font: "var(--fontPrint)" };'),
      ).toHaveLength(1);
    });
  });

  it("takes a type token as a font shorthand and refuses a spelled one", () => {
    expect(cssFindings(sheet, ".a { font: var(--fontBody); }")).toEqual([]);
    expect(cssFindings(sheet, ".a { font: inherit; }")).toEqual([]);
    expect(
      cssFindings(sheet, ".a { font: 400 0.875rem/1.25rem Geist; }"),
    ).toEqual([`${sheet}:1: font: 400 0.875rem/1.25rem Geist`]);
  });

  it("takes a weight token and refuses a spelled weight", () => {
    expect(
      cssFindings(sheet, ".a { font-weight: var(--fontWeightBold); }"),
    ).toEqual([]);
    expect(cssFindings(sheet, ".a { font-weight: 700; }")).toEqual([
      `${sheet}:1: font-weight: 700`,
    ]);
    // A size token is not a weight: it would set the weight to a whole
    // shorthand and compute to nothing.
    expect(cssFindings(sheet, ".a { font-weight: var(--fontBody); }")).toEqual([
      `${sheet}:1: font-weight: var(--fontBody)`,
    ]);
  });

  it("takes the weight a @font-face draws, and no rule beside it", () => {
    const source =
      '@font-face { font-family: "Geist"; font-weight: 700; }\n.a { font-weight: 700; }';
    expect(cssFindings(sheet, source)).toEqual([
      `${sheet}:2: font-weight: 700`,
    ]);
    expect(cssFindings(sheet, "@font-face { font: 700 1rem Geist; }")).toEqual([
      `${sheet}:1: font: 700 1rem Geist`,
    ]);
    expect(
      cssFindings(
        sheet,
        '.a { @font-face { font-family: "Geist"; font-weight: 400; } font-weight: 700; }',
      ),
    ).toEqual([`${sheet}:1: font-weight: 700`]);
  });

  it("reads past a comment without reading it", () => {
    const source = "/* font-size: 13px is wrong */\n.a { font: inherit; }";
    expect(cssFindings(sheet, source)).toEqual([]);
    expect(cssFindings(sheet, "/* a */\n.a { font-size: 13px; }")).toEqual([
      `${sheet}:2: font-size: 13px`,
    ]);
  });

  it("leaves font-family to the face gate", () => {
    expect(
      cssFindings(sheet, ".a { font-family: var(--fontFamilyMono); }"),
    ).toEqual([]);
  });

  const moduleFile = "src/screens/fixture.tsx";
  const uppercased = (text: string) =>
    uppercasingFindings(moduleFile, parseSource(moduleFile, text));

  it.each(["fontSize", "lineHeight", "letterSpacing", "textTransform"])(
    "refuses %s on a style object however it is spelled",
    (property) => {
      const source = `const s = { ${property}: "13px" };`;
      expect(inlineFindings(moduleFile, source)).toEqual([
        `${moduleFile}:1: ${property}: "13px"`,
      ]);
    },
  );

  it("takes a token on a style object and refuses a value", () => {
    expect(
      inlineFindings(moduleFile, 'const s = { font: "var(--fontBody)" };'),
    ).toEqual([]);
    expect(
      inlineFindings(moduleFile, 'const s = { font: "inherit" };'),
    ).toEqual([]);
    expect(
      // A template literal, so the interpolation under test stays text.
      inlineFindings(moduleFile, `const s = { font: "var(\${token})" };`),
    ).toEqual([]);
    expect(
      inlineFindings(moduleFile, 'const s = { font: "13px Geist" };'),
    ).toEqual([`${moduleFile}:1: font: "13px Geist"`]);
    expect(
      inlineFindings(
        moduleFile,
        'const s = { fontWeight: "var(--fontWeightBold)" };',
      ),
    ).toEqual([]);
    expect(
      inlineFindings(moduleFile, 'const s = { fontWeight: "700" };'),
    ).toEqual([`${moduleFile}:1: fontWeight: "700"`]);
  });

  it("catches a style object hoisted out of the element it dresses", () => {
    const source = [
      "const field: CSSProperties = {",
      '  padding: "var(--space-2)",',
      '  fontSize: "13px",',
      "};",
    ].join("\n");
    expect(inlineFindings(moduleFile, source)).toEqual([
      `${moduleFile}:3: fontSize: "13px"`,
    ]);
  });

  it("refuses small caps by every road that draws them", () => {
    for (const declaration of [
      "font-variant-caps: small-caps",
      "font-variant-caps: all-small-caps",
      "font-variant: small-caps",
      "font-variant: common-ligatures petite-caps",
      'font-feature-settings: "smcp" 1',
      'font-feature-settings: "c2sc", "smcp"',
      'font-feature-settings: "pcap"',
    ]) {
      expect(cssFindings(sheet, `.a { ${declaration}; }`), declaration).toEqual(
        [`${sheet}:1: ${declaration.replace(/:\s*/, ": ")}`],
      );
    }
  });

  it("leaves the rest of the font-variant family alone", () => {
    // Tabular figures matter most here: `.t-num` lines up columns of money
    // across the tree.
    for (const declaration of [
      "font-variant-numeric: tabular-nums",
      "font-variant-numeric: normal",
      "font-variant-caps: normal",
      "font-variant-caps: inherit",
      "font-variant: common-ligatures tabular-nums",
      'font-feature-settings: "tnum" 1',
      "font-feature-settings: normal",
    ]) {
      expect(cssFindings(sheet, `.a { ${declaration}; }`), declaration).toEqual(
        [],
      );
    }
  });

  it("leaves fontFamily to the face gate", () => {
    expect(
      inlineFindings(
        moduleFile,
        'const s = { fontFamily: "var(--fontFamilyMono)" };',
      ),
    ).toEqual([]);
  });

  it("catches an uppercased string wherever JSX renders it", () => {
    for (const body of [
      "<span>{name.toUpperCase()}</span>",
      "<span>{name.toLocaleUpperCase(locale)}</span>",
      "<abbr title={code.toUpperCase()} />",
      // Template literals, so the interpolation under test stays text.
      `<span>{\`\${code.toUpperCase()} · ok\`}</span>`,
      `<abbr title={\`\${code.toUpperCase()}\`} />`,
      "<span>{(name.toUpperCase())}</span>",
    ]) {
      const found = uppercased(`const a = ${body};`);
      expect(found.length, body).toBe(1);
      expect(found[0], body).toMatch(/^src\/screens\/fixture\.tsx:1: /);
    }
  });

  it("leaves an uppercased string nobody reads alone", () => {
    // The first is a comparison written inside JSX. The rule asks where the
    // result lands.
    for (const source of [
      'const a = <span>{code.toUpperCase() === want ? "y" : "n"}</span>;',
      "if (a.toUpperCase() === b) { run(); }",
      "const key = name.toUpperCase();",
      "seen.set(code.toUpperCase(), value);",
      "const sorted = rows.sort((a, b) => a.toUpperCase() < b.toUpperCase() ? -1 : 1);",
      "post({ currency: input.trim().toUpperCase() });",
    ]) {
      expect(uppercased(source), source).toEqual([]);
    }
  });
});

describe("a field's text on a touch screen", () => {
  const sheet = "src/screens/fixture.css";
  const tokens = `:root {
      --fontBody: 400 0.875rem / 1.25rem x;
      --fontBodyLarge: 400 1rem / 1.5rem x;
      --fontField: var(--fontBody);
    }
    @media (pointer: coarse) { :root { --fontField: var(--fontBodyLarge); } }`;
  const fields = new Set(["my-field"]);
  const small = (css: string) => fieldFindings(sheet, css, fields, tokens);

  it("refuses a smaller token and an inherited size on an element, a class or an editor", () => {
    for (const selector of [
      ".box input",
      "textarea",
      ".box .my-field",
      ".box [contenteditable]",
    ]) {
      for (const value of ["var(--fontBody)", "inherit"]) {
        expect(small(`${selector} { font: ${value}; }`)).toEqual([
          `${sheet}: ${selector} sets a field's text by font: ${value}`,
        ]);
      }
    }
  });

  it("refuses a font-size on a field, and lets a reset hand one down", () => {
    const css = ".box .my-field { font-size: inherit; }";
    expect(small(css)).toEqual([
      `${sheet}: .box .my-field sets a field's text by font-size: inherit`,
    ]);
    expect(
      fieldFindings(RESETS[0], "input { font-size: inherit; }", fields, tokens),
    ).toEqual([]);
  });

  it("leaves a box to tick and a file button alone", () => {
    for (const selector of [
      'input[type="checkbox"]',
      "input[type=radio]",
      ".my-field::file-selector-button",
    ]) {
      for (const says of ["font: inherit", "font-size: inherit"]) {
        expect(small(`${selector} { ${says}; }`), selector).toEqual([]);
      }
    }
  });

  it("reads a field that only excludes or stands before a box to tick", () => {
    for (const selector of [
      'input:not([type="checkbox"])',
      'input:where(:not([type="checkbox"], [type="radio"]))',
      ".my-field:not([type=radio])",
      ".my-field:has(+ input[type=checkbox])",
    ]) {
      expect(small(`${selector} { font: inherit; }`), selector).toEqual([
        `${sheet}: ${selector} sets a field's text by font: inherit`,
      ]);
      expect(small(`${selector} { font: var(--fontField); }`)).toEqual([]);
    }
  });

  it("takes the field token, a larger one, and any size on what holds no typing", () => {
    expect(small(".my-field { font: var(--fontField); }")).toEqual([]);
    expect(small(".my-field { font: var(--fontBodyLarge); }")).toEqual([]);
    expect(small(".box input + span { font: var(--fontBody); }")).toEqual([]);
    expect(
      small(".my-field { font-weight: var(--fontWeightMedium); }"),
    ).toEqual([]);
  });

  it("reads a field's classes off its element, its component and an editor", () => {
    const source = parseSource(
      "p.tsx",
      'const a = <><input className="one" /><Textarea className={x ? "two" : ""} /><div className="three" contentEditable /><div className="four" /></>;',
    );
    expect(fieldClasses(source)).toEqual(["one", "two", "three"]);
  });

  it("reports a planted small field through its own corpus and visit", () => {
    expect(
      plantedFindings(rule, [
        {
          path: join(srcDir, "screens", "planted.css"),
          area: "src",
          text: ".ask { font: var(--fontBody); }",
        },
        {
          path: join(srcDir, "screens", "planted.tsx"),
          area: "src",
          text: 'const a = <input className="ask" />;',
        },
        {
          path: join(srcDir, "design-system", "tokens.css"),
          area: "src",
          text: tokens,
        },
      ]),
    ).toEqual([
      "src/screens/planted.css: .ask sets a field's text by font: var(--fontBody)",
    ]);
  });
});

describe("the type-source rule", () => {
  it("reports planted type by value through its own corpus and visit", () => {
    expect(
      plantedFindings(rule, [
        {
          path: join(srcDir, "screens", "planted.css"),
          area: "src",
          text: ".a { font-size: 13px; } .b { font: var(--fontPrint); }",
        },
        {
          path: join(srcDir, "screens", "planted.tsx"),
          area: "src",
          text: 'const a = <b style={{ fontWeight: "700" }}>{n.toUpperCase()}</b>;',
        },
        {
          path: join(srcDir, "design-system", "tokens.css"),
          area: "src",
          text: ":root { --fontPrint: 400 13px var(--fontFamilySerif); }",
        },
      ]),
    ).toEqual([
      "src/screens/planted.css:1: font-size: 13px",
      "src/screens/planted.css: .b sets the serif without letter-spacing: var(--letterSpacingSerif)",
      "src/screens/planted.css: .b sets the serif without font-feature-settings: var(--fontFeaturesSerif)",
      'src/screens/planted.tsx:1: fontWeight: "700"',
      "src/screens/planted.tsx:1: n.toUpperCase()",
    ]);
  });
});
