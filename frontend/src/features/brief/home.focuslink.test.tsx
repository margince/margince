/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { act, cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { type HomeDealRow, homeDealsKey } from "../../lib/homedeals";
import { meetingRow, readingsDay } from "../../testing/brief.fixtures";
import {
  emptyPage,
  jsonResponse,
  render,
  stubApi,
} from "../../testing/brief.testkit";
import { dealRow, homeDeals, taskRow } from "../../testing/home.fixtures";
import "../../testing/homepieces";
import { CAPTURED_MEETING } from "../../testing/meetingoutcome.testkit";
import { BriefScreen } from "./brief";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

const customerReply = {
  ...taskRow("m1", "Reply to Anna"),
  source: "customer_waiting" as const,
};

function answer() {
  stubApi({
    "GET /home/deals": () => jsonResponse(homeDeals([], [customerReply])),
  });
}

it("opens the item a morning mail links, then clears the dial", async () => {
  answer();
  window.location.hash = "#/home?focus=customer_waiting-m1";
  render(<BriefScreen />);
  await waitFor(() =>
    expect(screen.getAllByRole("dialog").length).toBeGreaterThan(0),
  );
  await waitFor(() => expect(window.location.hash).not.toContain("focus="));
});

const meetingRead = (id: string) => ({
  [`GET /activities/${id}`]: () => jsonResponse({ ...CAPTURED_MEETING, id }),
  "GET /attachments": () => jsonResponse(emptyPage),
  "GET /custom-fields": () => jsonResponse(emptyPage),
});

it("opens the meeting itself for a linked row that asks for its outcome", async () => {
  const asked = {
    ...taskRow("m2", "Record how the call went"),
    source: "meeting_outcome" as const,
  };
  stubApi({
    "GET /home/deals": () => jsonResponse(homeDeals([], [asked])),
    ...meetingRead("m2"),
  });
  window.location.hash = "#/home?focus=meeting_outcome-m2";
  render(<BriefScreen />);
  const dialog = await screen.findByRole("dialog");
  expect(
    await within(dialog).findByText(CAPTURED_MEETING.subject ?? ""),
  ).toBeInTheDocument();
});

it("opens a meeting from its title and closes it again", async () => {
  const day = homeDeals([], [], {
    meetings: [meetingRow("m3", true, new Date().toISOString())],
  });
  stubApi({
    "GET /home/deals": () => jsonResponse(day),
    ...meetingRead("m3"),
  });
  window.location.hash = "#/home?daily=meetings";
  render(<BriefScreen />);
  const user = userEvent.setup();
  await user.click(
    await screen.findByRole("button", { name: /quarterly review/ }),
  );
  const dialog = await screen.findByRole("dialog");
  await within(dialog).findByText(CAPTURED_MEETING.subject ?? "");
  await user.keyboard("{Escape}");
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

it("opens the deal whose task action is the item a mail links", async () => {
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals(
          [
            dealRow("d1", "act_now", {
              action: {
                kind: "open_task",
                task_id: "t9",
                label: { verb: "Open" },
              },
            } as Partial<HomeDealRow>),
          ],
          [],
        ),
      ),
  });
  window.location.hash = "#/home?focus=task-t9";
  render(<BriefScreen />);
  await waitFor(() => expect(window.location.hash).toContain("/deals/d1"));
  expect(window.location.hash).not.toContain("focus=");
});

it("opens the deal whose source record is the item a mail links", async () => {
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals(
          [
            dealRow("d2", "waiting", {
              source: {
                kind: "exchange",
                ref: { type: "activity", id: "a7", label: "Call" },
              },
            } as Partial<HomeDealRow>),
          ],
          [],
        ),
      ),
  });
  window.location.hash = "#/home?focus=conversation_claim-a7";
  render(<BriefScreen />);
  await waitFor(() => expect(window.location.hash).toContain("/deals/d2"));
});

it("opens the full Worklist with the row selected when Home does not hold it", async () => {
  stubApi({
    "GET /home/deals": () => jsonResponse(homeDeals([], [])),
    "GET /worklist": () => jsonResponse(readingsDay({}, [])),
  });
  window.location.hash = "#/home?focus=notice_case-n1";
  render(<BriefScreen />);
  await waitFor(() =>
    expect(window.location.hash).toContain("selected=notice_case-n1"),
  );
  expect(window.location.hash).toContain("queue=1");
  expect(window.location.hash).toContain("queue_scope=mine");
  expect(window.location.hash).not.toContain("focus=");
  await screen.findByRole("dialog");
});

it("selects the deal row a mail links and stays on Home", async () => {
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals([dealRow("d1", "act_now"), dealRow("d2", "act_now")], []),
      ),
  });
  window.location.hash = "#/home?deal=d2";
  render(<BriefScreen />);
  const linked = await screen.findByText("Deal d2");
  expect(linked.closest("li")).toHaveAttribute("aria-current", "true");
  expect(screen.getByText("Deal d1").closest("li")).not.toHaveAttribute(
    "aria-current",
  );
  expect(window.location.hash).toContain("#/home");
  expect(window.location.hash).not.toContain("/deals/");
});

it("opens the record of a linked deal that Home no longer lists", async () => {
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(homeDeals([dealRow("d1", "act_now")], [])),
  });
  window.location.hash = "#/home?deal=gone";
  render(<BriefScreen />);
  await waitFor(() => expect(window.location.hash).toContain("/deals/gone"));
});

it.each(["removed", "denied"])(
  "keeps linked details current until the item is %s",
  async (end) => {
    let answer = () => jsonResponse(homeDeals([], [customerReply]));
    stubApi({ "GET /home/deals": () => answer() });
    window.location.hash = "#/home?focus=customer_waiting-m1";
    const { client } = render(<BriefScreen />);
    const refresh = () =>
      act(() => client.refetchQueries({ queryKey: homeDealsKey }));
    const dialog = await screen.findByRole("dialog");
    expect(dialog).toHaveTextContent("Reply to Anna");
    answer = () => jsonResponse({ status: 503 }, 503);
    await refresh();
    expect(dialog).toHaveTextContent("Reply to Anna");
    answer = () =>
      jsonResponse(
        homeDeals(
          [],
          [{ ...customerReply, title: "Confirm the revised price" }],
        ),
      );
    await refresh();
    await waitFor(() =>
      expect(screen.getByRole("dialog")).toHaveTextContent(
        "Confirm the revised price",
      ),
    );
    answer = () =>
      end === "denied"
        ? jsonResponse({ status: 403 }, 403)
        : jsonResponse(homeDeals([], []));
    await refresh();
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument(),
    );
    answer = () => jsonResponse(homeDeals([], [customerReply]));
    await refresh();
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  },
);

it("reads the weekly review without loading a personal day for an absent mail link", async () => {
  window.location.hash = "#/home?view=weekly";
  const calls = stubApi({});
  const { client } = render(<BriefScreen />);
  await waitFor(() =>
    expect(client.getQueryState(["weekly-review", "latest"])?.status).toBe(
      "success",
    ),
  );
  await waitFor(() =>
    expect(client.getQueryState(["me"])?.status).toBe("success"),
  );
  expect(calls.filter((c) => c.path === "/home/deals")).toHaveLength(0);
});
