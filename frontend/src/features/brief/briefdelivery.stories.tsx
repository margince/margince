// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { PageSaveBar, SavePageProvider } from "../../design-system/savepage";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { BriefDeliveryPanel } from "./briefdelivery";

function story(
  delivery: Record<string, string | boolean>,
  routes: RouteMap = {},
  mailSends = true,
) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({}),
      "GET /teams": () => jsonResponse({ data: [], page: { has_more: false } }),
      "GET /me/brief-delivery": () => jsonResponse(delivery),
      ...routes,
    });
    return (
      <StoryProviders>
        <div className="settings-stack">
          {/* The panel drafts and the bar writes, so a story without the bar
              cannot show a save at all, refused or not. */}
          <SavePageProvider>
            <BriefDeliveryPanel mailSends={mailSends} />
            <PageSaveBar />
          </SavePageProvider>
        </div>
      </StoryProviders>
    );
  };
}

const meta = {
  title: "Settings/You/Notifications/Email summaries",
  component: BriefDeliveryPanel,
  args: { mailSends: true },
  parameters: { layout: "padded" },
} satisfies Meta<typeof BriefDeliveryPanel>;
export default meta;
type Story = StoryObj<typeof meta>;

// Never chosen: both rows sit on what happens today, which is by email.
export const NeverChosen: Story = { render: story({}) };

// The weekly is off, so its day row is gone with it.
export const WeeklyOff: Story = {
  render: story({ morning_brief_delivery: "email", weekly_delivery: "none" }),
};

// No mail leaves this installation: one line, and each row as its value.
export const EmailOff: Story = {
  render: story(
    {
      morning_brief_delivery: "email",
      weekly_delivery: "none",
      quiet_day_notice: true,
    },
    {},
    false,
  ),
};

export const EmailOffPhone: Story = {
  ...EmailOff,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// The read failed: one sentence, the request reference and Retry.
export const LoadFailed: Story = {
  render: story(
    {},
    {
      "GET /me/brief-delivery": () =>
        jsonResponse({ status: 503, code: "service_unavailable" }, 503),
    },
  ),
};

export const NeverChosenDark: Story = {
  globals: { theme: "dark" },
  render: story({}),
};

export const NeverChosenPhone: Story = {
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
  render: story({}),
};

// A refused save is said under the rows, with the server's reason, and the rows
// it covered point at it.
export const SaveRefused: Story = {
  render: story(
    {},
    {
      "PUT /me/brief-delivery": () =>
        new Response(
          JSON.stringify({ status: 503, code: "service_unavailable" }),
          {
            status: 503,
            headers: { "content-type": "application/problem+json" },
          },
        ),
    },
  ),
  play: async ({ canvasElement }) => {
    // state: the save is refused only after the reader changes a choice and presses Save
    const page = within(canvasElement.ownerDocument.body);
    await userEvent.click(
      await page.findByRole("checkbox", {
        name: englishCopy["delivery.morningLabel"],
      }),
    );
    // The page writes through the save bar, so the choice alone drafts and
    // refuses nothing. The notice answers the write.
    await userEvent.click(await page.findByRole("button", { name: "Save" }));
    await page.findAllByRole("alert");
  },
};

export const SaveRefusedPhone: Story = {
  ...SaveRefused,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
