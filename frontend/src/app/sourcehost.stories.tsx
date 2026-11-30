// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { userEvent, within } from "storybook/test";
import { Button } from "../design-system/atoms";
import { useOpenSource } from "../lib/opensource";
import { MEETING_SOURCE } from "../testing/meetingsource.fixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
  visibleDialog,
} from "../testing/story-utils";
import { SourceHost } from "./sourcehost";

function OpenMeeting() {
  const open = useOpenSource();
  return (
    <Button onClick={() => open?.("meeting-1")}>Read meeting source</Button>
  );
}
const meta: Meta = { title: "Shell/Source host" };
export default meta;
type Story = StoryObj;
export const Meeting: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read"] }),
      "GET /activities/meeting-1": () => jsonResponse(MEETING_SOURCE),
    });
    return (
      <StoryProviders>
        <SourceHost>
          <OpenMeeting />
        </SourceHost>
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the source opens only after a press on a record's own control
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: "Read meeting source",
      }),
    );
    await visibleDialog();
    await within(document.body).findByText(MEETING_SOURCE.subject);
  },
};
export const MeetingDark: Story = { ...Meeting, globals: { theme: "dark" } };
