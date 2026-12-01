// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { type CSSProperties, useState } from "react";
import { userEvent, within } from "storybook/test";
import { mailbox } from "../format/contacturi";
import { Button, Field } from "./atoms";
import { DateInput } from "./dateinput";
import {
  TokenInput,
  TokenList,
  type TokenParse,
  type TokenSuggestion,
} from "./tokeninput";

/**
 * The two value controls a typed filter clause needs and the design system did
 * not have: a set of short values for the `in` operator, and a date for the
 * ordered comparisons.
 *
 * What these stories are for, in order of what they catch: the token frame has to
 * GROW as tokens wrap (it reads `.input`, which is a single-line height, so the
 * override is load-bearing and a regression is invisible until the second row
 * clips), the token and the date box have to sit on the same baseline as a
 * `TextInput` beside them, and both have to read correctly in dark — every value
 * here is a token, so all of it re-resolves.
 */
const meta = {
  title: "Components/Forms and input/Value inputs",
  parameters: { layout: "padded" },
} satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

// English, as a story has no catalog; a screen passes `tokenInput.remove`.
const removeLabel = (value: string) => `Remove ${value}`;

const column: CSSProperties = {
  display: "flex",
  flexDirection: "column",
  gap: "var(--space-4)",
  maxWidth: "26rem",
};

