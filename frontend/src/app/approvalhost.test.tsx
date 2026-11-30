/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { Button } from "../design-system/atoms";
import { useOpenApproval } from "../lib/openapproval";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { ApprovalHost } from "./approvalhost";
// Load the lazy drawer's module before the first wait, so no case pays its compile.
import "../features/automations/approvaldrawer";

afterEach(cleanup);

const SUMMARY = "Confirm the real close date";

function OpenDecision() {
  const open = useOpenApproval();
  return <Button onClick={() => open?.("ap-1")}>Open pending decision</Button>;
}

function mount() {
  installFetchStub({
    "GET /me": meRoute({ deal: ["read", "update"] }),
    "GET /approvals/ap-1": () =>
      jsonResponse({
        id: "ap-1",
        kind: "close_date_correction",
        status: "pending",
        summary: SUMMARY,
        proposed_by: "system:close-date",
        proposed_change: { deal_id: "d1", expected_close_date: "2026-11-15" },
        created_at: "2026-08-20T09:00:00Z",
        target_entity_type: "deal",
        target_entity_id: "d1",
      }),
  });
  render(
    <StoryProviders>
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
    expect(await within(dialog).findByText(SUMMARY)).toBeTruthy();
  });
});
