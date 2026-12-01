/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { cleanup, screen, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en as englishCopy } from "../i18n/en";
import { CHANNEL, PREVIEW, RECORD } from "../testing/channelpreviewfixture";
import { renderWithQueryClient } from "../testing/queryrender";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
} from "../testing/story-utils";
import { ChannelOutboundPreview } from "./channeloutboundpreview";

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
