// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import type { components } from "../api/schema";
import { Button } from "../design-system/atoms";
import { useT } from "../i18n";
import { en } from "../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { usePostingReviewAfterLink } from "./channelpostingreview";

type ChannelLinkState = components["schemas"]["ChannelLinkState"];

const DEAL_ID = "018f3a1b-0000-7000-8000-00000000c002";
const RECORD = { recordType: "deal", recordId: DEAL_ID } as const;

const LINKED: ChannelLinkState = {
  state: "linked",
  link: {
    id: "018f3a1b-0000-7000-8000-00000000c102",
    provider: "dispact",
    channel_slug: "deal-acme-renewal",
    channel_name: "Acme renewal",
    channel_url: "https://chat.example.com/acme/channels/deal-acme-renewal",
    verbosity: "important",
    status: "active",
    native_identity: true,
    send_crm_updates: false,
    deal_id: DEAL_ID,
    created_at: "2026-11-02T09:00:00Z",
  },
};

// Stands in for the linking form: its button reports the new link the way
// Link channel does once the server answers.
function LinkThenReview() {
  const t = useT();
  const { onLinked, review } = usePostingReviewAfterLink(RECORD, LINKED);
  return (
    <>
      <Button onClick={() => onLinked(LINKED)}>
        {t("channelLink.linkCta")}
      </Button>
      {review}
    </>
  );
}

const meta: Meta<typeof LinkThenReview> = {
  title: "Records/Deal 360/Posting review after a link",
  component: LinkThenReview,
};
export default meta;
type Story = StoryObj<typeof LinkThenReview>;

export const TheReviewANewLinkEndsIn: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read", "update"] }),
      [`GET /messenger/dispact/deal/${DEAL_ID}/team`]: () =>
        jsonResponse({ members: [] }),
      [`GET /channel-links/deal/${DEAL_ID}/delivery-preview`]: () =>
        jsonResponse({
          link_id: LINKED.link?.id,
          version: 1,
          provider: "dispact",
          workspace: "Example",
          channel_name: LINKED.link?.channel_name,
          audience: [
            { id: "member-1", name: "Deal owner" },
            { id: "member-2", name: "Sales engineer" },
          ],
          overview_text: "*Acme renewal* · Proposal · Close in March",
          update_text: "",
          pending_updates: 0,
          excluded_updates: 0,
          verbosity: "important",
        }),
    });
    return (
      <StoryProviders>
        <LinkThenReview />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the review opens only after a link is reported
    const body = within(canvasElement.ownerDocument.body);
    await userEvent.click(
      await body.findByRole("button", { name: en["channelLink.linkCta"] }),
    );
    await body.findByText("Deal owner");
  },
};
