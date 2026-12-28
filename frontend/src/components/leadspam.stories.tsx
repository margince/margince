// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { within } from "storybook/test";
import { ToastProvider, ToastRegion } from "../design-system/toast";
import { en } from "../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { LeadSpam } from "./leadspam";

const meta: Meta = { title: "Patterns/Lead spam" };
export default meta;
export const CanDismiss: StoryObj = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute(
        { lead: ["read", "update", "delete"] },
        { seat: "full" },
      ),
      "GET /lead-disqualify-reasons": () =>
        jsonResponse({
          data: [
            {
              id: "spam",
              active: true,
              label_key: "leadReasons.builtin.duplicate_or_spam",
              label: "Duplicate or spam",
            },
          ],
        }),
      "DELETE /leads/example": () => jsonResponse({ id: "example" }),
      "POST /leads/example/reopen": () => jsonResponse({ id: "example" }),
    });
    return (
      <StoryProviders>
        <ToastProvider>
          <LeadSpam id="example" />
          <ToastRegion />
        </ToastProvider>
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: The action needs a writable lead and the built-in reason.
    await within(canvasElement).findByRole("button", { name: en["lead.spam"] });
  },
};
