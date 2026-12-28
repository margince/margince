// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ExtensionDescriptor } from "@composition/extensions";
import type { Meta, StoryObj } from "@storybook/react-vite";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { Card } from "../../design-system/atoms";
import { Stack } from "../../design-system/stack";
import { LocaleProvider } from "../../i18n";
import { meFixture } from "../../testing/mefixture";
import { HomeSections } from "./home.sections";

// Home's front page as a unit arranged it. One core section is hidden, one is
// moved to the top, and the unit's own is added after the work queue. A unit
// that throws stays in its own section, with the core's retry.

const PARTS = {
  meetings: <Card title="Meetings">Two meetings today</Card>,
  win: <Card title="Win of the day">A deal closed</Card>,
  work_queue: <Card title="Work queue">Five things to do</Card>,
  pipeline: <Card title="Pipeline">Twelve open deals</Card>,
  leads: <Card title="Leads">Three new leads</Card>,
  other_work: <Card title="Other work">Nothing else due</Card>,
};

function tailoring(object: string): ExtensionDescriptor {
  return {
    name: "quotes",
    title: "",
    summary: "",
    verbs: [],
    entries: [],
    panels: [],
    secretScope: "",
    home: {
      changes: [
        { action: "hide", section: "leads", reason: "Accounts only" },
        { action: "move", section: "other_work", reason: "Work comes first" },
        {
          action: "add",
          after: "work_queue",
          export: "QuoteList",
          object,
          reason: "Open quotes belong on the first page",
        },
      ],
    },
  };
}

function QuoteList() {
  return <Card title="Open quotes">Four quotes wait for an answer</Card>;
}

function BrokenQuoteList(): ReactNode {
  throw new Error("a unit's render bug");
}

function Reader({ children }: Readonly<{ children: ReactNode }>) {
  const client = new QueryClient();
  client.setQueryData(
    ["me"],
    meFixture({ allow: { ext_quotes_quote: ["read"] } }),
  );
  return (
    <QueryClientProvider client={client}>
      <LocaleProvider>
        <Stack gap="4">{children}</Stack>
      </LocaleProvider>
    </QueryClientProvider>
  );
}

const meta: Meta<typeof HomeSections> = {
  title: "Shell/Home/Sections a unit tailors",
  component: HomeSections,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <Reader>
        <Story />
      </Reader>
    ),
  ],
};
export default meta;
type Story = StoryObj<typeof HomeSections>;

export const CoreOnly: Story = {
  args: { parts: PARTS, registry: [], components: {} },
};

export const TailoredByAUnit: Story = {
  args: {
    parts: PARTS,
    registry: [tailoring("ext_quotes_quote")],
    components: { quotes: { QuoteList } },
  },
};

export const UnitSectionThrows: Story = {
  tags: ["uat-expected-console-error"],
  args: {
    parts: PARTS,
    registry: [tailoring("ext_quotes_quote")],
    components: { quotes: { QuoteList: BrokenQuoteList } },
  },
};

export const ReaderLacksTheObject: Story = {
  args: {
    parts: PARTS,
    registry: [tailoring("ext_quotes_secret")],
    components: { quotes: { QuoteList } },
  },
};
