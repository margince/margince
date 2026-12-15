// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, within } from "storybook/test";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { SinceLine, type SinceLook } from "./home.since";
import "./home.css";

// The line under Home's index: what changed since the reader last looked in
// this browser. Else that nothing did, or what a first look can tell.
const lastLook = Date.parse("2026-08-31T07:40:00Z");

function Line({ look }: Readonly<{ look: SinceLook }>) {
  return <SinceLine look={look} />;
}

const meta = {
  title: "Shell/Home/Since the last look",
  component: Line,
  beforeEach: () => {
    installFetchStub({ "GET /me": meRoute({}) });
  },
  decorators: [
    (Story) => (
      <StoryProviders>
        <Story />
      </StoryProviders>
    ),
  ],
  args: {
    look: {
      since: lastLook,
      changes: new Map([
        ["deal:a", "added"],
        ["deal:b", "changed"],
      ]),
      opens: new Map([["deal:a", "deal:a"]]),
    },
  },
} satisfies Meta<typeof Line>;
export default meta;

type Story = StoryObj<typeof meta>;

export const Changed: Story = {
  play: async ({ canvasElement }) => {
    // state: the line counts what changed and opens the first of it
    await expect(
      within(canvasElement).getByRole("button", {
        name: en["home.since.show"],
      }),
    ).toBeVisible();
  },
};

export const FirstLook: Story = {
  args: { look: { changes: new Map(), opens: new Map() } },
  play: async ({ canvasElement }) => {
    // state: a first look in this browser says what it cannot tell
    await expect(
      within(canvasElement).getByText(en["home.since.firstLook"]),
    ).toBeVisible();
  },
};
