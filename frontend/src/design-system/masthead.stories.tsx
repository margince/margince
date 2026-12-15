// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { LocaleProvider } from "../i18n";
import { Button, SegmentedControl } from "./atoms";
import { IndexLine } from "./indexline";
import { Masthead } from "./masthead";

// The head of a front page: ear line, nameplate between its rules, sub-line,
// index and verbs.
const meta: Meta<typeof Masthead> = {
  title: "Components/Layout and structure/Masthead",
  component: Masthead,
  // The document's language decides where a long word may break.
  decorators: [
    (Story, context) => (
      <LocaleProvider
        initial={context.parameters.locale === "de" ? "de" : "en"}
      >
        <Story />
      </LocaleProvider>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof Masthead>;

const press = () => undefined;

export const Default: Story = {
  args: {
    earStart: "Tuesday 15 December · Edition of 04:08",
    earEnd: (
      <SegmentedControl
        label="Edition"
        options={["daily", "weekly"] as const}
        value="daily"
        onChange={press}
        labels={{ daily: "Daily", weekly: "Weekly" }}
      />
    ),
    name: "The Margince Daily",
    sub: "Good morning, Demo. 10 deals, 19 leads and 5 other things need you. Margince suggests 3 follow-ups.",
    index: (
      <IndexLine
        label="Deals by state"
        scope="Your deals"
        entries={[
          { key: "act", label: "Act now", count: 5, onPress: press },
          { key: "sug", label: "Suggested", count: 3, onPress: press },
          { key: "rev", label: "Review", count: 5, onPress: press },
          { key: "sch", label: "Scheduled", count: 4, onPress: press },
          { key: "wai", label: "Waiting", count: 4, onPress: press },
        ]}
        figure="€2.77m in play"
      />
    ),
    actions: (
      <>
        <Button variant="ghost">Add task</Button>
        <Button variant="primary">Work through</Button>
      </>
    ),
  },
};

export const Phone: Story = {
  ...Default,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  play: async ({ canvasElement }) => {
    // browser: layout, the nameplate stays inside the page at a phone's width
    const name = within(canvasElement).getByRole("heading", { level: 1 });
    await expect(name.scrollWidth).toBeLessThanOrEqual(name.clientWidth + 1);
  },
};

export const Dark: Story = { ...Default, globals: { theme: "dark" } };

// The reader's compact view: the nameplate folds into the folio line.
export const Compact: Story = {
  args: { ...Default.args, compact: true },
  play: async ({ canvasElement }) => {
    // browser: layout, the folio keeps the page's one h1 on the ear line
    const name = within(canvasElement).getByRole("heading", { level: 1 });
    await expect(name.closest(".masthead-ear")).not.toBeNull();
  },
};

export const GermanLongWords: Story = {
  parameters: { locale: "de" },
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  args: {
    ...Default.args,
    earStart: "Dienstag, 15. Dezember · Ausgabe von 04:08",
    name: "Die Margince Tageszeitungsausgabe",
    sub: "Guten Morgen, Demo. 10 Deals, 19 Leads und 5 weitere Aufgaben brauchen dich. Margince schlägt 3 Nachfassaktionen vor.",
    actions: (
      <>
        <Button variant="ghost">Aufgabe hinzufügen</Button>
        <Button variant="primary">Durcharbeiten</Button>
      </>
    ),
  },
  play: Phone.play,
};
