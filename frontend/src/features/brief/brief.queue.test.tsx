/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import {
  readStored,
  removeStored,
  STORAGE_KEYS,
  writeStored,
} from "../../lib/storage";
import { readingsDay, taskRow } from "../../testing/brief.fixtures";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { dealRow, homeDeals } from "../../testing/home.fixtures";
import { BriefQueue, WorklistRedirect } from "./brief.queue";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
  window.location.hash = "";
  removeStored(STORAGE_KEYS.worklistDrawerWide);
});

it("redirects legacy owner links without losing their filter or email", async () => {
  window.location.hash =
    "#/worklist/colleague?filter=changed_since_brief&email=message";
  render(<WorklistRedirect opensOn="colleague" />);
  await waitFor(() =>
    expect(window.location.hash).toBe(
      "#/home?email=message&filter=changed_since_brief&owner=colleague&queue=1",
    ),
  );
});

it("keeps queue scope separate from the weekly team brief and closes with Escape", async () => {
  const user = userEvent.setup();
  window.location.hash =
    "#/home?view=weekly&scope=team&queue=1&queue_scope=unassigned";
  const scopes: (string | null)[] = [];
  stubApi({
    "GET /worklist": (_body, query) => {
      scopes.push(query.get("scope"));
      return jsonResponse({ ...readingsDay({}, []), scope: "unassigned" });
    },
  });
  render(<BriefQueue />);
  await screen.findByRole("dialog", { name: en["brief.queue.title"] });
  await waitFor(() => expect(scopes).toContain("unassigned"));
  await user.keyboard("{Escape}");
  expect(screen.queryByRole("dialog")).toBeNull();
  expect(window.location.hash).toContain("scope=team");
  expect(window.location.hash).toContain("view=weekly");
  expect(window.location.hash).not.toContain("queue=1");
});

it("opens as wide as this browser last left it, and remembers each press", async () => {
  const user = userEvent.setup();
  writeStored(STORAGE_KEYS.worklistDrawerWide, "1");
  window.location.hash = "#/home?queue=1";
  stubApi({
    "GET /worklist": () =>
      jsonResponse(readingsDay({}, [taskRow("t", "Call Weber")])),
  });
  render(<BriefQueue />);
  const drawer = await screen.findByRole("dialog", {
    name: en["brief.queue.title"],
  });
  expect(drawer.classList.contains("modal-drawer-window")).toBe(true);

  await user.click(screen.getByRole("button", { name: en["common.collapse"] }));
  await waitFor(() =>
    expect(drawer.classList.contains("modal-drawer-window")).toBe(false),
  );
  expect(readStored(STORAGE_KEYS.worklistDrawerWide)).toBe("0");

  await user.click(screen.getByRole("button", { name: en["common.expand"] }));
  await waitFor(() =>
    expect(drawer.classList.contains("modal-drawer-window")).toBe(true),
  );
  expect(readStored(STORAGE_KEYS.worklistDrawerWide)).toBe("1");
  // The address stays the queue's alone, so a shared link carries no layout.
  expect(window.location.hash).toBe("#/home?queue=1");
});

// A review row is not excluded as non-selling work: it can be taken in hand
// like any other. What it opens INTO differs by surface — the queue's own page
// draws the record's pane beside it (worklist.detail.test.tsx), the drawer
// draws none, because the row already names whom it is about and a drawer has
// no third of its width to spend saying it twice.
it("takes a review row in hand, and opens no column beside it", async () => {
  const user = userEvent.setup();
  window.location.hash = "#/home?queue=1&queue_scope=team&queue_view=system";
  const review: components["schemas"]["WorklistItem"] = {
    ...taskRow("privacy", "Review the disclosure"),
    source: "notice_case",
    category: "system",
    destination: "review",
    subject: { type: "contact", id: "contact", label: "Alice" },
  };
  stubApi({
    "GET /worklist": () => jsonResponse(readingsDay({}, [review])),
    "GET /contacts/contact/360": () =>
      jsonResponse({ type: "not_found", title: "Not found", status: 404 }, 404),
  });
  render(<BriefQueue />);
  await user.click(
    await screen.findByRole("button", {
      name: /Show details for 1, Review the disclosure/,
    }),
  );
  expect(window.location.hash).toContain("selected=notice_case-privacy");
  expect(
    screen.queryByRole("complementary", { name: en["worklist.pane.title"] }),
    "the drawer spent a third of its width repeating the row above it",
  ).toBeNull();
});

it("keeps optional reconnections reachable in the team view of the queue drawer", async () => {
  window.location.hash = "#/home?queue=1&queue_scope=team";
  stubApi({
    "GET /worklist": () =>
      jsonResponse({
        ...readingsDay({}, []),
        optional_relationships: [
          {
            ...taskRow(
              "01930000-0000-7000-8000-000000000031",
              "Demo reconnection",
            ),
            source: "relationship_decay",
            category: "relationships",
            level: 6,
            actions: ["open", "dismiss"],
            because: [],
          },
        ],
      }),
  });
  render(<BriefQueue />);
  const drawer = await screen.findByRole("dialog", {
    name: en["brief.queue.title"],
  });
  expect(
    await within(drawer).findByText(en["worklist.relationships.optional"]),
  ).toBeVisible();
  expect(
    within(drawer).getByText("No recent contact with Demo reconnection"),
  ).toBeVisible();
});

it("reads optional reconnections in the team view only when the reader opens them", async () => {
  window.location.hash = "#/home?queue=1&queue_scope=team";
  const asked: string[] = [];
  stubApi({
    "GET /worklist": (_body, query) => {
      asked.push(query.get("relationships") ?? "");
      if (query.get("relationships") === "omit") {
        return jsonResponse(readingsDay({}, []));
      }
      return jsonResponse({
        ...readingsDay({}, []),
        optional_relationships: [
          {
            ...taskRow("01930000-0000-7000-8000-000000000032", "Quiet buyer"),
            source: "relationship_decay",
            category: "relationships",
            level: 6,
            actions: ["open", "dismiss"],
            because: [],
          },
        ],
      });
    },
  });
  render(<BriefQueue />);
  const drawer = await screen.findByRole("dialog", {
    name: en["brief.queue.title"],
  });
  const show = await within(drawer).findByRole("button", {
    name: en["worklist.relationships.show"],
  });
  expect(asked).not.toContain("include");
  await userEvent.click(show);
  expect(
    await within(drawer).findByText("No recent contact with Quiet buyer"),
  ).toBeVisible();
  expect(asked.filter((value) => value === "include")).toHaveLength(1);
});

it("moves the focus panel to a row when it is pressed in the wide drawer", async () => {
  const user = userEvent.setup();
  writeStored(STORAGE_KEYS.worklistDrawerWide, "1");
  window.location.hash = "#/home?queue=1";
  stubApi({
    "GET /home/deals": () =>
      jsonResponse(
        homeDeals(
          [
            dealRow("a", "act_now", { name: "Pilot rollout" }),
            dealRow("b", "review", { name: "Quarterly audit", rank: 2 }),
          ],
          [],
        ),
      ),
  });
  render(<BriefQueue />);
  const drawer = await screen.findByRole("dialog", {
    name: en["brief.queue.title"],
  });
  const [row] = await within(drawer).findAllByRole("button", {
    name: /Quarterly audit/,
  });
  if (!row) throw new Error("the queue shows no Quarterly audit row");
  await user.click(row);
  expect(row.getAttribute("aria-current")).toBe("true");
});
