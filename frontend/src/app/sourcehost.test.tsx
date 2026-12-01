/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { Button } from "../design-system/atoms";
import { useOpenSource } from "../lib/opensource";
import { MEETING_SOURCE } from "../testing/meetingsource.fixture";
import { meFixture } from "../testing/mefixture";
import { SourceHost } from "../testing/sourcehost";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
  storyQueryClient,
} from "../testing/story-utils";

afterEach(cleanup);

function OpenMeeting() {
  const open = useOpenSource();
  return (
    <Button onClick={() => open?.("meeting-1")}>Read meeting source</Button>
  );
}

describe("the shell's source host", () => {
  it("opens a meeting's drawer on the activity a control names", async () => {
    const grants = { activity: ["read"] } as const;
    installFetchStub({
      "GET /me": meRoute(grants),
      "GET /activities/meeting-1": () => jsonResponse(MEETING_SOURCE),
    });
    // Seeded, so the absence checked before the press is not a read still in flight.
    const client = storyQueryClient();
    client.setQueryData(["me"], meFixture({ allow: grants }));
    render(
      <StoryProviders client={client}>
        <SourceHost>
          <OpenMeeting />
        </SourceHost>
      </StoryProviders>,
    );
    expect(screen.queryByRole("dialog")).toBeNull();

    await userEvent
      .setup()
      .click(screen.getByRole("button", { name: "Read meeting source" }));

    const dialog = await screen.findByRole("dialog");
    expect(
      await within(dialog).findByText(MEETING_SOURCE.subject),
    ).toBeTruthy();
  });
});
