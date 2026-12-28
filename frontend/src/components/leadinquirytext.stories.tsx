// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { InquiryText } from "./leadinquirytext";

// A message's own words, with no head: whoever hosts it says who wrote.

const meta: Meta = {
  title: "Patterns/Message text",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const ID = "018f3a1b-0000-7000-8000-0000000012a2";

const frame =
  (over: object): Story["render"] =>
  () => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read"] }),
      [`GET /activities/${ID}`]: () =>
        jsonResponse({
          id: ID,
          kind: "email",
          subject: "A demo for our team",
          body: "Hello,\n\ndo you have time for a demo this week?",
          version: 1,
          occurred_at: "2026-08-30T18:20:00Z",
          occurred_precision: "instant",
          links: [],
          source: "import",
          is_done: false,
          ...over,
        }),
    });
    return (
      <StoryProviders>
        <InquiryText id={ID} />
      </StoryProviders>
    );
  };

export const SubjectAndWords: Story = { render: frame({}) };

export const Withheld: Story = {
  render: frame({ content_state: "withheld", body: undefined }),
};
