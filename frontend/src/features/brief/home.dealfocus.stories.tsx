// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { browserZone } from "../../format/timezone";
import type { HomeDealRow } from "../../lib/homedeals";
import {
  ChannelReplyHost,
  PANE_CONTACT,
  PANE_DEAL,
  stubPaneComposer,
} from "../../testing/composepane-story";
import { dealRow, homeDeals } from "../../testing/home.fixtures";
import { StoryProviders } from "../../testing/story-utils";
import { DealFocus, DealMore } from "./home.dealfocus";
import { buildQueue } from "./home.queue";
import "./home.css";
import "./home.drawer.css";

// The deal the Worklist's focus side shows: who it is with, why now and the one
// step to take. Its facts and one fold with the reasons follow.

const meta: Meta = {
  title: "Shell/Home/Deal focus",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const COMPANY = {
  id: "018f3a1b-0000-7000-8000-00000000c0b1",
  name: "Kessler Maschinenbau",
};

const CONTACT = {
  id: PANE_CONTACT,
  name: "Ana Kessler",
  phone: "+49 151 5550 0198",
  has_phone: true,
  has_email: true,
  call: { permitted: true, verdict: "allowed", consent_recorded: true },
  email: { permitted: true, verdict: "allowed", consent_recorded: true },
  missing: [],
} as NonNullable<HomeDealRow["contact"]>;

const callRow = dealRow(PANE_DEAL, "act_now", {
  name: "Pilot rollout",
  company: COMPANY,
  action: { kind: "call", label: { verb: "Call", object: "Ana" } },
  sentence: {
    text: "Ana Kessler asked for a call before 11:00.",
    made_by: "rule",
    made_at: "2026-08-31T05:00:00Z",
  },
  contact: CONTACT,
} as Partial<HomeDealRow>);

function Frame({ row }: Readonly<{ row: HomeDealRow }>) {
  stubPaneComposer();
  const entry = buildQueue(
    homeDeals([row]),
    Date.now(),
    "en",
    browserZone(),
  )[0];
  return (
    <StoryProviders>
      <ChannelReplyHost>
        <div className="home-focus">
          <div className="home-focus-body work-detail">
            {entry?.kind === "deal" && (
              <>
                <DealFocus
                  entry={entry}
                  mailed={false}
                  onDial={() => {}}
                  onOpenTask={() => {}}
                />
                <DealMore entry={entry} mailed={false} />
              </>
            )}
          </div>
        </div>
      </ChannelReplyHost>
    </StoryProviders>
  );
}

/** A call to make: the reason, the deal's facts and the dial sit together. */
export const ACallToMake: Story = {
  render: () => <Frame row={callRow} />,
};
