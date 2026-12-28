// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { SEARCH_ACTIVITY_SEGMENT } from "../../lib/searchkinds";
import {
  ACTIVITY,
  presentation,
} from "../../testing/emailpresentation.fixtures";
import {
  emptyPage,
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { useSearchPanels } from "./searchpanels";

const CALL = "demo-call";

function Panels({
  openActivityId,
  openAs,
}: Readonly<{ openActivityId: string; openAs?: string }>) {
  return useSearchPanels(openActivityId, openAs).drawers;
}

const meta: Meta<typeof Panels> = {
  title: "Records/Search hit panels",
  component: Panels,
  render: (args) => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read"] }),
      [`GET /activities/${CALL}`]: () =>
        jsonResponse({
          id: CALL,
          kind: "call",
          subject: "Renewal call with Dana",
          body: "Dana asked for the offer by Friday.",
          version: 1,
          occurred_at: "2026-08-24T12:00:00Z",
          occurred_precision: "instant",
          source: "manual",
          links: [],
        }),
      [`GET /activities/${ACTIVITY}/email-presentation`]: () =>
        jsonResponse(presentation()),
      "GET /scheduled-sends": () => jsonResponse(emptyPage),
    });
    return (
      <StoryProviders>
        <Panels {...args} />
      </StoryProviders>
    );
  },
};
export default meta;
type Story = StoryObj<typeof Panels>;

/** An address that names a message opens the shell's email drawer. */
export const Message: Story = { args: { openActivityId: ACTIVITY } };
/** Any other activity opens in the activity drawer. */
export const Call: Story = {
  args: { openActivityId: CALL, openAs: SEARCH_ACTIVITY_SEGMENT },
};
