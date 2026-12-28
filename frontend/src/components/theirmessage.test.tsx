// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */

import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../i18n/en";
import { jsonResponse, render, stubApi } from "../testing/brief.testkit";
import { meFixture } from "../testing/mefixture";
import { TheirMessage } from "./theirmessage";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const ID = "01a05500-0000-7000-8000-0000000000a1";
const activity = (over: object = {}) => ({
  id: ID,
  kind: "email",
  subject: "Demo",
  body: "Do you have time for a demo this week?",
  version: 1,
  occurred_at: "2026-06-05T03:38:00Z",
  occurred_precision: "instant",
  links: [],
  source: "import",
  is_done: false,
  ...over,
});

function show(answer: () => Response) {
  stubApi({
    "GET /me": () => jsonResponse(meFixture({ allow: { activity: ["read"] } })),
    [`GET /activities/${ID}`]: answer,
  });
  render(
    <TheirMessage
      id={ID}
      name="Mareike"
      wrote={{ at: "2026-06-05T03:38:00Z", precision: "instant" }}
    />,
  );
}

it("shows who wrote and their words with nothing to press first", async () => {
  show(() => jsonResponse(activity()));
  expect(
    await screen.findByText("Do you have time for a demo this week?"),
  ).toBeTruthy();
  const message = screen.getByRole("region", { name: "Mareike wrote" });
  expect(message.textContent).toMatch(/Mareike wrote.*5 Jun/);
  expect(message.querySelector("[data-voice]")).toBeNull();
});

it("says a message is withheld and shows none of it", async () => {
  show(() => jsonResponse(activity({ content_state: "withheld" })));
  expect(
    await screen.findByText(en["activity.detail.withheldReason"]),
  ).toBeTruthy();
  expect(screen.queryByText(/demo this week/)).toBeNull();
});

it("says a message has no text", async () => {
  show(() => jsonResponse(activity({ body: "" })));
  expect(await screen.findByText(en["email.thread.noText"])).toBeTruthy();
});

it("reads a message again after a failed read", async () => {
  let answered = 0;
  show(() => {
    answered += 1;
    return answered === 1
      ? jsonResponse({ title: "Unavailable", status: 503 }, 503)
      : jsonResponse(activity());
  });
  await userEvent.click(
    await screen.findByRole("button", { name: en["common.retry"] }),
  );
  expect(await screen.findByText(/demo this week/)).toBeTruthy();
});
