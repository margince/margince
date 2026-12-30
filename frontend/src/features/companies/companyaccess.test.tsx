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
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { ToastProvider } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import {
  company,
  emptyPage,
  jsonResponse,
} from "../../testing/company.fixtures";
import { stubFetch } from "../../testing/company.testkit";
import { meFixture } from "../../testing/mefixture";
import { CompanyScreen } from "./companies";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

const accessTitle = new RegExp(en["recordAccess.company.title"]);

const chip = () => screen.findByRole("button", { name: accessTitle });

async function openAccess(user: UserEvent) {
  await user.click(await chip());
  return screen.findByRole("region", { name: accessTitle });
}

async function choose(
  user: UserEvent,
  panel: HTMLElement,
  key: "owner" | "workspace",
) {
  const answer = new RegExp(`^${en[`recordAccess.option.${key}`]}`);
  await user.click(within(panel).getByRole("radio", { name: answer }));
  await user.click(
    within(panel).getByRole("button", { name: en["record.save"] }),
  );
}

function audienceOf(body: unknown): "owner" | "workspace" {
  const visibility =
    typeof body === "object" && body !== null && "visibility" in body
      ? body.visibility
      : undefined;
  if (visibility !== "owner" && visibility !== "workspace") {
    throw new Error(`Expected a visibility write, got ${JSON.stringify(body)}`);
  }
  return visibility;
}

it("redraws the access chip after a write, and writes again on the new version", async () => {
  const user = userEvent.setup();
  // The header reads the company from `["company", id]`, not from the 360, so
  // a write has to refresh that read before the next one can pin its version.
  const session = meFixture({ allow: { company: ["read", "update"] } });
  let version = 1;
  let visibility: "owner" | "workspace" = "owner";
  const writes: { version: string | null; body: unknown }[] = [];
  stubFetch(async (url, method, request) => {
    const path = new URL(url).pathname;
    if (path.endsWith("/me")) return jsonResponse(session);
    if (!path.endsWith("/companies/o-1")) return emptyPage();
    if (method === "PATCH") {
      const pinned = request.headers.get("If-Match");
      const body: unknown = await request.json();
      writes.push({ version: pinned, body });
      if (pinned !== String(version))
        return jsonResponse({ status: 409, code: "version_skew" }, 409);
      visibility = audienceOf(body);
      version++;
    }
    return jsonResponse({
      ...company,
      owner_id: session.user.id,
      visibility,
      version,
    });
  });
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ToastProvider>
          <CompanyScreen id="o-1" />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  const panel = await openAccess(user);
  await choose(user, panel, "workspace");
  await waitFor(async () =>
    expect((await chip()).textContent).toContain(
      en["recordAccess.option.workspace"],
    ),
  );
  await choose(user, panel, "owner");
  await waitFor(async () =>
    expect((await chip()).textContent).toContain(
      en["recordAccess.option.owner"],
    ),
  );
  expect(writes).toEqual([
    { version: "1", body: { visibility: "workspace" } },
    { version: "2", body: { visibility: "owner" } },
  ]);
});
