// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, waitFor } from "storybook/test";
import { en } from "../../i18n/en";
import type { HomeDealRow } from "../../lib/homedeals";
import {
  ChannelReplyHost,
  PANE_CONTACT,
  PANE_DEAL,
  PANE_DRAFT,
  PANE_MESSAGE,
  stubPaneComposer,
} from "../../testing/composepane-story";
import { dealRow } from "../../testing/home.fixtures";
import { jsonResponse, StoryProviders } from "../../testing/story-utils";
import { HomeDraft } from "./home.draft";
import { DraftStart, SoftSignalLine } from "./home.draftstart";
import "./home.drawer.css";

// The mail of a Worklist row whose next step is an email. The drawer's focus
// panel draws the shell's composer, drafted from the row's sentence.

const CONTACT = {
  id: PANE_CONTACT,
  name: "Ana Kessler",
  has_phone: false,
  has_email: true,
  call: { permitted: false, verdict: "unknown", consent_recorded: false },
  email: { permitted: true, verdict: "allowed", consent_recorded: true },
  missing: [],
} as NonNullable<HomeDealRow["contact"]>;

/** A deal whose buyer asked a question by mail, which the draft answers. */
const ANSWERS_A_MAIL = dealRow(PANE_DEAL, "act_now", {
  name: "Pilot rollout",
  action: { kind: "email", label: { verb: "Write", object: "Ana" } },
  source: { kind: "request", ref: { type: "activity", id: PANE_MESSAGE } },
  sentence: {
    text: "Ana Kessler asked for the Q3 comparison.",
    made_by: "rule",
    made_at: "2026-08-31T05:00:00Z",
  },
  contact: CONTACT,
} as Partial<HomeDealRow>);

function Draft({ deal }: Readonly<{ deal: HomeDealRow }>) {
  return (
    <StoryProviders>
      <ChannelReplyHost>
        <div className="home-focus">
          <HomeDraft deal={deal} onSent={() => {}} />
        </div>
      </ChannelReplyHost>
    </StoryProviders>
  );
}

const meta: Meta = { title: "Shell/Home/Mail draft" };
export default meta;
type Story = StoryObj;

/** The buyer's question is answered: the foot says Send reply. */
export const AnswersTheBuyer: Story = {
  render: () => {
    stubPaneComposer();
    return <Draft deal={ANSWERS_A_MAIL} />;
  },
  play: async () => {
    // state: the panel holds the model's answer under the drawer's own title
    await screen.findByRole("region", { name: en["home.draft.title"] });
    await screen.findByText(PANE_DRAFT.body, { exact: false });
    await screen.findByRole("button", { name: en["home.draft.sendReply"] });
  },
};

export const AnswersTheBuyerDark: Story = {
  ...AnswersTheBuyer,
  globals: { theme: "dark" },
};

/**
 * The cited message could not be read, so there is no telling whom the mail
 * answers. The panel offers to try again instead of a composer.
 */
export const MessageUnreadable: Story = {
  render: () => {
    stubPaneComposer({
      [`GET /activities/${PANE_MESSAGE}`]: () =>
        jsonResponse(
          { title: "Internal Server Error", status: 500, code: "internal" },
          500,
        ),
    });
    return <Draft deal={ANSWERS_A_MAIL} />;
  },
  play: async () => {
    // state: the retry line stands where the composer would be
    await screen.findByText(en["compose.threadFailed"]);
    await waitFor(() =>
      expect(
        screen.queryByRole("region", { name: en["home.draft.title"] }),
      ).toBeNull(),
    );
  },
};

/** Before a mail exists: whom it goes to, the two ways to begin, and the buyer's softer signal. */
export const BeforeTheDraft: Story = {
  render: () => {
    const deal: HomeDealRow = {
      ...ANSWERS_A_MAIL,
      soft_signal: {
        kind: "invoice_address_asked",
        ref: { type: "activity", id: PANE_MESSAGE },
      },
    };
    return (
      <StoryProviders>
        <div className="home-focus">
          <SoftSignalLine row={deal} />
          <DraftStart deal={deal} onStart={() => {}} />
        </div>
      </StoryProviders>
    );
  },
};
