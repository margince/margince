// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, userEvent, within } from "storybook/test";
import { ToastProvider, ToastRegion } from "../design-system/toast";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { AssignButton } from "./assigncolleague";

// Handing a website lead to a colleague: the button, the list it opens, and
// what a reader sees when somebody was faster.

const RITA = "u-42";
const COLLEAGUES = [
  { id: RITA, display_name: "Rita Reader", email: "rita@example.test" },
  { id: "u-7", display_name: "Omar Haddad", email: "omar@example.test" },
];

function Assign({ taken = false }: Readonly<{ taken?: boolean }>) {
  installFetchStub({
    "GET /me": meRoute({ lead: ["read", "update"] }),
    "GET /leads/l-1": () =>
      jsonResponse({
        id: "l-1",
        version: 3,
        ...(taken && { owner_id: RITA, writable: false }),
      }),
    "PATCH /leads/l-1": () => jsonResponse({ id: "l-1", version: 4 }),
    "GET /users": () =>
      jsonResponse({ data: COLLEAGUES, page: { next_cursor: null } }),
    "GET /users/names": () => jsonResponse({ data: COLLEAGUES }),
  });
  return (
    <StoryProviders>
      <ToastProvider>
        <AssignButton type="lead" id="l-1" name="Jonas Weber" />
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>
  );
}

async function press(canvasElement: HTMLElement) {
  await userEvent.click(
    await within(canvasElement).findByRole("button", {
      name: "Assign to a colleague: Jonas Weber",
    }),
  );
}

const meta: Meta<typeof Assign> = {
  title: "Patterns/Assign to a colleague",
  component: Assign,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof Assign>;

/** The button at rest. */
export const Default: Story = {};

/** The colleagues who may have the lead. */
export const Open: Story = {
  play: async ({ canvasElement }) => {
    // state: the colleagues show only after the button is pressed.
    await press(canvasElement);
    await screen.findByRole("option", { name: "Rita Reader" });
  },
};
export const OpenDark: Story = { ...Open, globals: { theme: "dark" } };

/** Somebody was faster, so there is no list and the toast names them. */
export const Taken: Story = {
  args: { taken: true },
  play: async ({ canvasElement }) => {
    // state: the toast shows only after a press that came too late.
    await press(canvasElement);
    await screen.findByText("Rita Reader has it now");
  },
};
