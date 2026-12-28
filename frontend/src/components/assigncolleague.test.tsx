// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { OverflowMenu } from "../design-system/atoms";
import { ToastProvider, ToastRegion } from "../design-system/toast";
import { en as englishCopy } from "../i18n/en";
import type { GrantSpec } from "../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../testing/story-utils";
import { AssignButton, useAssignOnPage } from "./assigncolleague";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

const RITA = "u-42";
const PICK = "Assign to a colleague: Jonas Weber";

function stub(routes: RouteMap, lead: GrantSpec["lead"] = ["read", "update"]) {
  installFetchStub({
    "GET /me": meRoute({ lead }),
    "GET /users": () =>
      jsonResponse({
        data: [
          { id: RITA, display_name: "Rita Reader", email: "rita@example.test" },
        ],
        page: { next_cursor: null },
      }),
    "GET /users/names": () =>
      jsonResponse({ data: [{ id: RITA, display_name: "Rita Reader" }] }),
    ...routes,
  });
}

function show(ui = <AssignButton type="lead" id="l-1" name="Jonas Weber" />) {
  render(
    <StoryProviders>
      <ToastProvider>
        {ui}
        <ToastRegion />
      </ToastProvider>
    </StoryProviders>,
  );
}

it("lists the colleagues and hands the lead to the one picked", async () => {
  const assigned = vi.fn(() => jsonResponse({ id: "l-1", version: 4 }));
  stub({
    "GET /leads/l-1": () => jsonResponse({ id: "l-1", version: 3 }),
    "PATCH /leads/l-1": assigned,
  });
  const user = userEvent.setup();
  show();
  await user.click(await screen.findByRole("button", { name: PICK }));
  const list = await screen.findByRole("dialog", {
    name: englishCopy["record.assign.action"],
  });
  await user.click(
    await within(list).findByRole("option", { name: "Rita Reader" }),
  );
  await waitFor(() =>
    expect(assigned).toHaveBeenCalledWith(
      { owner_id: RITA },
      expect.anything(),
    ),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

it("leads its line with a glyph in a menu, and draws none on a row", async () => {
  stub({});
  const glyphs = () =>
    screen
      .getAllByRole("button", { name: PICK })
      .map((button) => button.querySelector(".action-glyph") !== null);
  show(
    <OverflowMenu label="More" glyphs="action">
      <AssignButton type="lead" id="l-1" name="Jonas Weber" />
    </OverflowMenu>,
  );
  await userEvent.click(await screen.findByRole("button", { name: "More" }));
  await screen.findByRole("button", { name: PICK });
  expect(glyphs()).toEqual([true]);
  cleanup();
  show();
  await screen.findByRole("button", { name: PICK });
  expect(glyphs()).toEqual([false]);
});

it("names the colleague who already has the lead, and lists nobody", async () => {
  stub({
    "GET /leads/l-1": () =>
      jsonResponse({ id: "l-1", version: 4, owner_id: RITA, writable: false }),
  });
  show();
  await userEvent
    .setup()
    .click(await screen.findByRole("button", { name: PICK }));
  expect(await screen.findByText("Rita Reader has it now")).toBeVisible();
  expect(screen.queryByRole("dialog")).toBeNull();
});

// Two colleagues hold the list open at once. The slower pick is refused, and
// the reader learns who was first.
it("says who was first when a colleague assigns it meanwhile", async () => {
  let owner: string | undefined;
  stub({
    "GET /leads/l-1": () =>
      jsonResponse({ id: "l-1", version: owner ? 4 : 3, owner_id: owner }),
    "PATCH /leads/l-1": () => {
      owner = RITA;
      return jsonResponse(
        { title: "Conflict", status: 409, code: "version_skew" },
        409,
      );
    },
  });
  const user = userEvent.setup();
  show();
  await user.click(await screen.findByRole("button", { name: PICK }));
  await user.click(await screen.findByRole("option", { name: "Rita Reader" }));
  expect(await screen.findByText("Rita Reader has it now")).toBeVisible();
});

// The colleague's record is out of an own-records reader's sight.
it("still says a colleague was first when the record can no longer be read", async () => {
  let taken = false;
  stub({
    "GET /leads/l-1": () =>
      taken
        ? jsonResponse({ title: "Not Found", status: 404 }, 404)
        : jsonResponse({ id: "l-1", version: 3 }),
    "PATCH /leads/l-1": () => {
      taken = true;
      return jsonResponse(
        { title: "Forbidden", status: 403, code: "permission_denied" },
        403,
      );
    },
  });
  const user = userEvent.setup();
  show();
  await user.click(await screen.findByRole("button", { name: PICK }));
  await user.click(await screen.findByRole("option", { name: "Rita Reader" }));
  expect(
    await screen.findByText(englishCopy["record.assign.taken"]),
  ).toBeVisible();
});

// Somebody edited the lead meanwhile, and nobody took it. The same list picks
// again, at the version the lead has now.
it("picks again from the same list after the lead was only edited", async () => {
  let version = 3;
  stub({
    "GET /leads/l-1": () => jsonResponse({ id: "l-1", version }),
    "PATCH /leads/l-1": async () => {
      // As over a network, the list is shown pending before the answer.
      await new Promise((answer) => setTimeout(answer, 20));
      if (version === 4) return jsonResponse({ id: "l-1", version: 5 });
      version = 4;
      return jsonResponse(
        { title: "Conflict", status: 409, code: "version_skew" },
        409,
      );
    },
  });
  const versions: (string | null)[] = [];
  const answers = globalThis.fetch;
  vi.stubGlobal("fetch", (input: RequestInfo | URL, init?: RequestInit) => {
    const request = new Request(input, init);
    if (request.method === "PATCH")
      versions.push(request.headers.get("If-Match"));
    return answers(request);
  });
  const user = userEvent.setup();
  show();
  await user.click(await screen.findByRole("button", { name: PICK }));
  await user.click(await screen.findByRole("option", { name: "Rita Reader" }));
  expect(await screen.findByRole("alert")).toBeVisible();
  expect(screen.queryByText(englishCopy["record.assign.taken"])).toBeNull();
  await user.click(screen.getByRole("option", { name: "Rita Reader" }));
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  expect(versions).toEqual(["3", "4"]);
});

it("blames no colleague when the lead cannot be read after a failed pick", async () => {
  let down = false;
  stub({
    "GET /leads/l-1": () =>
      down
        ? jsonResponse({ title: "Unavailable", status: 503 }, 503)
        : jsonResponse({ id: "l-1", version: 3 }),
    "PATCH /leads/l-1": () => {
      down = true;
      return jsonResponse({ title: "Unavailable", status: 503 }, 503);
    },
  });
  const user = userEvent.setup();
  show();
  await user.click(await screen.findByRole("button", { name: PICK }));
  await user.click(await screen.findByRole("option", { name: "Rita Reader" }));
  expect(
    await screen.findByText(englishCopy["record.assign.unread"]),
  ).toBeVisible();
  expect(screen.queryByText(englishCopy["record.assign.taken"])).toBeNull();
});

it("can be tried again after a read that failed", async () => {
  let reads = 0;
  stub({
    "GET /leads/l-1": () => {
      reads += 1;
      return reads === 1
        ? jsonResponse({ title: "Unavailable", status: 503 }, 503)
        : jsonResponse({ id: "l-1", version: 3 });
    },
  });
  const user = userEvent.setup();
  show();
  const button = await screen.findByRole("button", { name: PICK });
  await user.click(button);
  expect(
    await screen.findByText(englishCopy["record.assign.unread"]),
  ).toBeVisible();
  await user.click(button);
  expect(
    await screen.findByRole("option", { name: "Rita Reader" }),
  ).toBeVisible();
});

it("shows why a contact could not be handed on, and leaves it with nobody", async () => {
  const claimed = vi.fn(() => jsonResponse({ id: "c-1", version: 4 }));
  stub({
    "GET /me": meRoute({ contact: ["read", "update"] }),
    "GET /contacts/c-1": () => jsonResponse({ id: "c-1", version: 3 }),
    "POST /records/contact/c-1/claim": claimed,
    "PATCH /contacts/c-1": () =>
      jsonResponse(
        {
          title: "Unprocessable",
          status: 422,
          detail: "Pick an active colleague.",
        },
        422,
      ),
  });
  const user = userEvent.setup();
  show(<AssignButton type="contact" id="c-1" name="Jonas Weber" />);
  await user.click(await screen.findByRole("button", { name: PICK }));
  await user.click(await screen.findByRole("option", { name: "Rita Reader" }));
  expect(await screen.findByText(/Pick an active colleague/)).toBeVisible();
  expect(screen.queryByText(/has it now/)).toBeNull();
  expect(claimed).not.toHaveBeenCalled();
});

it("offers nothing to a reader who may not change leads", async () => {
  const me = vi.fn(meRoute({ lead: ["read"] }));
  stub({ "GET /me": me }, ["read"]);
  show();
  await waitFor(() => expect(me).toHaveBeenCalled());
  expect(screen.queryByRole("button")).toBeNull();
});

function Page() {
  return <>{useAssignOnPage("lead", { id: "l-1" }).list}</>;
}

it("opens the list from the link in the mail", async () => {
  window.location.hash = "#/leads/l-1?action=assign";
  stub({ "GET /leads/l-1": () => jsonResponse({ id: "l-1", version: 3 }) });
  show(<Page />);
  const list = await screen.findByRole("dialog", {
    name: englishCopy["record.assign.action"],
  });
  await within(list).findByRole("option", { name: "Rita Reader" });
  await userEvent.setup().keyboard("{Escape}");
  await waitFor(() => expect(window.location.hash).toBe("#/leads/l-1"));
});
