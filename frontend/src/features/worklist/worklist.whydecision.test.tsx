// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { ToastProvider } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import "../../testing/shellwindows.preload";
import { ShellWindows } from "../../testing/shellwindows";
import { ItemDetailModal } from "./taskdetailmodal";
import { row } from "./worklist.fixtures";
import { WorklistRow } from "./worklist.row";

// A decision row holds one button; its details carry the whole decision.

type Approval = components["schemas"]["Approval"];

const ID = "01a1bfc9-66c6-7685-8685-3faa289b0bda";

const followUp: Approval = {
  id: ID,
  kind: "deal_follow_up",
  status: "pending",
  proposed_by: "agent:overnight",
  created_at: "2026-11-09T10:06:30Z",
  expires_at: "2099-11-12T10:06:30Z",
  summary:
    'Draft a follow-up on "Acme Rollout": the email on 9 Nov 2026 left no next step planned',
  target_entity_type: "deal",
  target_entity_id: "01a08f74-3be3-7523-9d23-7d53f4110e2e",
  target_label: "Acme Rollout",
  proposed_change: {
    deal_id: "01a08f74-3be3-7523-9d23-7d53f4110e2e",
    subject: "Follow up on Acme Rollout",
    due_date: "2026-11-12",
    body: "Follow up on the email “Re: pricing” from 9 Nov 2026. No next step is on the timeline yet.",
    evidence_activity_id: "01a1bf79-0e55-750e-bdb0-7bfb5605261d",
  },
};

const decision = row({
  id: ID,
  source: "approval",
  category: "decisions",
  title: followUp.summary ?? undefined,
  actions: ["decide"],
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

// Answers the approval read; every other read is empty, which the surfaces
// around the proposal treat as nothing to add.
function serve() {
  const read = vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const target = input instanceof Request ? input : new Request(input, init);
    const path = new URL(target.url).pathname;
    const body = path.endsWith(`/approvals/${ID}`) ? followUp : {};
    return new Response(JSON.stringify(body), {
      status: 200,
      headers: { "content-type": "application/json" },
    });
  });
  vi.stubGlobal("fetch", read);
  return read;
}

function draw(node: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <LocaleProvider initial="en">
      <QueryClientProvider client={client}>
        <ToastProvider>
          <ShellWindows>{node}</ShellWindows>
        </ToastProvider>
      </QueryClientProvider>
    </LocaleProvider>,
  );
}

it("offers the decision on the row, and reads the proposal only when asked", () => {
  const read = serve();
  draw(<WorklistRow item={decision} owner="" />);

  expect(screen.getByRole("button", { name: "Decide" })).toBeTruthy();
  expect(approvalReads(read)).toHaveLength(0);
});

it("opens the decision from the row and hands the focus back to it", async () => {
  serve();
  draw(<WorklistRow item={decision} owner="" />);
  const user = userEvent.setup();
  const decide = screen.getByRole("button", { name: "Decide" });
  await user.click(decide);

  const drawer = await screen.findByRole("dialog");
  expect(
    await within(drawer).findByText("Follow up on Acme Rollout"),
  ).toBeTruthy();
  await user.keyboard("{Escape}");
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(document.activeElement).toBe(decide);
});

it("answers the decision in its details instead of opening a second drawer", async () => {
  serve();
  draw(<ItemDetailModal item={decision} onClose={() => {}} />);

  expect(await screen.findByText("Follow up on Acme Rollout")).toBeTruthy();
  expect(screen.getByRole("button", { name: /reject/i })).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Decide" })).toBeNull();
});

function approvalReads(read: ReturnType<typeof serve>) {
  return read.mock.calls.filter(([input]) =>
    String(input instanceof Request ? input.url : input).includes(
      "/approvals/",
    ),
  );
}
