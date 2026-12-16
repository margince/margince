// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { RecordIntroductionDialog } from "./recordintroduction";

const contact = "018f3a1b-0000-7000-8000-000000000010";

const colleagues = [
  {
    id: "018f3a1b-0000-7000-8000-000000000022",
    display_name: "Sofia Meier",
    email: "sofia@demo.test",
  },
  {
    id: "018f3a1b-0000-7000-8000-000000000031",
    display_name: "Bao Nguyen",
    email: "bao@demo.test",
  },
];

function dialog(routes: RouteMap = {}) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ introduction: ["read", "create"] }),
      "GET /users": () =>
        jsonResponse({
          data: colleagues,
          page: { has_more: false, next_cursor: null },
        }),
      ...routes,
    });
    return (
      <StoryProviders>
        <RecordIntroductionDialog
          contactId={contact}
          contactName="Dana Buyer"
          open
          onClose={() => undefined}
        />
      </StoryProviders>
    );
  };
}

const meta: Meta<typeof RecordIntroductionDialog> = {
  title: "Records/Contact 360/Network/Record introduction",
  component: RecordIntroductionDialog,
};
export default meta;
type Story = StoryObj<typeof RecordIntroductionDialog>;

export const Blank: Story = { render: dialog() };

export const BlankDark: Story = { ...Blank, globals: { theme: "dark" } };

export const FieldsMissing: Story = {
  render: dialog(),
  play: async () => {
    // state: the required lines show only once Record is pressed
    const form = within(await within(document.body).findByRole("dialog"));
    await userEvent.click(
      form.getByRole("button", { name: en["contact.intro.recordSubmit"] }),
    );
    await form.findByText("Date is required.");
  },
};

export const ColleaguesUnread: Story = {
  render: dialog({
    "GET /users": () =>
      jsonResponse(
        { title: "Internal Server Error", status: 500, code: "internal" },
        500,
      ),
  }),
};

export const BlankPhone: Story = {
  ...Blank,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};
