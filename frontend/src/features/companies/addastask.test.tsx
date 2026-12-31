// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */

import "@testing-library/jest-dom/vitest";
import type { QueryKey } from "@tanstack/react-query";
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { en } from "../../i18n/en";
import { jsonResponse, render } from "../../testing/brief.testkit";
import { meFixture } from "../../testing/mefixture";
import { useAddAsTask } from "./addastask";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const BODY = {
  subject: "Send the case study",
  source: "manual",
  links: [{ entity_type: "deal", entity_id: "d-1" }],
} as const;

const task = (more: object = {}) => ({
  id: "t-1",
  kind: "task",
  subject: BODY.subject,
  version: 3,
  archivable: true,
  links: BODY.links,
  ...more,
});

const refusal = (detail: string) =>
  jsonResponse({ code: "conflict", title: "Conflict", detail }, 409);

type Answers = Readonly<{
  add: () => Response | Promise<Response>;
  remove?: () => Response;
}>;

/** One row with the control, on a server that gives these answers. */
function row({ add, remove }: Answers) {
  const sent: { route: string; body: string; ifMatch: string | null }[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const { pathname } = new URL(request.url);
      if (pathname === "/v1/me") return jsonResponse(meFixture());
      const route = `${request.method} ${pathname.replace(/^\/v1/, "")}`;
      sent.push({
        route,
        body: await request.clone().text(),
        ifMatch: request.headers.get("If-Match"),
      });
      if (route === "POST /tasks") return add();
      if (route === "DELETE /activities/t-1" && remove) return remove();
      throw new Error(`unexpected ${route}`);
    }),
  );
  const heard = { onOpen: vi.fn(), onAdded: vi.fn(), onUndone: vi.fn() };
  function Row() {
    const { add: addTask, isAdding } = useAddAsTask();
    return (
      <>
        <button
          type="button"
          disabled={isAdding("row-1")}
          onClick={() =>
            addTask({
              itemId: "row-1",
              companyId: "c-1",
              body: { ...BODY, links: [...BODY.links] },
              ...heard,
            })
          }
        >
          Add
        </button>
        <span>{isAdding("row-2") ? "row 2 waits" : "row 2 is free"}</span>
      </>
    );
  }
  const { client } = render(
    <ToastProvider>
      <Row />
      <ToastRegion />
    </ToastProvider>,
  );
  client.setQueryData(["me"], meFixture());
  const stale = (queryKey: QueryKey) =>
    client.getQueryState(queryKey)?.isInvalidated;
  return { client, heard, sent, stale, user: userEvent.setup() };
}

const press = (name: string) => screen.findByRole("button", { name });

describe("adding what a company page lists as a task", () => {
  it("posts the prepared task and refreshes every list that shows it", async () => {
    const { client, heard, sent, stale, user } = row({
      add: () => jsonResponse(task(), 201),
    });
    const lists: QueryKey[] = [
      ["company360", "c-1"],
      ["account-scan", "c-1"],
      ["activities", "company", "c-1"],
      ["activities", "deal", "d-1"],
      ["tasks"],
      ["worklist"],
    ];
    for (const key of lists) client.setQueryData(key, {});
    client.setQueryData(["contact360", "c-9"], {});

    await user.click(await press("Add"));

    await screen.findByText(en["tasks.added"]);
    expect(sent.map(({ route }) => route)).toEqual(["POST /tasks"]);
    expect(JSON.parse(sent[0]?.body ?? "")).toEqual(BODY);
    expect(heard.onAdded).toHaveBeenCalledWith(
      expect.objectContaining({ id: "t-1" }),
    );
    await waitFor(() => expect(lists.filter((key) => !stale(key))).toEqual([]));
    expect(stale(["contact360", "c-9"])).toBe(false);
  });

  it("holds only the pressed row until the server answers", async () => {
    let answer: (response: Response) => void = () => undefined;
    const { user } = row({
      add: () =>
        new Promise<Response>((resolve) => {
          answer = resolve;
        }),
    });
    const button = await press("Add");
    await user.click(button);
    await waitFor(() => expect(button).toBeDisabled());
    expect(screen.getByText("row 2 is free")).toBeInTheDocument();
    answer(jsonResponse(task(), 201));
    await waitFor(() => expect(button).toBeEnabled());
  });

  it("archives the task on Undo, at the version the create answered", async () => {
    const { client, heard, sent, stale, user } = row({
      add: () => jsonResponse(task(), 201),
      remove: () => jsonResponse(task({ version: 4 })),
    });
    await user.click(await press("Add"));
    const undo = await press(en["common.undo"]);
    client.setQueryData(["account-scan", "c-1"], {});
    await user.click(undo);
    await waitFor(() => expect(heard.onUndone).toHaveBeenCalledTimes(1));
    expect(sent.at(-1)).toMatchObject({
      route: "DELETE /activities/t-1",
      ifMatch: "3",
    });
    expect(stale(["account-scan", "c-1"])).toBe(true);
  });

  it.each([
    ["the reader may not archive it", task({ archivable: false }), 201],
    ["the task was there before the press", task(), 200],
  ])("offers Open instead of Undo where %s", async (_, answered, status) => {
    const { heard, sent, user } = row({
      add: () => jsonResponse(answered, status),
    });
    await user.click(await press("Add"));
    await user.click(await press(en["create.addedOpen"]));
    expect(heard.onOpen).toHaveBeenCalledWith("t-1");
    expect(
      screen.queryByRole("button", { name: en["common.undo"] }),
    ).toBeNull();
    expect(sent).toHaveLength(1);
  });

  it("says why the task was not added", async () => {
    const { heard, user } = row({ add: () => refusal("The deal is closed.") });
    await user.click(await press("Add"));
    await screen.findByText(`${en["tasks.addFailed"]} The deal is closed.`);
    expect(heard.onAdded).not.toHaveBeenCalled();
  });

  it("says why the Undo did not remove the task", async () => {
    const { heard, user } = row({
      add: () => jsonResponse(task(), 201),
      remove: () => refusal("A colleague changed it."),
    });
    await user.click(await press("Add"));
    await user.click(await press(en["common.undo"]));
    await screen.findByText(
      `${en["tasks.addUndoFailed"]} A colleague changed it.`,
    );
    expect(heard.onUndone).not.toHaveBeenCalled();
  });
});
