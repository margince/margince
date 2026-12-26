/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { useResumedGrant } from "../lib/overnight-grant";
import {
  keepActsForProvider,
  onReauthentication,
} from "../lib/reauthentication";
import { grantsResponse } from "../testing/agent-grants.fixtures";
import { installFetchStub, jsonResponse } from "../testing/story-utils";
import { OvernightStoppedBanner } from "./overnightstoppedbanner";

const MEMBER = "0190b7a2-0000-7000-8000-000000000001";
const BRIEF = ["morning_brief", "overnight_at_risk_sweep"];
const EVERYTHING = [...BRIEF, "home_review"];

function Banner({ member }: Readonly<{ member?: string }>) {
  useResumedGrant(member);
  return <OvernightStoppedBanner />;
}

function show(member?: string) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  client.setQueryData(["me"], { user: { id: MEMBER } });
  return render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <Banner member={member} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

/** A server on which these agents stopped, and which starts or ends each one it is told to. */
function serverWith(stopped: readonly string[], refuse?: () => Response) {
  const state = new Map(stopped.map((spec) => [spec, "stopped"]));
  const writes: [string, unknown][] = [];
  installFetchStub({
    "GET /me/agent-grants": () =>
      grantsResponse("granted", (spec) => state.get(spec) !== "stopped"),
    ...Object.fromEntries(
      EVERYTHING.map((spec) => [
        `PUT /me/agent-grants/${spec}`,
        (body: unknown) => {
          writes.push([spec, body]);
          if (refuse) return refuse();
          state.set(spec, "answered");
          return jsonResponse({ spec });
        },
      ]),
    ),
  });
  return writes;
}

afterEach(() => {
  cleanup();
  sessionStorage.clear();
  vi.unstubAllGlobals();
});

it("is not there while everything runs", async () => {
  let asked = 0;
  installFetchStub({
    "GET /me/agent-grants": () => {
      asked++;
      return grantsResponse("granted");
    },
  });
  const { container } = show();
  await waitFor(() => expect(asked).toBe(1));
  expect(container.querySelector(".appbanner")).toBeNull();
});

it.each([
  ["brief", BRIEF, "overnightGrant.stoppedBriefTitle"],
  ["Home", ["home_review"], "overnightGrant.stoppedHomeTitle"],
  ["both", EVERYTHING, "overnightGrant.stoppedBothTitle"],
] as const)(
  "turns on again what stopped, and only that: %s",
  async (_name, stopped, title) => {
    const writes = serverWith(stopped);
    show();
    expect(await screen.findByText(en[title])).toBeTruthy();
    expect(screen.getByText(/20 Aug 2026/)).toBeTruthy();
    await userEvent.click(
      screen.getByRole("button", { name: en["overnightGrant.turnOn"] }),
    );
    await waitFor(() => expect(screen.queryByText(en[title])).toBeNull());
    expect(writes).toEqual(stopped.map((spec) => [spec, { granted: true }]));
  },
);

it("keeps it off on the member's word", async () => {
  const writes = serverWith(BRIEF);
  show();
  await userEvent.click(
    await screen.findByRole("button", { name: en["overnightGrant.keepOff"] }),
  );
  await waitFor(() =>
    expect(writes).toEqual(BRIEF.map((spec) => [spec, { granted: false }])),
  );
});

/** Presses Turn on, and leaves for the provider when asked to prove it is them. */
async function leaveForProvider() {
  const refused = serverWith(BRIEF, () =>
    jsonResponse({ code: "recent_sign_in_required", detail: "" }, 403),
  );
  const stop = onReauthentication(() => new Promise<boolean>(() => {}));
  const page = show();
  await userEvent.click(
    await screen.findByRole("button", { name: en["overnightGrant.turnOn"] }),
  );
  await waitFor(() => expect(refused).toHaveLength(1));
  keepActsForProvider();
  stop();
  page.unmount();
}

it("finishes after the provider brought the same member back, once", async () => {
  await leaveForProvider();
  const writes = serverWith(BRIEF);
  show(MEMBER).unmount();
  show(MEMBER);
  await waitFor(() => expect(writes).toHaveLength(2));
  expect(writes).toEqual(BRIEF.map((spec) => [spec, { granted: true }]));
});

it("turns nothing on for somebody else the provider signed in", async () => {
  await leaveForProvider();
  const writes = serverWith(BRIEF);
  show("0190b7a2-0000-7000-8000-000000000002");
  await screen.findByText(en["overnightGrant.stoppedBriefTitle"]);
  expect(writes).toEqual([]);
});
