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
import { ToastProvider, ToastRegion } from "../design-system/toast";
import { en as englishCopy } from "../i18n/en";
import { type GrantSpec, meFixture } from "../testing/mefixture";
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

// The contact is taken before it is handed on. When the second step is refused,
// it is the reader's, and they read why instead of their own name.
it("shows why a contact could not be handed on after it was taken", async () => {
  let owner: string | undefined;
  stub({
    "GET /me": meRoute({ contact: ["read", "update"] }),
    "GET /contacts/c-1": () =>
      jsonResponse({ id: "c-1", version: 3, owner_id: owner, writable: true }),
    "POST /records/contact/c-1/claim": () => {
      owner = meFixture().user.id;
      return jsonResponse({ id: "c-1", version: 4 });
    },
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