/** Controlled, so each story owns the values it shows. */
function TokenDemo({
  start = [],
  label,
  placeholder,
  disabled,
  hint,
  suggestions,
  offerFor,
}: Readonly<{
  start?: readonly string[];
  label: string;
  placeholder?: string;
  disabled?: boolean;
  hint?: string;
  suggestions?: readonly TokenSuggestion[];
  offerFor?: (typed: string) => readonly TokenSuggestion[];
}>) {
  const [values, setValues] = useState<readonly string[]>(start);
  return (
    <Field label={label} hint={hint}>
      {(control) => (
        <TokenInput
          {...control}
          values={values}
          onChange={setValues}
          suggestions={suggestions}
          offerFor={offerFor}
          removeLabel={removeLabel}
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
      <TokenDemo
        label="Region is any of"
        start={["DE", "AT", "CH"]}
        hint="Enter or comma commits a value; Backspace on an empty box removes the last."
      />
    </div>
  ),
};

/** Nothing entered yet: the placeholder shows, and hides once a token exists. */
export const Empty: Story = {
  render: () => (
    <div style={column}>
      <TokenDemo label="Region is any of" placeholder="DE, AT, CH" />
    </div>
  ),
};

/**
 * Some values marked for the reader: a refused send names two of the
 * recipients, and their chips take the warning tint, in light and dark.
 */
export const Marked: Story = {
  render: () => <MarkedDemo />,
};

export const MarkedDark: Story = {
  globals: { theme: "dark" },
  render: () => <MarkedDemo />,
};

function MarkedDemo() {
  const [values, setValues] = useState<readonly string[]>([
    "anna@acme.test",
    "ben@acme.test",
    "cara@acme.test",
  ]);
  return (
    <div style={column}>
      <Field label="To">
        {(control) => (
          <TokenInput
            {...control}
            values={values}
            onChange={setValues}
            removeLabel={removeLabel}
            marked={{
              values: new Set(["anna@acme.test", "cara@acme.test"]),
              label: "named in the warning",
            }}
          />
        )}
      </Field>
    </div>
  );
}

/**
 * A small control inside each token, before its remove button: the composer
 * puts a recipient's country there.
 */
export const WithAside: Story = {
  render: () => <AsideDemo />,
};

export const WithAsideDark: Story = {
  globals: { theme: "dark" },
  render: () => <AsideDemo />,
};

function AsideDemo() {
  const [values, setValues] = useState<readonly string[]>([
    "anna@acme.test",
    "ben@acme.test",
  ]);
  return (
    <div style={column}>
      <Field label="To">
        {(control) => (
          <TokenInput
            {...control}
            values={values}
            onChange={setValues}
            removeLabel={removeLabel}
            aside={(value) => (
              <Button variant="link" aria-label={`Country for ${value}`}>
                DE
              </Button>
            )}
          />
        )}
      </Field>
    </div>
  );
}

/**
 * Enough tokens to wrap. This is the case the frame's `height: auto` exists for:
 * `.input` declares a single-line height, so without the override the second row
 * is clipped and the tokens a reader added appear to have vanished.
 */
export const Wrapping: Story = {
  render: () => (
    <div style={column}>
      <TokenDemo
        label="Industry is any of"
        start={[
          "Automotive",
          "Mechanical engineering",
          "Logistics",
          "Pharmaceuticals",
          "Renewables",
          "Construction",
        ]}
      />
    </div>
  ),
};

/**
 * Values the record knows by name: a committed address reads as its contact,
 * with the address dimmed after it. A typed value with no suggestion stays bare.
 */
export const Named: Story = {
  render: () => (
    <div style={column}>
      <TokenDemo
        label="To"
        start={["sabine.mayer@straight.example", "someone@else.example"]}
        suggestions={[
          {
            value: "sabine.mayer@straight.example",
            label: "Sabine Mayer",
            hint: "sabine.mayer@straight.example",
          },
        ]}
      />
    </div>
  ),
};

export const Disabled: Story = {
  render: () => (
    <div style={column}>
      <TokenDemo label="Region is any of" start={["DE", "AT"]} disabled />
    </div>
  ),
};

/**
 * The date control beside a token input and a plain field, which is how a clause
 * row actually renders them — the three closed faces have to agree on height and
 * baseline or the row reads as three different fields.
 */
export const DateBesideTokens: Story = {
  render: () => (
    <div style={column}>
      <Field label="Last emailed before">
        {(control) => <DateInput {...control} defaultValue="2026-07-18" />}
      </Field>
      <TokenDemo label="Region is any of" start={["DE", "AT"]} />
    </div>
  ),
};

/** The dark rendering, pinned as its own story rather than left to the toolbar. */
export const Dark: Story = {
  globals: { theme: "dark" },
  render: () => (
    <div style={column}>
      <TokenDemo label="Region is any of" start={["DE", "AT", "CH"]} />
      <Field label="Last emailed before">
        {(control) => <DateInput {...control} defaultValue="2026-07-18" />}
      </Field>
    </div>
  ),
};

/**
 * The set WITHOUT the text box — the shape a picker fills. Two states on one
 * canvas, because they are the two a caller ships: a set somebody can edit, and
 * the same set shown to a reader who may only look at it.
 */
export const ListWithoutAField: Story = {
  render: () => (
    <div style={column}>
      <TokenList
        items={[
          { id: "8801", label: "Chi Mai" },
          { id: "8802", label: "Anh Tuan" },
          { id: "8803", label: "Nguyễn Bá Dũng" },
        ]}
        removeLabel={(item) => `Take ${item.label} off the list`}
        onRemove={() => {}}
      />
      <TokenList
        items={[{ id: "8801", label: "Chi Mai" }]}
        removeLabel={(item) => `Take ${item.label} off the list`}
      />
    </div>
  ),
};

/** The contacts a composer's To line offers. A label the reader recognises over a
 *  value they would have to remember, which is the whole reason the list helps. */
const CONTACTS: readonly TokenSuggestion[] = [
  { value: "dana@nordwand.example", label: "Dana Ellwanger", hint: "Nordwand" },
  { value: "milo@nordwand.example", label: "Milo Fenn", hint: "Nordwand" },
  {
    value: "r.sattler@nordwand.example",
    label: "Rike Sattler",
    hint: "Nordwand",
  },
  {
    value: "kontakt@hochbau-weiss.example",
    label: "Hochbau Weiß",
    hint: "Account",
  },
];

/**
 * The field OFFERING a vocabulary — the composer's To line, where the addresses
 * already on the record are help and a stranger's address is still typeable.
 *
 * The two things to look at: a token already committed leaves the list (the set
 * is what it is, and offering back what is standing in front of the reader is
 * help that isn't), and the popup is as wide as the FIELD rather than as the box
 * left over beside the tokens.
 */
export const Offering: Story = {
  render: () => (
    <div style={column}>
      <TokenDemo
        label="To"
        start={["dana@nordwand.example"]}
        suggestions={CONTACTS}
        placeholder="name@example.com"
        hint="Type a name or an address. The list is help — an address nobody has on file still commits."
      />
    </div>
  ),
};

const COLLEAGUES: readonly TokenSuggestion[] = [
  {
    value: "sofia@margince.example",
    label: "Sofia Keller",
    hint: "sofia@margince.example",
    group: "Colleagues",
  },
  {
    value: "tom@margince.example",
    label: "Tom Brandt",
    hint: "tom@margince.example",
    group: "Colleagues",
  },
];

// Colleagues wait until two letters are typed, under their own heading.
const contactsThenColleagues = (typed: string) =>
  typed.trim().length < 2 ? CONTACTS : [...CONTACTS, ...COLLEAGUES];

/**
 * `offerFor` shapes the list by what is typed: the record's contacts at once,
 * colleagues under their heading once a name is begun.
 */
export const OfferingInGroups: Story = {
  render: () => (
    <div style={column}>
      <TokenDemo
        label="To"
        suggestions={[...CONTACTS, ...COLLEAGUES]}
        offerFor={contactsThenColleagues}
        placeholder="name@example.com"
      />
    </div>
  ),
  play: async ({ canvasElement }) => {
    // state: colleagues are offered only once two letters are typed
    await userEvent.click(within(canvasElement).getByRole("combobox"));
    await userEvent.keyboard("el");
    await within(canvasElement.ownerDocument.body).findByRole("group", {
      name: "Colleagues",
    });
  },
};

export const OfferingInGroupsDark: Story = {
  ...OfferingInGroups,
  globals: { theme: "dark" },
};

/** The offered list in dark, where every row colour re-resolves. */
export const OfferingDark: Story = {
  globals: { theme: "dark" },
  render: () => (
    <div style={column}>
      <TokenDemo
        label="To"
        suggestions={CONTACTS}
        placeholder="name@example.com"
      />
    </div>
  ),
};

const foldCase = (value: string) => value.toLowerCase();

const ADDRESSES: Omit<TokenParse, "onRefuse"> = {
  keys: [",", ";"],
  read: (raw) => {
    const parts = raw.split(/[\s,;]+/).filter((part) => part !== "");
    return {
      values: parts.filter((part) => mailbox(part) !== null),
      refused: parts.filter((part) => mailbox(part) === null),
    };
  },
};

/** A field whose values have a shape, with the refusal the host puts on its `Field`. */
function ParseDemo() {
  const [values, setValues] = useState<readonly string[]>([]);
  const [refused, setRefused] = useState<readonly string[]>([]);
  return (
    <Field
      label="To"
      error={
        refused.length > 0
          ? `Not an email address: ${refused.join(", ")}. Correct it or remove it.`
          : undefined
      }
    >
      {(control) => (
        <TokenInput
          {...control}
          values={values}
          onChange={setValues}
          parse={{ ...ADDRESSES, key: foldCase, onRefuse: setRefused }}
          removeLabel={removeLabel}
          placeholder="name@example.com"
        />
      )}
    </Field>
  );
}

/**
 * A pasted line splits on commas, semicolons and spaces: each address becomes a token,
 * the rest stays in the box under an error. `key` folds case, so a repeat in
 * capitals is dropped.
 */
export const Parsing: Story = {
  render: () => (
    <div style={column}>
      <ParseDemo />
    </div>
  ),
  play: async ({ canvasElement }) => {
    // state: the split and the refusal come only from a paste
    await userEvent.click(within(canvasElement).getByRole("textbox"));
    await userEvent.paste(
      "dana@nordwand.example; not-an-address milo@nordwand.example DANA@NORDWAND.EXAMPLE",
    );
    await within(canvasElement).findByText(
      /Not an email address: not-an-address/,
    );
  },
};

export const ParsingDark: Story = { ...Parsing, globals: { theme: "dark" } };

export const ParsingPhone: Story = {
  ...Parsing,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
