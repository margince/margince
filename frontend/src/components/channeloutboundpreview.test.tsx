/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, screen, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { en as englishCopy } from "../i18n/en";
import { renderWithQueryClient } from "../testing/queryrender";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
} from "../testing/story-utils";
import { ChannelOutboundPreview } from "./channeloutboundpreview";

const RECORD = "018f3a1b-0000-7000-8000-00000000a001";
const CHANNEL: components["schemas"]["ChannelLink"] = {
  id: "018f3a1b-0000-7000-8000-00000000a002",
  provider: "slack",
  channel_slug: "C_PILOT",
  channel_name: "Pilot delivery",
  channel_url: "https://fixture.slack.com/archives/C_PILOT",
  status: "active",
  verbosity: "important",
  message_detail: "full",
  created_at: "2026-06-01T00:00:00Z",
};
const PREVIEW: components["schemas"]["ChannelDeliveryPreview"] = {
  link_id: CHANNEL.id,
  version: 7,
  provider: "slack",
  workspace: "Sales team",
  channel_name: CHANNEL.channel_name,
  audience: [{ id: "U_JORDAN", name: "Jordan Lee" }],
  overview_text: "Berlin pilot: Legal approval is required before starting.",
  update_text:
    "Jules accepted 14 June. Security now requests 12 June; Jules has not accepted the earlier date.",
  pending_updates: 2,
  excluded_updates: 1,
  verbosity: "important",
  message_detail: "full",
};

const originalFetch = globalThis.fetch;
afterEach(() => {
  cleanup();
  globalThis.fetch = originalFetch;
});

it("shows the full outcome and who will see it", async () => {
  installFetchStub({
    "GET /me": meRoute({ deal: ["read"] }),
    [`GET /channel-links/deal/${RECORD}/delivery-preview`]: () =>
      jsonResponse(PREVIEW),
    [`GET /messenger/slack/deal/${RECORD}/team`]: () =>
      jsonResponse({
        members: [
          {
            crm_id: RECORD,
            kind: "user",
            name: "Jordan Lee",
            member_id: "U_JORDAN",
            state: "matched",
          },
        ],
      }),
  });
  renderWithQueryClient(
    <ChannelOutboundPreview
      channel={CHANNEL}
      recordType="deal"
      recordId={RECORD}
      busy={false}
      error={null}
      onClose={vi.fn()}
      onConfirm={vi.fn()}
    />,
  );

  expect(await screen.findByText(/Jules accepted 14 June/)).toBeVisible();
  const audience = screen.getByRole("list", {
    name: englishCopy["channelPreview.audience"],
  });
  expect(within(audience).getByText("Jordan Lee")).toBeVisible();
});
