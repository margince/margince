// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Button } from "../../design-system/button";
import { Panel } from "../../design-system/panel";
import { LocaleProvider } from "../../i18n";
import "./home.css";
import { HomeRow } from "./home.row";

// Every state of the one row Home draws in its sections. The panel is the
// frame the row always sits in, so hover and hairlines read as they do on the
// screen.
const meta: Meta<typeof HomeRow> = {
  title: "Shell/Home/Row",
  component: HomeRow,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <LocaleProvider initial="en">
        <Panel title="Deals">
          <Story />
        </Panel>
      </LocaleProvider>
    ),
  ],
};
export default meta;

type Story = StoryObj<typeof HomeRow>;

const base = {
  title: "Pilot rollout",
  context: "Nordlicht Energie",
  words: {
    said: "Asked for the revised terms before the board meets on Thursday.",
  },
  source: "Request from Mira Berger, 08:12",
  amount: { kind: "amount", text: "€48,000" },
} as const;

const call = <Button variant="primary">Call Mira</Button>;

export const ActNow: Story = {
  args: {
    ...base,
    mark: "act_now",
    stateLabel: "Act now",
    due: "Mira asked: before 11:00",
    urgent: true,
    action: call,
  },
};

// A step Margince puts forward is a bubble in the row's link, on the selected ground too.
export const TitledByMargince: Story = {
  args: {
    ...base,
    title: "Ask Tomas whether Ines replied to the revised offer",
    titleVoice: true,
    titleHref: "#/tasks/1",
    selected: true,
    words: undefined,
    mark: "suggested",
    due: "Tomorrow",
    action: call,
  },
};

export const Suggested: Story = {
  args: {
    ...base,
    mark: "suggested",
    stateLabel: "Suggested",
    words: { said: "Opened the proposal three times since Monday." },
    source: "Buying signals",
    due: "Margince checks again: tomorrow",
    action: <Button>Call Mira</Button>,
  },
};

export const Review: Story = {
  args: {
    ...base,
    mark: "review",
    stateLabel: "Review",
    words: { said: "The offer needs your sign-off before it goes out." },
    action: <Button>Review</Button>,
  },
};

export const Fresh: Story = {
  args: { ...ActNow.args, fresh: true },
};

/** Nothing is known, so nobody speaks. */
export const NothingRecorded: Story = {
  args: {
    ...base,
    mark: "waiting",
    stateLabel: "Waiting",
    words: { plain: "No next step recorded." },
    source: undefined,
  },
};

export const QuietWaiting: Story = {
  args: {
    ...base,
    mark: "waiting",
    stateLabel: "Waiting",
    quiet: true,
    due: "Your follow-up: Mon 7 Sept",
    onTitle: () => undefined,
  },
};

export const QuietScheduled: Story = {
  args: {
    ...base,
    mark: "scheduled",
    stateLabel: "Scheduled",
    quiet: true,
    due: "Thu 3 Sept",
    onTitle: () => undefined,
  },
};

export const LongGermanName: Story = {
  args: {
    ...ActNow.args,
    title:
      "Rahmenvertrag Instandhaltungsdienstleistungen für die Wasserversorgungsanlagen Nord",
    context:
      "Stadtwerke Oberhausen-Rheinland Verkehrs- und Versorgungsgesellschaft",
    words: {
      said: "Fragt nach den überarbeiteten Konditionen vor der Aufsichtsratssitzung.",
    },
    due: "Frau Weißenfels wollte: vor 11:00",
    action: <Button variant="primary">Frau Weißenfels anrufen</Button>,
  },
};

export const QuietLongGerman: Story = {
  args: {
    ...base,
    mark: "waiting",
    stateLabel: "Wartet",
    quiet: true,
    title:
      "Rahmenvertrag Instandhaltungsdienstleistungen für die Wasserversorgungsanlagen Nord",
    context:
      "Stadtwerke Oberhausen-Rheinland Verkehrs- und Versorgungsgesellschaft",
    words: {
      said: "Die Käuferseite ist am Zug. Frau Weißenfels prüft die überarbeiteten Konditionen und meldet sich nach der Aufsichtsratssitzung, die für kommenden Donnerstag angesetzt ist.",
    },
    due: "Margince prüft erneut: Do. 3. Sept.",
    onTitle: () => undefined,
  },
};

export const BlockedAction: Story = {
  args: {
    ...ActNow.args,
    action: undefined,
    held: "No permitted channel for Mira",
  },
};

export const ConsentNotChecked: Story = {
  args: {
    ...ActNow.args,
    action: undefined,
    held: "The permission could not be checked",
  },
};

export const NoConsentRecorded: Story = {
  args: {
    ...ActNow.args,
    held: "No consent on record",
  },
};

export const MaskedAmount: Story = {
  args: { ...ActNow.args, amount: { kind: "masked" } },
};

export const AccountOwner: Story = {
  args: {
    ...ActNow.args,
    action: undefined,
    owner: "Jonas Weber’s deal",
    notes: [{ tone: "info", text: "Called by Jonas yesterday" }],
  },
};

/** A promise the reader made: the step in the bubble, the quoted mail plain. */
export const PromiseQuoted: Story = {
  args: {
    mark: "other",
    title: "Send the referral list",
    titleVoice: true,
    onTitle: () => {},
    context: "Task",
    words: { quote: "“You get the list by Tuesday.”" },
    due: "Today",
    aside: <Button variant="ghost">Done</Button>,
  },
};

export const OtherWork: Story = {
  args: {
    mark: "review",
    title: "Send the signed order form",
    context: "Task",
    due: "Today",
    aside: <Button variant="ghost">Done</Button>,
  },
};
