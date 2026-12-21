// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { HiddenMail } from "./hidden-mail";

// The threads hidden as not relevant, each with the press that brings it back.

const meta: Meta = {
  title: "Settings/You/Connections/Hidden mail",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

function page(threads: unknown[]) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["update"] }),
      "GET /capture/hidden-mail": () =>
        jsonResponse({ threads, digest: "d" }),
    });
    return (
      <StoryProviders>
        <HiddenMail />
      </StoryProviders>
    );
  };
}

/** Two threads the reader hid. A thread they cannot read has no subject. */
export const Hidden: Story = {
  render: page([
    {
      thread_key: "t1",
      messages: 3,
      last_at: "2026-09-01T09:15:00Z",
      subject: "Weekly product newsletter",
      protected: false,
    },
    {
      thread_key: "t2",
      messages: 1,
      last_at: "2026-09-02T09:15:00Z",
      protected: false,
    },
  ]),
};

/** Nothing is hidden. */
export const Empty: Story = { render: page([]) };
