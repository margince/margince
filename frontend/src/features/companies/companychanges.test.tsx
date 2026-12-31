// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */

import "@testing-library/jest-dom/vitest";
import {
  type ByRoleOptions,
  cleanup,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { translate } from "../../i18n";
import { en } from "../../i18n/en";
import { jsonResponse, render } from "../../testing/brief.testkit";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { accountScanKey } from "./accountscan";
import { CompanyChanges } from "./companychanges";
import { signalFixture, technologyFixture } from "./companychanges.fixtures";
import type { Signal } from "./companychanges.fold";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const MAY_DO_BOTH: GrantSpec = {
  signal: ["read", "update"],
  activity: ["read", "create", "delete"],
};

const skewed = () =>
  jsonResponse(
    { title: "Conflict", status: 409, code: "version_skew", detail: "changed" },
    409,
  );

type Server = Readonly<{
  signals?: readonly Signal[];
  allow?: GrantSpec;
  seat?: "full" | "read";
  /** Signals a colleague changed after this page was read. */
  moved?: readonly string[];
  pageSize?: number;
  /** Whether this reader may change the company itself. */
  writable?: boolean;
  /** Answers the list read in place of the signals. */
  list?: () => Response | Promise<Response>;
}>;

/** The section on a server that keeps each signal's status and version. */
function section({
  signals = [],
  allow = MAY_DO_BOTH,
  seat = "full",
  moved = [],
  pageSize = 50,
  writable = true,
  list,
}: Server) {
  const kept = new Map(signals.map((signal) => [signal.id, signal]));
  const sent: { route: string; body: unknown; ifMatch: string | null }[] = [];
  const answerList = (url: URL) => {
    const open = [...kept.values()].filter(({ status }) => status === "open");
    const from = Number(url.searchParams.get("cursor") ?? 0);
    const next = from + pageSize;
    const more = next < open.length;
    return jsonResponse({
      data: open.slice(from, next),
      page: { has_more: more, next_cursor: more ? String(next) : null },
    });
  };
  const patch = (
    id: string,
    status: Signal["status"],
    ifMatch: string | null,
  ) => {
    const signal = kept.get(id);
    if (!signal || moved.includes(id) || ifMatch !== String(signal.version)) {
      return skewed();
    }
    const written = { ...signal, status, version: (signal.version ?? 0) + 1 };
    kept.set(id, written);
    return jsonResponse(written);
  };
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const url = new URL(request.url);
      const path = url.pathname.replace(/^\/v1/, "");
      if (path === "/me") return jsonResponse(meFixture({ allow, seat }));
      const route = `${request.method} ${path}`;
      if (route === "GET /signals") return list?.() ?? answerList(url);
      const text = await request.clone().text();
      const body = text ? JSON.parse(text) : undefined;
      const ifMatch = request.headers.get("If-Match");
      sent.push({ route, body, ifMatch });
      if (path.startsWith("/signals/")) {
        return patch(path.slice("/signals/".length), body.status, ifMatch);
      }
      if (route === "POST /tasks") {
        return jsonResponse(
          { id: "task-1", version: 1, archivable: true, links: body.links },
          201,
        );
      }
      if (route === "DELETE /activities/task-1") {
        return jsonResponse({ id: "task-1", version: 2 });
      }
      throw new Error(`unexpected ${route}`);
    }),
  );
  const onOpenTask = vi.fn();
  const { client } = render(
    <ToastProvider>
      <CompanyChanges
        company={{ id: "o-1", writable }}
        onOpenTask={onOpenTask}
      />
      <ToastRegion />
    </ToastProvider>,
  );
  return {
    client,
    sent,
    user: userEvent.setup(),
    statusOf: (id: string) => kept.get(id)?.status,
  };
}

const button = (name: ByRoleOptions["name"]) =>
  screen.findByRole("button", { name });
const rowSaying = async (text: string) => {
  const row = (await screen.findByText(text)).closest("li");
  if (!row) throw new Error(`"${text}" stands in no row`);
  return row;
};
const startingWith = (text: string) => (said: string) => said.startsWith(text);
const DISMISS_FAILED = startingWith(en["co.changes.dismissFailed"]);
const technology = (parts: string) =>
  translate("en", "co.changes.tech.title", { parts });
const HAMBURG = "Opens a second office in Hamburg";

