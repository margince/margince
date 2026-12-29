// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { Button } from "../design-system/atoms";
import { takesPress } from "../design-system/pressable";
import { en } from "../i18n/en";
import { useWriteTo } from "../lib/writeto";
import { CONNECTED_ROSTER } from "../testing/mailroster.testkit";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
  visibleDialog,
} from "../testing/story-utils";
import { WriteToHost } from "./writetohost";

function WriteAddress() {
  const write = useWriteTo();
  return (
    <Button
      disabled={!write}
      onClick={() =>
        write?.({
          entityType: "contact",
          entityId: "p-1",
          address: "buyer@demo.test",
        })
      }
    >
      Write to buyer
    </Button>
  );
}
const meta: Meta = { title: "Shell/Write to a record" };
export default meta;
type Story = StoryObj;
function host(connected: boolean) {
  installFetchStub({
    "GET /me": meRoute({ contact: ["read"] }),
    "GET /connectors": () =>
      jsonResponse({
        data: connected ? CONNECTED_ROSTER.data : [],
        providers: [],
      }),
  });
  return (
    <StoryProviders>
      <WriteToHost>
        <WriteAddress />
      </WriteToHost>
    </StoryProviders>
  );
}
async function pressAndOpen({
  canvasElement,
}: Readonly<{ canvasElement: HTMLElement }>) {
  // state: the composer opens only on a press of the address.
  const button = await within(canvasElement).findByRole("button", {
    name: "Write to buyer",
  });
  await waitFor(() => expect(takesPress(button)).toBe(true));
  await userEvent.click(button);
  await visibleDialog();
}
export const Connected: Story = {
  render: () => host(true),
  play: pressAndOpen,
};
export const NoMailbox: Story = {
  render: () => host(false),
  play: async (context) => {
    // state: with no mailbox the composer still opens and says so itself.
    await pressAndOpen(context);
    const dialog = within(await visibleDialog());
    await dialog.findByText(en["compose.mailboxNotConnected"]);
    await expect(
      dialog.getByRole("link", { name: en["compose.mailboxNotConnectedGoto"] }),
    ).toBeVisible();
  },
};
export const ConnectedDark: Story = {
  ...Connected,
  globals: { theme: "dark" },
};
