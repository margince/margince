// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { TheirMessage } from "./theirmessage";

// The message a customer waits on an answer to, open in the Worklist's pane.

const meta: Meta = {
  title: "Patterns/Their message",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const ID = "018f3a1b-0000-7000-8000-0000000012a1";
const AT = "2026-08-30T18:20:00Z";

function frame(over: object, status = 200): Story["render"] {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read"] }),
      [`GET /activities/${ID}`]: () =>
        status === 200
          ? jsonResponse({
              id: ID,
              kind: "email",
              subject: "A demo for our team",
              body: "Hello,\n\ndo you have time for a demo this week?",
              version: 1,
              occurred_at: AT,
              occurred_precision: "instant",
              links: [],
              source: "import",
              is_done: false,
              ...over,
            })
          : jsonResponse({ title: "Server error", status }, status),
    });
    return (
      <StoryProviders>
        <TheirMessage
          id={ID}
          name="Mareike"
          wrote={{ at: AT, precision: "instant" }}
        />
      </StoryProviders>
    );
  };
}

export const Open: Story = { render: frame({}) };

export const OpenDark: Story = { ...Open, globals: { theme: "dark" } };

/** Past ten lines the rest waits behind Show more. */
export const Long: Story = {
  render: frame({
    body: Array.from({ length: 16 }, (_, line) => `Point ${line + 1}.`).join(
      "\n",
    ),
  }),
};

export const Withheld: Story = {
  render: frame({ content_state: "withheld" }),
};

export const NoText: Story = { render: frame({ body: "" }) };

export const NotRead: Story = { render: frame({}, 500) };