describe("a change on the list", () => {
  it("says what changed, its kind, its day and how serious it is", async () => {
    section({
      signals: [
        signalFixture({
          kind: "contract_ended",
          severity: "warn",
          summary: "Contract ends on 31 March",
        }),
      ],
    });

    const row = await rowSaying("Contract ends on 31 March");
    expect(row).toHaveTextContent(en["signal.kind.contract_ended"]);
    expect(within(row).getByText("Important")).toHaveClass("sr-only");
    expect(row).toHaveTextContent("10 Aug");
    expect(
      screen.getByRole("heading", { name: en["co.changes.title"] }),
    ).toBeInTheDocument();
  });

  it("links the first cited page a browser can open, and only pages", async () => {
    const cited = (source_type: "page" | "activity", source_id: string) => ({
      snippet: "…",
      source_type,
      source_id,
    });
    section({
      signals: [
        signalFixture({
          id: "news",
          evidence: [
            cited("page", "javascript:alert(1)"),
            cited("page", "https://brandt.example/news/hamburg"),
          ],
        }),
        signalFixture({
          id: "own",
          summary: "Two meetings booked and none held",
          evidence: [cited("activity", "01a04fdf-7a3c-75f6-bdf6-5f868ea3a705")],
        }),
        signalFixture({
          id: "unusable",
          summary: "Nothing to open",
          evidence: [cited("page", "javascript:alert(1)")],
        }),
      ],
    });

    const link = await screen.findByRole("link");
    expect(link).toHaveAccessibleName("Read announcement");
    expect(link).toHaveAttribute("href", "https://brandt.example/news/hamburg");
    expect(link).toHaveAttribute("target", "_blank");
    expect(link.getAttribute("rel")?.split(/\s+/)).toEqual(
      expect.arrayContaining(["noopener", "noreferrer"]),
    );
    expect(link.closest("li")).toHaveTextContent(HAMBURG);
  });

  it("opens the project a change is about", async () => {
    section({
      signals: [
        signalFixture({
          kind: "project_gone_quiet",
          entity_type: "project",
          entity_id: "pr-1",
        }),
      ],
    });

    expect(
      await screen.findByRole("link", { name: en["co.signals.openProject"] }),
    ).toHaveAttribute("href", expect.stringContaining("projects/pr-1"));
  });

  it("draws the row of a newer server's evidence shape", async () => {
    section({
      list: () =>
        jsonResponse({
          data: [{ ...signalFixture(), evidence: {} }],
          page: { has_more: false },
        }),
    });

    expect(await screen.findByText(HAMBURG)).toBeInTheDocument();
  });
});

describe("the technology row", () => {
  const website = [
    technologyFixture("wp-new", "appeared", "WordPress", "2026-08-01"),
    technologyFixture("wp-gone", "gone", "WordPress", "2026-08-05"),
    technologyFixture("sap", "gone", "SAP", "2026-08-04"),
    technologyFixture("pa", "appeared", "Plausible Analytics", "2026-08-03"),
  ];

  it("counts and names the newest readings, and opens to each with its day", async () => {
    const { user } = section({ signals: website });

    const row = await rowSaying(technology("2 gone, 1 new"));
    expect(row).toHaveTextContent(
      "Gone: WordPress, SAP · New: Plausible Analytics",
    );

    await user.click(await button(en["co.changes.tech.show"]));

    const opened = within(row).getAllByRole("listitem");
    expect(opened.map((change) => change.textContent)).toEqual([
      expect.stringMatching(/^No longer uses WordPress.*5 Aug/),
      expect.stringMatching(/^No longer uses SAP.*4 Aug/),
      expect.stringMatching(/^Now uses Plausible Analytics.*3 Aug/),
    ]);
    expect(await button(en["co.changes.tech.hide"])).toHaveAttribute(
      "aria-expanded",
      "true",
    );
  });

  it("dismisses every change under it, and one Undo brings all back", async () => {
    const { user, statusOf } = section({ signals: website });
    const statuses = () => website.map(({ id }) => statusOf(id));

    await user.click(await button(startingWith(`Dismiss: ${technology("")}`)));
    await screen.findByText(en["co.changes.empty"]);
    expect(statuses()).toEqual(website.map(() => "dismissed"));

    await user.click(await button("Undo"));
    await screen.findByText(startingWith(technology("")));
    expect(statuses()).toEqual(website.map(() => "open"));
    expect(screen.getByText(en["co.changes.restored"])).toBeInTheDocument();
  });

  it("says once how many changes stayed, shows those, and brings the rest back", async () => {
    const { user, statusOf } = section({ signals: website, moved: ["sap"] });

    await user.click(await button(startingWith(`Dismiss: ${technology("")}`)));

    expect(
      await screen.findByText("1 of 4 changes was not dismissed."),
    ).toBeInTheDocument();
    expect(await screen.findByText("No longer uses SAP")).toBeInTheDocument();
    expect(screen.queryByText(en["co.changes.dismissed"])).toBeNull();
    expect(screen.queryByText(DISMISS_FAILED)).toBeNull();
    expect(statusOf("pa")).toBe("dismissed");
    expect(statusOf("sap")).toBe("open");

    await user.click(await button("Undo"));
    await screen.findByText(startingWith(technology("")));
    expect(statusOf("pa")).toBe("open");
  });
});

