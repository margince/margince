// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { CSSProperties } from "react";
import { identifierNumber } from "../format/format";
import { Button } from "./button";
import * as LINE_ICONS from "./icons";
import {
  CheckCircleFilled,
  ErrorFilled,
  InfoFilled,
  Lightbulb2Filled,
  WarningFilled,
} from "./materialsymbols";
import {
  specimenColumn,
  specimenIntro,
  specimenNote,
  specimenToken,
} from "./tokenspecimen";

/**
 * Two sources. Material Symbols Rounded (filled, weight 500) for a status or
 * tone mark that stands alone; the line icons of `icons/` in controls and verbs.
 * `check-icon-glyph.sh` refuses an emoji or a pictographic character in
 * rendered code. Both draw on `currentColor`, so a glyph takes the ink of
 * whatever it sits in and follows the theme without an asset of its own.
 */
const meta = {
  title: "Foundations/Iconography",
  parameters: { layout: "padded" },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

const row: CSSProperties = {
  display: "flex",
  flexWrap: "wrap",
  alignItems: "flex-end",
  gap: "var(--space-8)",
};
const item: CSSProperties = {
  display: "flex",
  flexDirection: "column",
  alignItems: "flex-start",
  gap: "var(--space-2)",
};
const controlSized: CSSProperties = {
  inlineSize: "var(--controlIcon)",
  blockSize: "var(--controlIcon)",
};
const column: CSSProperties = { maxWidth: "720px" };

const { Info, Search } = LINE_ICONS;

const SIZES: ReadonlyArray<Readonly<{ size: number; note: string }>> = [
  { size: 12, note: "A sort arrow in a column head" },
  { size: 14, note: "The overflow ellipsis in a list row" },
  { size: 15, note: "The top bar's search" },
  { size: 24, note: "The library's default, which no control uses" },
];

/**
 * A control sizes its own icon. `.btn`, `.iconbtn` and `.link-button` set the
 * glyph to `--controlIcon` in CSS, because the library's own default is 24px
 * and the label beside it is not. The caller passes no `size`, so a verb's mark
 * cannot drift a pixel off the verb beside it. A call site that does pass one
 * is a dense row or an inline mark, drawn between 12 and 15.
 */
export const SizesAndStroke: Story = {
  name: "Sizes and stroke",
  render: () => (
    <div className={specimenColumn} style={column}>
      <p className={specimenIntro}>
        A control sizes its own icon, so the caller passes no size and a verb's
        mark cannot drift off the verb beside it. --controlIcon is 16px because
        the library's default is 24px and the label beside it is not. A dense
        row or inline mark may pass its own size between 12 and 15.
      </p>
      <div style={row}>
        <div style={item}>
          <Search style={controlSized} aria-hidden />
          <code className={specimenToken}>--controlIcon</code>
          <span className={specimenNote}>What a control draws</span>
        </div>
        {SIZES.map(({ size, note }) => (
          <div key={size} style={item}>
            <Search size={size} aria-hidden />
            <code className={specimenToken}>size={identifierNumber(size)}</code>
            <span className={specimenNote}>{note}</span>
          </div>
        ))}
      </div>
      <p className={specimenNote}>
        Stroke is the library's 2 unless a call site says otherwise. Where one
        does, it is 1.5 to 1.8, which suits a glyph set small beside text.
      </p>
      <div style={row}>
        {[1.5, 1.8, 2].map((stroke) => (
          <div key={stroke} style={item}>
            <Search style={controlSized} strokeWidth={stroke} aria-hidden />
            <code className={specimenToken}>
              strokeWidth={identifierNumber(stroke)}
            </code>
          </div>
        ))}
      </div>
    </div>
  ),
};

const INKS: ReadonlyArray<Readonly<{ token: string; usage: string }>> = [
  {
    token: "--textPrimary",
    usage: "Carries: a glyph that is itself the content.",
  },
  {
    token: "--textSecondary",
    usage: "Supports: the quiet glyph beside a label.",
  },
  { token: "--accentText", usage: "Brand and primary action." },
  {
    token: "--aiText",
    usage: "A machine did this. Indigo is a claim about provenance.",
  },
  { token: "--infoText", usage: "Information, and work in flight." },
  { token: "--successText", usage: "A favourable outcome." },
  { token: "--warningText", usage: "Caution before the fact." },
  { token: "--dangerText", usage: "The serious or irreversible one." },
  { token: "--discoveryText", usage: "What is new to this reader." },
];

/**
 * An icon is the ink of its container, so it is coloured by setting `color`
 * and never by a fill of its own. Use the Text token of a state: it was walked
 * until it clears 4.5:1 on every ground it lands on, where the base hue is
 * tuned to be seen at a dot's size. Colour is never the only signal, so the
 * words still say what the glyph means.
 */
export const Color: Story = {
  render: () => (
    <div className={specimenColumn} style={column}>
      <p className={specimenIntro}>
        An icon is the ink of its container, so colour it by setting the text
        colour and never with a fill of its own. Use a Text token: it was walked
        until it clears 4.5:1 where the base hue is tuned to be seen at a dot's
        size. Colour is never the only signal, so the words still say what the
        glyph means.
      </p>
      {INKS.map(({ token, usage }) => (
        <div key={token} style={{ ...row, alignItems: "center" }}>
          <Info
            style={{ ...controlSized, color: `var(${token})` }}
            aria-hidden
          />
          <code className={specimenToken}>{token}</code>
          <span className={specimenNote}>{usage}</span>
        </div>
      ))}
    </div>
  ),
};

const tile: CSSProperties = {
  display: "flex",
  flexDirection: "column",
  alignItems: "center",
  gap: "var(--space-1)",
  padding: "var(--space-2)",
  minInlineSize: 0,
  background: "var(--bgElevated)",
  border: "1px solid var(--borderSubtle)",
  borderRadius: "var(--r-sm)",
  color: "var(--textPrimary)",
};
const tileName: CSSProperties = {
  font: "var(--fontBodySmall)",
  maxInlineSize: "100%",
  overflow: "hidden",
  textOverflow: "ellipsis",
  whiteSpace: "nowrap",
};

/** Each drawing once, with every name it goes by. */
const DRAWINGS = [
  ...Map.groupBy(Object.entries(LINE_ICONS), ([, Icon]) => Icon),
].map(([Icon, named]) => ({ Icon, names: named.map(([name]) => name) }));

/**
 * Every line icon of the product, at 24px. Each stands in a button here, so
 * hovering one, or reaching it with Tab, plays its motion as a control would.
 * Where one drawing has several names the tile lists them: a verb keeps the
 * name that says what it means.
 */
export const Library: Story = {
  render: () => (
    <div className={specimenColumn} style={column}>
      <p className={specimenIntro}>
        Every line icon in the product. Hover one or tab to it to see it move:
        an icon plays once, for --dur-icon, as the answer to the control around
        it, and stands still everywhere else. Search here before drawing
        anything new, and pick one glyph per verb.
      </p>
      <div
        style={{
          display: "grid",
          gridTemplateColumns: "repeat(auto-fill, minmax(112px, 1fr))",
          gap: "var(--space-2)",
          maxWidth: "960px",
        }}
      >
        {DRAWINGS.map(({ Icon, names }) => (
          <button key={names[0]} type="button" style={tile}>
            <Icon />
            {names.map((name) => (
              <span key={name} style={tileName} title={name}>
                {name}
              </span>
            ))}
          </button>
        ))}
      </div>
    </div>
  ),
};

/**
 * What sets an icon off. A control plays its own icon. A card that is one link
 * carries `data-icons-still`, so passing over it moves nothing, while the
 * button inside it still answers. A refused control stays still.
 */
export const Motion: Story = {
  render: () => (
    <div className={specimenColumn} style={column}>
      <p className={specimenIntro}>
        Hover each, or move through them with Tab. Reduced motion stops all of
        them, and a touch starts none.
      </p>
      <div style={row}>
        <Button>
          <LINE_ICONS.Mail aria-hidden /> A control plays
        </Button>
        <Button reason="Nobody to write to">
          <LINE_ICONS.Mail aria-hidden /> A refused one does not
        </Button>
      </div>
      <a href="#/deals" data-icons-still style={tile}>
        <LINE_ICONS.Handshake aria-hidden />
        <span style={tileName}>A card that is one link stays still</span>
      </a>
    </div>
  ),
};

const STATUS_MARKS = {
  InfoFilled,
  WarningFilled,
  ErrorFilled,
  CheckCircleFilled,
  Lightbulb2Filled,
};

/**
 * The filled marks a status or a tone stands on, from Material Symbols Rounded
 * at weight 500. They are SVG files beside `materialsymbols.tsx`, which says how
 * to add one.
 */
export const StatusMarks: Story = {
  name: "Status marks",
  render: () => (
    <div className={specimenColumn} style={column}>
      <p className={specimenIntro}>
        A status or tone mark that stands alone is a filled Material symbol:
        Rounded, weight 500, an SVG file kept in the design system. Each takes
        size the way a line icon does, so one can stand in for the other. Shown
        at 24px.
      </p>
      <div
        style={{
          display: "grid",
          gridTemplateColumns: "repeat(auto-fill, minmax(112px, 1fr))",
          gap: "var(--space-2)",
          maxWidth: "960px",
        }}
      >
        {Object.entries(STATUS_MARKS).map(([name, Mark]) => (
          <div key={name} style={tile}>
            <Mark size={24} />
            <span style={tileName} title={name}>
              {name}
            </span>
          </div>
        ))}
      </div>
    </div>
  ),
};

/**
 * The rules, each with the thing that holds it.
 */
export const UsageRules: Story = {
  name: "Usage rules",
  render: () => (
    <div className={specimenColumn} style={column}>
      <p className={specimenIntro}>
        Icons stay consistent when the control owns its glyph: its size, its
        name and its colour. The rules below follow from that.
      </p>
      <ul
        className={`${specimenNote} ${specimenColumn}`}
        style={{ ...column, paddingInlineStart: "var(--space-4)" }}
      >
        <li>
          A status or tone mark that stands alone is a filled Material symbol,
          from <code>materialsymbols.tsx</code>, except the{" "}
          <code>SparksMark</code> that marks AI. A line icon in a control or a
          verb comes from <code>icons/</code>. No emoji, no pictographic
          character, no image standing in for a glyph.
        </li>
        <li>
          Mark a decorative glyph <code>aria-hidden</code>. The accessible name
          belongs to the control that carries it.
        </li>
        <li>
          Let the control size its icon. A <code>Button</code> passes no{" "}
          <code>size</code>.
        </li>
        <li>
          An icon-only verb is an <code>IconAction</code>, and only where the
          glyph is the verb: mail, phone, calendar, pencil, link, the overflow
          ellipsis. A verb whose consequence must be read first keeps its words.
        </li>
        <li>
          Every item in an overflow menu leads with the glyph of its verb from{" "}
          <code>ACTION_ICONS</code>, or none does.
        </li>
        <li>
          The sparks mark an agent, and they are always drawn solid. In the slot
          of a line icon the mark is <code>SparksGlyph</code>, which keeps the
          slot's box and draws itself smaller inside it. Indigo glyphs mean a
          machine did it, and nothing a human wrote wears one.
        </li>
        <li>
          A card or a row that is one link carries <code>data-icons-still</code>
          , so passing over it moves no icon.
        </li>
        <li>
          Colour a glyph with a text token and let the words say the meaning.
        </li>
      </ul>
    </div>
  ),
};
