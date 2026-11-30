// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent } from "storybook/test";
import { en as englishCopy } from "../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import {
  INQUIRY_AUTOMATION,
  INQUIRY_COORDINATOR,
  INQUIRY_FIRST_SOURCE,
  INQUIRY_FORM,
  INQUIRY_GRANTS,
  INQUIRY_MEMBERS,
  INQUIRY_SECOND_SOURCE,
} from "./websiteinquiry.fixtures";
import { WebsiteInquiryExistingDialog } from "./websiteinquiryexisting";

const meta: Meta<typeof WebsiteInquiryExistingDialog> = {
  title: "Settings/Data/Website forms/Handle existing inquiries",
  component: WebsiteInquiryExistingDialog,
};
export default meta;
type Story = StoryObj<typeof WebsiteInquiryExistingDialog>;

function picker(failedPreview = false) {
  return () => {
    const base = `/web-forms/${INQUIRY_FORM.id}/handling`;
    installFetchStub({
      "GET /me": meRoute(INQUIRY_GRANTS),
      "GET /activities": () =>
        jsonResponse({
          data: [INQUIRY_FIRST_SOURCE, INQUIRY_SECOND_SOURCE],
          page: { has_more: false, next_cursor: null },
        }),
      "GET /users/names": () => jsonResponse({ data: INQUIRY_MEMBERS }),
      [`POST ${base}/preview`]: () =>
        failedPreview
          ? jsonResponse(
              {
                code: "permission_denied",
                status: 403,
                detail: "You cannot read these submissions.",
              },
              403,
            )
          : jsonResponse({
              received_at: INQUIRY_FIRST_SOURCE.created_at,
              example_due_at: "2026-09-02T21:59:59.999999Z",
              items: [
                {
                  id: INQUIRY_FIRST_SOURCE.id,
                  version: 3,
                  status: "eligible",
                  recipient_id: INQUIRY_COORDINATOR,
                  due_at: "2026-09-02T21:59:59.999999Z",
                  reason: "coordinator_review",
                },
                {
                  id: INQUIRY_SECOND_SOURCE.id,
                  version: 5,
                  status: "already_handled",
                },
              ],
            }),
      [`POST ${base}/existing`]: () =>
        jsonResponse({
          items: [
            { id: INQUIRY_FIRST_SOURCE.id, version: 4, status: "task_created" },
          ],
        }),
    });
    return (
      <StoryProviders>
        <WebsiteInquiryExistingDialog
          form={INQUIRY_FORM}
          automation={INQUIRY_AUTOMATION}
          onClose={() => {}}
        />
      </StoryProviders>
    );
  };
}

export const ChooseSubmissions: Story = { render: picker() };
export const ReviewSelection: Story = {
  render: picker(),
  play: async () => {
    // state: the review reads only after submissions are picked and reviewed
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("checkbox", {
        name: "Select Lena Vogel",
      }),
    );
    await user.click(
      screen.getByRole("checkbox", { name: "Select ops@example.test" }),
    );
    await user.click(
      screen.getByRole("button", {
        name: englishCopy["inquiry.reviewSelection"],
      }),
    );
    await expect(
      screen.findByText(englishCopy["inquiry.result.eligible"]),
    ).resolves.toBeVisible();
  },
};
export const CreatedTask: Story = {
  render: picker(),
  play: async () => {
    // state: the result reads only after the selection is reviewed and handled
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("checkbox", {
        name: "Select Lena Vogel",
      }),
    );
    await user.click(
      screen.getByRole("button", {
        name: englishCopy["inquiry.reviewSelection"],
      }),
    );
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["inquiry.handleSelected"],
      }),
    );
    await expect(
      screen.findByText(englishCopy["inquiry.result.taskCreated"]),
    ).resolves.toBeVisible();
  },
};
export const PreviewRefused: Story = {
  render: picker(true),
  play: async () => {
    // state: the handle button draws, held, only after the refused review answers
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("checkbox", {
        name: "Select Lena Vogel",
      }),
    );
    await user.click(
      screen.getByRole("button", {
        name: englishCopy["inquiry.reviewSelection"],
      }),
    );
    await screen.findByRole("button", {
      name: englishCopy["inquiry.handleSelected"],
    });
  },
};