describe("dismissing a change", () => {
  it("pins the write to the version read, and Undo to the version it left", async () => {
    const { user, sent } = section({
      signals: [signalFixture({ version: 4 })],
    });

    await user.click(await button(`Dismiss: ${HAMBURG}`));
    await screen.findByText(en["co.changes.dismissed"]);
    await user.click(await button("Undo"));
    await screen.findByText(HAMBURG);

    expect(sent).toEqual([
      {
        route: "PATCH /signals/s-1",
        body: { status: "dismissed" },
        ifMatch: "4",
      },
      { route: "PATCH /signals/s-1", body: { status: "open" }, ifMatch: "5" },
    ]);
  });

  it("has the suggestions read again, on the way out and on the way back", async () => {
    const { user, client } = section({ signals: [signalFixture()] });
    const scan = accountScanKey("o-1");
    const outdated = () => client.getQueryState(scan)?.isInvalidated;

    client.setQueryData(scan, {});
    await user.click(await button(`Dismiss: ${HAMBURG}`));
    await waitFor(() => expect(outdated()).toBe(true));

    client.setQueryData(scan, {});
    await user.click(await button("Undo"));
    await waitFor(() => expect(outdated()).toBe(true));
  });

  it("keeps the row and says why when a colleague changed it first", async () => {
    const { user } = section({ signals: [signalFixture()], moved: ["s-1"] });

    await user.click(await button(`Dismiss: ${HAMBURG}`));

    expect(await screen.findByText(DISMISS_FAILED)).toBeInTheDocument();
    expect(screen.getByText(HAMBURG)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Undo" })).toBeNull();
  });
});

describe("where focus goes when a row leaves", () => {
  const first = signalFixture({ id: "a", summary: "First" });
  const second = signalFixture({
    id: "b",
    summary: "Second",
    detected_at: "2026-08-01T09:00:00Z",
  });
  const website = [
    technologyFixture("sap", "gone", "SAP", "2026-08-05"),
    technologyFixture("pa", "gone", "Plausible", "2026-08-04"),
    technologyFixture("wp", "gone", "WordPress", "2026-08-03"),
  ];

  it.each([
    ["the next row", "Dismiss: First", "Add as task: Second"],
    ["the row before the last", "Dismiss: Second", "Add as task: First"],
  ])("goes to %s", async (_where, pressed, landed) => {
    const { user } = section({ signals: [first, second] });

    await user.click(await button(pressed));

    await waitFor(async () => expect(await button(landed)).toHaveFocus());
  });

  it("goes to the technology row when one of its changes leaves", async () => {
    const { user } = section({ signals: website });

    await user.click(await button(en["co.changes.tech.show"]));
    await user.click(await button("Dismiss: No longer uses SAP"));

    await screen.findByText(technology("2 gone"));
    expect(await button(en["co.changes.tech.hide"])).toHaveFocus();
  });

  it("goes to the change that stays when it was the technology row's last but one", async () => {
    const { user } = section({ signals: [first, ...website.slice(0, 2)] });

    await user.click(await button(en["co.changes.tech.show"]));
    await user.click(await button("Dismiss: No longer uses SAP"));

    await waitFor(async () =>
      expect(
        await button("Add as task: No longer uses Plausible"),
      ).toHaveFocus(),
    );
  });
});

describe("adding a change as a task", () => {
  const stalled = signalFixture({
    id: "stall",
    kind: "stalled_deal",
    summary: "The retrofit deal has stalled",
    entity_type: "deal",
    entity_id: "d-1",
  });

  it("files it on the company and the change's own record, and Undo takes both back", async () => {
    const { user, sent, statusOf } = section({ signals: [stalled] });

    await user.click(await button(`Add as task: ${stalled.summary}`));
    await screen.findByText("Task added");
    await screen.findByText(en["co.changes.empty"]);
    expect(sent[0]).toMatchObject({
      route: "POST /tasks",
      body: {
        subject: stalled.summary,
        task_type: "review",
        source: "manual",
        links: [
          { entity_type: "company", entity_id: "o-1" },
          { entity_type: "deal", entity_id: "d-1" },
        ],
      },
    });
    expect(statusOf("stall")).toBe("acknowledged");

    await user.click(await button("Undo"));
    await screen.findByText(stalled.summary);
    expect(statusOf("stall")).toBe("open");
    expect(sent.map(({ route }) => route)).toContain(
      "DELETE /activities/task-1",
    );
  });

  it("says that the task stands where only the change could not be cleared, and makes no second one", async () => {
    const { user, sent } = section({ signals: [stalled], moved: ["stall"] });

    await user.click(await button(`Add as task: ${stalled.summary}`));

    expect(
      await screen.findByText(startingWith(en["co.changes.addedStillListed"])),
    ).toBeInTheDocument();
    expect(screen.queryByText(DISMISS_FAILED)).toBeNull();

    const add = await button(`Add as task: ${stalled.summary}`);
    await waitFor(() =>
      expect(add).toHaveAccessibleDescription(en["tasks.added"]),
    );
    await user.click(add);
    expect(sent.filter(({ route }) => route === "POST /tasks")).toHaveLength(1);

    // The refusal stands in front of the added task's own message.
    await user.click(await button(en["common.close"]));
    await user.click(await button(en["common.undo"]));
    await waitFor(() => expect(add).not.toHaveAccessibleDescription());
  });

  it("is not offered on a company the reader may not change", async () => {
    section({ signals: [stalled], writable: false });

    await button(`Dismiss: ${stalled.summary}`);
    expect(screen.queryByRole("button", { name: /^Add as task/ })).toBeNull();
  });

  it("leaves the change open for a reader who may not mark it", async () => {
    const { user, sent } = section({
      signals: [stalled],
      allow: { signal: ["read"], activity: ["read", "create"] },
    });

    const add = await button(`Add as task: ${stalled.summary}`);
    await user.click(add);
    await waitFor(() =>
      expect(add).toHaveAccessibleDescription(en["tasks.added"]),
    );
    await user.click(add);

    expect(sent.map(({ route }) => route)).toEqual(["POST /tasks"]);
    expect(screen.queryByRole("button", { name: /^Dismiss: / })).toBeNull();
  });
});

describe("what the section says without rows, or without verbs", () => {
  it.each<[string, Partial<Server>]>([
    ["holds no grant", { allow: { signal: ["read"] } }],
    ["has a read seat", { seat: "read" }],
  ])("draws no verb for a reader who %s", async (_who, server) => {
    section({ signals: [signalFixture()], ...server });

    await screen.findByText(HAMBURG);
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("says that nothing changed", async () => {
    section({});
    expect(await screen.findByText(en["co.changes.empty"])).toBeInTheDocument();
  });

  it("says that the role hides it", async () => {
    section({
      list: () =>
        jsonResponse(
          { title: "Forbidden", status: 403, code: "permission_denied" },
          403,
        ),
    });
    expect(await screen.findByText(en["state.withheld"])).toBeInTheDocument();
  });

  it("reads again after a failure", async () => {
    let failed = false;
    const { user } = section({
      list: () => {
        if (failed)
          return jsonResponse({
            data: [signalFixture()],
            page: { has_more: false },
          });
        failed = true;
        return jsonResponse({ title: "Broken", status: 500 }, 500);
      },
    });

    await user.click(await button("Retry"));
    expect(await screen.findByText(HAMBURG)).toBeInTheDocument();
  });

  it("counts the rows read as a floor while there are more, and reads them", async () => {
    const { user } = section({
      pageSize: 2,
      signals: [1, 2, 3].map((at) =>
        signalFixture({ id: `s-${at}`, summary: `Change ${at}` }),
      ),
    });

    await screen.findByText("2+");
    expect(screen.queryByText("Change 3")).toBeNull();

    await user.click(await button("Show more"));

    expect(await screen.findByText("Change 3")).toBeInTheDocument();
    expect(screen.getByText("3")).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Show more" })).toBeNull();
  });
});
