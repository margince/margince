/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { Button } from "../design-system/atoms";
import { useOpenApproval } from "../lib/openapproval";
import { PENDING_CLOSE_DATE_APPROVAL } from "../testing/approvalhost.fixture";
import { meFixture } from "../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
  storyQueryClient,
} from "../testing/story-utils";
import { ApprovalHost } from "./approvalhost";
// Load the lazy drawer's module before the first wait, so no case pays its compile.
import "../features/automations/approvaldrawer";

afterEach(cleanup);

function OpenDecision() {
  const open = useOpenApproval();
  return <Button onClick={() => open?.("ap-1")}>Open pending decision</Button>;
}

function mount() {
  const grants = { deal: ["read", "update"] } as const;
  installFetchStub({
    "GET /me": meRoute(grants),
    "GET /approvals/ap-1": () => jsonResponse(PENDING_CLOSE_DATE_APPROVAL),
  });
  // Seeded, so the absence checked before the press is not a read still in flight.
  const client = storyQueryClient();
  client.setQueryData(["me"], meFixture({ allow: grants }));
  render(
    <StoryProviders client={client}>
      <ApprovalHost>
        <OpenDecision />
      </ApprovalHost>
    </StoryProviders>,
  );
}

describe("the shell's decision host", () => {
  it("opens the decision a record's control names, and reads that decision", async () => {
    mount();
    expect(screen.queryByRole("dialog")).toBeNull();

    await userEvent
      .setup()
      .click(screen.getByRole("button", { name: "Open pending decision" }));

    const dialog = await screen.findByRole("dialog");
    expect(
      await within(dialog).findByText(PENDING_CLOSE_DATE_APPROVAL.summary),
    ).toBeTruthy();
  });
});
