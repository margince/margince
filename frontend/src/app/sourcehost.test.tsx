/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { Button } from "../design-system/atoms";
import { useOpenSource } from "../lib/opensource";
import { SourceHost } from "../testing/sourcehost";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";

afterEach(cleanup);

const SUBJECT = "Pricing discussion";

function OpenMeeting() {
  const open = useOpenSource();
  return (
    <Button onClick={() => open?.("meeting-1")}>Read meeting source</Button>
  );
}

describe("the shell's source host", () => {
  it("opens a meeting's drawer on the activity a control names", async () => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read"] }),
      "GET /activities/meeting-1": () =>
        jsonResponse({
          id: "meeting-1",
          kind: "meeting",
          subject: SUBJECT,
          body: "Pat: I will send revised pricing.",
          occurred_at: "2024-10-18T10:00:00Z",
          content_state: "available",
          links: [],
        }),
    });
    render(
      <StoryProviders>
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
    expect(await within(dialog).findByText(SUBJECT)).toBeTruthy();
  });
});
