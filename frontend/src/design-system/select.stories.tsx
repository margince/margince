// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Search } from "lucide-react";
import { type CSSProperties, useState } from "react";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { Field } from "./atoms";
import { IconAction } from "./iconaction";
import { MultiSelect, Select, type SelectOption } from "./select";
import { SelectPopup } from "./selectpopup";
import { TAG_TONES } from "./tagpill";
import "./tagpill.css";

/**
 * The select, which is a button and a portalled listbox rather than a native
 * `<select>` — the one control a browser draws for itself, in the platform's own
 * idiom, on a screen built entirely from ours.
 *
 * What these stories are for, in order of what they actually catch: the closed
 * face has to sit on the same baseline as a `TextInput` beside it (the Fields
 * story), the popup has to stay unclipped when the control lives in a toolbar
 * inside a scroller (In A Scroller), and it has to flip above the trigger near
 * the bottom of the window (Near The Bottom). Flip the Theme toolbar to see the
 * dark rendering — every value here is a token, so all of it re-resolves.
 */
const meta = {
  title: "Components/Forms and input/Select",
  subcomponents: { SelectPopup },
  parameters: { layout: "padded" },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

// The tag palette, read from the array the product itself offers rather than
// typed out here: a story that restates the list stops showing the real one the
// first time a tone is added.
const TONES: readonly SelectOption[] = [
  { value: "", label: "No colour" },
  ...TAG_TONES.map((tone) => ({
    value: tone,
    label: tone.charAt(0).toUpperCase() + tone.slice(1),
    adornment: (
      <span className={`tagpill-dot tagpill-dot-${tone}`} aria-hidden />
    ),
  })),
];

const STAGES: readonly SelectOption[] = [
  { value: "qualify", label: "Qualify" },
  { value: "proposal", label: "Proposal" },
  { value: "negotiation", label: "Negotiation" },
  { value: "won", label: "Won" },
  { value: "lost", label: "Lost" },
];

// Long enough that the popup has to scroll rather than grow past the viewport,
// and long enough to hold a real IANA list's worth of near-identical labels.
const ZONES: readonly SelectOption[] = [
  "Europe/Berlin",
  "Europe/Brussels",
  "Europe/Bucharest",
  "Europe/Budapest",
  "Europe/Copenhagen",
  "Europe/Dublin",
  "Europe/Helsinki",
  "Europe/Lisbon",
  "Europe/London",
  "Europe/Madrid",
  "Europe/Oslo",
  "Europe/Paris",
  "Europe/Prague",
  "Europe/Riga",
  "Europe/Rome",
  "Europe/Sofia",
  "Europe/Stockholm",
  "Europe/Tallinn",
  "Europe/Vienna",
  "Europe/Vilnius",
  "Europe/Warsaw",
  "Europe/Zurich",
].map((zone) => ({ value: zone, label: zone }));

// A roster: one short label and the long ones a real workspace carries. A
// narrow trigger shows one name; its list has to show them all.
const CONTACTS: readonly SelectOption[] = [
  { value: "mine", label: "Mine" },
  { value: "kr", label: "Dr. Katharina Reinhardt-Vogel" },
  { value: "jb", label: "Jean-Baptiste Moreau-Lefèvre" },
  { value: "nn", label: "Nguyễn Thị Minh Khai" },
];

const column: CSSProperties = {
  display: "flex",
  flexDirection: "column",
  gap: "var(--space-4)",
  maxWidth: "22rem",
};

/** The control is controlled, so every story owns the value it shows. */
function Demo({
  options,
  start = "",
  label,
  placeholder,
  disabled,
  required,
  hint,
  appearance,
}: Readonly<{
  options: readonly SelectOption[];
  start?: string;
  label: string;
  placeholder?: string;
  disabled?: boolean;
  required?: boolean;
  hint?: string;
  appearance?: "field" | "button";
}>) {
  const [value, setValue] = useState(start);
  return (
    <Field
      label={label}
      labelHidden={appearance === "button"}
      hint={hint}
      required={required}
    >
      {(control) => (
        <Select
          {...control}
          appearance={appearance}
          options={options}
          value={value}
          onChange={setValue}
          placeholder={placeholder}
          disabled={disabled}
        />
      )}
    </Field>
  );
}

export const Default: Story = {
  render: () => (
    <div style={column}>
      <Demo label="Stage" options={STAGES} start="proposal" />
    </div>
  ),
};

/** Nothing chosen yet: the face is the placeholder, and it does not read as a value. */
export const WithPlaceholder: Story = {
  render: () => (
    <div style={column}>
      <Demo
        label="Stage"
        options={STAGES}
        placeholder="Pick a stage"
        required
        hint="A deal has to sit somewhere in the pipeline."
      />
    </div>
  ),
};

/**
 * A short trigger over long options. "Mine" is the chosen value, so the closed
 * face is narrow; every option behind it is a full name.
 *
 * Open it: the face stays narrow, since a trigger that grew with its value
 * would move whatever sits beside it. The list starts at the trigger's left
 * edge and stands at the menu floor, wide enough to tell the names apart.
 */
export const ShortTriggerLongOptions: Story = {
  render: () => (
    <div style={{ ...column, maxWidth: "9rem" }}>
      <Demo label="Viewing" options={CONTACTS} start="mine" />
    </div>
  ),
};

/**
 * The same list on a control at the trailing edge of the page, where the
 * Worklist's own dial sits. There is no room for the floor to the right, so
 * the list grows leftward from the trigger's right edge.
 */
export const GrowsLeftAtTheEdge: Story = {
  render: () => (
    <div style={{ display: "flex", justifyContent: "flex-end" }}>
      <div style={{ ...column, maxWidth: "9rem" }}>
        <Demo label="Viewing" options={CONTACTS} start="mine" />
      </div>
    </div>
  ),
};

// Names longer than a phone's field, as a team chat's channels run.
const CONVERSATIONS: readonly SelectOption[] = [
  { value: "general", label: "#general" },
  {
    value: "escalations",
    label: "#customer-success-escalations-europe-and-asia-pacific",
  },
  {
    value: "renewals",
    label: "#renewals-and-expansion-north-america-enterprise",
  },
];

/**
 * A phone, with a field as wide as the page over names longer than it, and
 * two triggers too narrow to hold a name. The wide list keeps its trigger's
 * edges and wraps the long names. A narrow one takes the menu floor from its
 * trigger's left edge, or from its right edge at the end of the row.
 */
export const AtPhoneWidth: Story = {
  parameters: { layout: "fullscreen" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: () => (
    <div style={{ ...column, maxWidth: "none", padding: "var(--padCard)" }}>
      <Demo label="Conversation" options={CONVERSATIONS} start="general" />
      <div style={{ maxWidth: "9rem" }}>
        <Demo label="Viewing" options={CONTACTS} start="mine" />
      </div>
      <div style={{ alignSelf: "flex-end", inlineSize: "9rem" }}>
        <Demo label="Owner" options={CONTACTS} start="mine" />
      </div>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the list hangs from its trigger's edges one gap below
    const canvas = within(canvasElement);
    const page = within(canvasElement.ownerDocument.body);
    const tokens = getComputedStyle(canvasElement);
    const gap = Number.parseFloat(tokens.getPropertyValue("--space-1"));
    const floor = Number.parseFloat(
      tokens.getPropertyValue("--menuMinInlineSize"),
    );
    const viewEnd = document.documentElement.clientWidth - 8;
    const open = async (name: string) => {
      const trigger = canvas.getByRole("combobox", { name });
      await userEvent.click(trigger);
      const list = await page.findByRole("listbox");
      const cut = [...list.querySelectorAll(".select-option-label")].filter(
        (label) => label.scrollWidth > label.clientWidth,
      );
      const box = {
        trigger: trigger.getBoundingClientRect(),
        list: list.getBoundingClientRect(),
        cut: cut.length,
      };
      await expect(box.list.top - box.trigger.bottom).toBeCloseTo(gap, 0);
      await expect(box.list.left).toBeGreaterThanOrEqual(0);
      await expect(box.list.right).toBeLessThanOrEqual(viewEnd);
      await expect(box.cut).toBe(0);
      return box;
    };
    const close = async () => {
      await userEvent.keyboard("{Escape}");
      await waitFor(() => expect(page.queryByRole("listbox")).toBeNull());
    };

    const wide = await open("Conversation");
    await expect(wide.list.left).toBeCloseTo(wide.trigger.left, 0);
    await expect(wide.list.right).toBeCloseTo(wide.trigger.right, 0);
    await close();

    const narrow = await open("Viewing");
    await expect(narrow.list.left).toBeCloseTo(narrow.trigger.left, 0);
    await expect(narrow.list.width).toBeCloseTo(floor, 0);
    await close();

    const atTheEnd = await open("Owner");
    await expect(atTheEnd.list.right).toBeCloseTo(atTheEnd.trigger.right, 0);
    await expect(atTheEnd.list.width).toBeCloseTo(floor, 0);
  },
};

export const AtPhoneWidthDark: Story = {
  ...AtPhoneWidth,
  globals: { viewport: { value: "phone" }, theme: "dark" },
};

/** A list past the popup's height cap, which then scrolls inside its own box. */
export const LongList: Story = {
  render: () => (
    <div style={column}>
      <Demo label="Time zone" options={ZONES} start="Europe/Berlin" />
    </div>
  ),
};

/**
 * A list of twelve or more opens with a box on top. Typing part of a name or
 * email narrows the rows; arrows and Enter still pick from what is left.
 */
export const FilteredLongList: Story = {
  render: () => (
    <div style={column}>
      <Demo label="Time zone" options={ZONES} start="Europe/Berlin" />
    </div>
  ),
  play: async ({ canvasElement }) => {
    // state: the list narrows only to words typed into its filter box
    const canvas = within(canvasElement);
    await userEvent.click(canvas.getByRole("combobox", { name: "Time zone" }));
    const page = within(canvasElement.ownerDocument.body);
    await userEvent.keyboard("buda");
    await waitFor(() => expect(page.getAllByRole("option")).toHaveLength(1));
  },
};

export const Disabled: Story = {
  render: () => (
    <div style={column}>
      <Demo label="Stage" options={STAGES} start="won" disabled />
      <Demo
        label="Stage"
        options={STAGES}
        placeholder="Pick a stage"
        disabled
      />
    </div>
  ),
};

/**
 * A choice this workspace cannot make right now stays LISTED and stays readable —
 * that it exists is information — but it takes no hover highlight, the keyboard
 * steps over it, and a click on it does nothing.
 */
export const DisabledOption: Story = {
  render: () => (
    <div style={column}>
      <Demo
        label="Stage"
        start="qualify"
        options={[
          { value: "qualify", label: "Qualify" },
          { value: "proposal", label: "Proposal" },
          { value: "won", label: "Won — needs an approval", disabled: true },
        ]}
      />
    </div>
  ),
};

/**
 * An option whose label is not in the page's language declares its own, through
 * `lang` — WCAG 2.2 AA 3.1.2 (Language of Parts). The language picker in
 * Settings → Account is the case: the names are proper nouns and stay
 * untranslated, so without the attribute a screen reader reads "Tiếng Việt" with
 * the phonemes of whichever locale the page is on. Nothing is visible here — the
 * whole effect is audible — so read it in the DOM: each option's label span and
 * the trigger face carry the tag. An option already in the page's language, like
 * the last one, declares nothing.
 */
export const OptionsInOtherLanguages: Story = {
  render: () => (
    <div style={column}>
      <Demo
        label="Language"
        start="vi"
        options={[
          { value: "en", label: "English", lang: "en" },
          { value: "de", label: "Deutsch", lang: "de" },
          { value: "vi", label: "Tiếng Việt", lang: "vi" },
          { value: "auto", label: "Match my browser" },
        ]}
      />
    </div>
  ),
};

/**
 * The case the whole positioning design exists for. `.scroll` in app/shell.css is
 * `overflow-y: auto; position: relative`, and most of these controls sit in a
 * toolbar inside it — an absolutely positioned popup is clipped by that box and
 * scrolls away from its own trigger. Open the select, then scroll the frame: the
 * popup stays on the trigger and closes once the trigger is gone.
 */
export const InAScroller: Story = {
  render: () => (
    <div
      style={{
        height: "180px",
        overflowY: "auto",
        border: "1px solid var(--borderSubtle)",
        borderRadius: "var(--r-sm)",
        padding: "var(--space-3)",
        position: "relative",
      }}
    >
      <div style={{ ...column, paddingBottom: "var(--space-6)" }}>
        <Demo label="Stage" options={STAGES} start="proposal" />
        <p className="t-caption">
          Scroll this frame with the list open — the popup follows its trigger
          and is never clipped by this box.
        </p>
        <div style={{ height: "320px" }} />
      </div>
    </div>
  ),
};

/** No room below, so the popup opens upwards instead of off the window. */
export const NearTheBottom: Story = {
  parameters: { layout: "fullscreen" },
  render: () => (
    <div
      style={{
        minHeight: "100vh",
        display: "flex",
        alignItems: "flex-end",
        padding: "var(--space-4)",
      }}
    >
      <div style={column}>
        <Demo label="Time zone" options={ZONES} start="Europe/Vienna" />
      </div>
    </div>
  ),
};

/** The dark rendering, pinned as its own story rather than left to the toolbar. */
export const Dark: Story = {
  globals: { theme: "dark" },
  render: () => (
    <div style={column}>
      <Demo label="Stage" options={STAGES} start="proposal" />
      <Demo label="Time zone" options={ZONES} placeholder="Pick a zone" />
    </div>
  ),
};

/**
 * The same control worn as a filled button: the record header's lifecycle
 * stage, the one value a reader sets on an account, beside its name. The box is
 * the Button's own (`--controlHeight`), the list and the keyboard are the
 * Select's. Its face is the value, so the field's label is for assistive tech.
 */
export const AsAButton: Story = {
  render: () => (
    <div style={column}>
      <Demo
        label="Lifecycle"
        options={STAGES}
        start="proposal"
        appearance="button"
      />
    </div>
  ),
};

/** The button appearance in the dark theme, where the accent fill lifts. */
export const AsAButtonDark: Story = {
  globals: { theme: "dark" },
  render: () => (
    <div style={column}>
      <Demo
        label="Lifecycle"
        options={STAGES}
        start="proposal"
        appearance="button"
      />
    </div>
  ),
};

const CUTS: readonly SelectOption[] = [
  { value: "all", label: "All activity" },
  { value: "email", label: "Emails" },
  { value: "meeting", label: "Meetings" },
  { value: "changes", label: "Field changes" },
];

function CardHeadFilter() {
  const [cut, setCut] = useState("all");
  return (
    <div
      style={{ display: "flex", alignItems: "center", gap: "var(--space-2)" }}
    >
      <IconAction label="Search history" icon={<Search aria-hidden />} />
      <div style={{ inlineSize: "9rem" }}>
        <Select
          appearance="compact"
          aria-label="History"
          options={CUTS}
          value={cut}
          onChange={setCut}
        />
      </div>
    </div>
  );
}

/**
 * The compact face: the field's box on the button height, for a view filter in
 * a card head. It stands as tall as the `IconAction` beside it, and it is not
 * the filled button a record's one value wears.
 */
export const Compact: Story = {
  render: () => <CardHeadFilter />,
  play: async ({ canvasElement }) => {
    // browser: layout, the filter stands as tall as the icon button beside it
    const canvas = within(canvasElement);
    const filter = canvas.getByRole("combobox", { name: "History" });
    const search = canvas.getByRole("button", { name: "Search history" });
    await expect(filter.getBoundingClientRect().height).toBe(
      search.getBoundingClientRect().height,
    );
  },
};

/** The compact face in the dark theme. */
export const CompactDark: Story = {
  globals: { theme: "dark" },
  render: () => <CardHeadFilter />,
};

function BusyPickers() {
  const [deal, setDeal] = useState("proposal");
  return (
    <div style={column}>
      <div style={{ inlineSize: "12rem" }}>
        <Select
          appearance="compact"
          aria-label="Deal"
          aria-busy
          options={STAGES}
          value={deal}
          onChange={setDeal}
        />
      </div>
      <Field label="Stage">
        {(control) => (
          <Select
            {...control}
            aria-busy
            options={STAGES}
            value={deal}
            onChange={setDeal}
          />
        )}
      </Field>
    </div>
  );
}

/**
 * A pick whose write has not answered. The compact and field faces turn the
 * busy mark where the chevron was, and still open for another pick.
 */
export const Busy: Story = {
  render: () => <BusyPickers />,
};

export const BusyDark: Story = {
  globals: { theme: "dark" },
  render: () => <BusyPickers />,
};

// The page size on a phone. The face says the number, and the list and the
// box's name say what it counts.
const PAGE_SIZE_OPTIONS: readonly SelectOption[] = [25, 50, 100].map(
  (size) => ({
    value: String(size),
    label: `${size} per page`,
    faceLabel: String(size),
  }),
);

function PageSizeSelect() {
  const [value, setValue] = useState("25");
  return (
    <Select
      aria-label="Rows per page"
      value={value}
      onChange={setValue}
      options={PAGE_SIZE_OPTIONS}
    />
  );
}

/** A face shorter than the label: `faceLabel` on each option. */
export const ShortFace: Story = {
  render: PageSizeSelect,
};

/**
 * An option can carry a mark before its label. The tag picker's colour dots are
 * the case this exists for, where the swatch IS what a reader picks by and the
 * label only names it.
 *
 * Two renders to look at, because they are two different paths: the mark in the
 * open list, and the same mark repeated on the CLOSED face, which is what tells
 * a reader which one they chose once the list is shut. "No colour" carries none,
 * so a list mixing marked and bare options has to stay legible too.
 */
export const WithAdornments: Story = {
  render: () => (
    <div style={column}>
      <Demo label="Colour" options={TONES} start="rose" />
      <Demo label="Colour" options={TONES} placeholder="Pick a colour" />
    </div>
  ),
};

/** The same list on a dark ground. The tag tones carry their own dark values,
 * so each dot has to stay tellable from its neighbours in both themes. */
export const AdornmentsDark: Story = {
  globals: { theme: "dark" },
  render: () => (
    <div style={column}>
      <Demo label="Colour" options={TONES} start="violet" />
    </div>
  ),
};

function MultiDemo({
  options,
  start = [],
  label,
  placeholder,
}: Readonly<{
  options: readonly SelectOption[];
  start?: readonly string[];
  label: string;
  placeholder?: string;
}>) {
  const [values, setValues] = useState<string[]>([...start]);
  return (
    <Field label={label}>
      {(control) => (
        <MultiSelect
          {...control}
          options={options}
          values={values}
          onChange={setValues}
          placeholder={placeholder}
        />
      )}
    </Field>
  );
}

/**
 * The multi-value sibling: a pick TOGGLES membership and the list stays open,
 * so choosing three of thirty options is three clicks. The closed face reads
 * the chosen labels in option order and ellipsizes past the field's width —
 * open the long-vocabulary field to see the checks against a list a checkbox
 * group would have drawn as a page of its own.
 */
export const Multi: Story = {
  render: () => (
    <div style={column}>
      <MultiDemo
        label="Stages"
        options={STAGES}
        start={["qualify", "proposal"]}
      />
      <MultiDemo label="Time zones" options={ZONES} placeholder="Not set" />
    </div>
  ),
};

/** The multi face and its checks on a dark ground. */
export const MultiDark: Story = {
  globals: { theme: "dark" },
  render: () => (
    <div style={column}>
      <MultiDemo
        label="Stages"
        options={STAGES}
        start={["qualify", "won", "lost"]}
      />
    </div>
  ),
};
