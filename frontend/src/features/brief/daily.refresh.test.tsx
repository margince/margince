/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { act, cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { homeDeals } from "../../testing/home.fixtures";
import { stubPhoneViewport } from "../../testing/shellharness";
import { DailyHead } from "./daily";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});
function header(
  coverage: "pending" | "unavailable" | "complete",
  as_of?: string,
  next_review?: string,
  refresh_state?: "queued" | "running" | "idle" | "failed",
) {
  return (
    <DailyHead
      page="front"
      firstName={null}
      dials={null}
      data={homeDeals([], [], {
        refresh_state,
        review: { coverage, as_of, next_review, decisions: [] },
      })}
    />
  );
}
it("shows a future slot only while waiting for the first readable review", () => {
  const slot = "2099-12-17T07:30:00Z";
  const view = render(header("pending", undefined, slot));
  expect(screen.getByText(/Next slot from/).textContent).toMatch(/17/);
  view.rerender(header("pending", "2026-12-17T07:00:00Z", slot));
  expect(screen.getByText(/Prepared at/)).toBeTruthy();
  view.rerender(header("pending", undefined, "2001-01-01T00:00:00Z"));
  expect(screen.queryByText(/Next slot from/)).toBeNull();
  view.rerender(header("unavailable", undefined, slot));
  expect(screen.queryByText(/Next slot from/)).toBeNull();
});
it("keeps the preparation time and follows the server job across reload", async () => {
  const user = userEvent.setup();
  const calls = stubApi({
    "POST /home/review/refresh": () => new Response(null, { status: 202 }),
  });
  const view = render(header("complete", "2026-12-17T07:30:00Z"));
  const request = () =>
    screen.getByRole("button", { name: en["home.refresh.request"] });
  await user.click(request());
  expect(await screen.findByText(en["home.refresh.queued"])).toBeTruthy();
  expect(request().hasAttribute("disabled")).toBe(true);
  view.rerender(
    header("complete", "2026-12-17T07:30:00Z", undefined, "running"),
  );
  expect((await screen.findByRole("status")).textContent).toBe(
    en["agent.activity.homeReview.running"],
  );
  expect(screen.getByText(/Prepared at/)).toBeTruthy();
  expect(request().hasAttribute("disabled")).toBe(true);
  expect(calls.filter((c) => c.path === "/home/review/refresh")).toHaveLength(
    1,
  );
  view.rerender(
    header("complete", "2026-12-17T07:30:00Z", undefined, "failed"),
  );
  expect(screen.getByText(en["agent.activity.homeReview.failed"])).toBeTruthy();
  expect(screen.getByText(/Prepared at/)).toBeTruthy();
  view.rerender(header("complete", "2026-12-18T07:30:00Z"));
  expect(request().hasAttribute("disabled")).toBe(false);
  view.rerender(header("unavailable"));
  expect(screen.queryByText(en["home.refresh.request"])).toBeNull();
});
it("draws a glyph beside the time on a desktop", () => {
  render(header("complete", "2026-12-18T07:30:00Z"));
  const glyph = screen.getByRole("button", {
    name: en["home.refresh.request"],
  });
  expect(glyph.textContent).toBe("");
  expect(glyph.closest(".daily-prepared")?.textContent).toMatch(/Prepared at/);
});

describe("on a phone", () => {
  const press = () =>
    screen.getByRole("button", { name: /^Prepared at .+, Refresh AI review$/ });

  it("refreshes from the preparation time itself", async () => {
    stubPhoneViewport();
    const user = userEvent.setup();
    const calls = stubApi({
      "POST /home/review/refresh": () => new Response(null, { status: 202 }),
    });
    render(header("complete", "2026-12-18T07:30:00Z"));
    await user.click(press());
    expect((await screen.findByRole("status")).textContent).toBe(
      en["home.refresh.queued"],
    );
    expect(screen.queryByText(/Prepared at/)).toBeNull();
    expect(calls.filter((c) => c.path === "/home/review/refresh")).toHaveLength(
      1,
    );
  });

  it("keeps the time pressable under a refused request", async () => {
    stubPhoneViewport();
    const user = userEvent.setup();
    stubApi({
      "POST /home/review/refresh": () =>
        jsonResponse({ status: 409, title: "Conflict" }, 409),
    });
    render(header("complete", "2026-12-18T07:30:00Z"));
    await user.click(press());
    expect((await screen.findByRole("alert")).textContent).toContain(
      en["home.refresh.limit"],
    );
    expect(press().hasAttribute("disabled")).toBe(false);
  });

  it("gives the time's place to the wait the server names", async () => {
    stubPhoneViewport();
    const user = userEvent.setup();
    stubApi({
      "POST /home/review/refresh": () =>
        jsonResponse(
          {
            status: 409,
            code: "conflict",
            details: { daily_limit: true, retry_after_ms: 3_600_000 },
          },
          409,
        ),
    });
    render(header("complete", "2026-12-18T07:30:00Z"));
    await user.click(press());
    expect(await screen.findByText(en["home.refresh.tomorrow"])).toBeTruthy();
    expect(screen.queryByText(/Prepared at/)).toBeNull();
  });

  // A review that is under way for the first time has no time to name yet.
  it("names the verb in words while no time is known", () => {
    stubPhoneViewport();
    render(header("pending"));
    expect(
      screen.getByRole("button", { name: en["home.refresh.request"] })
        .textContent,
    ).toBe(en["home.refresh.request"]);
  });
});

it("keeps the last preparation time on a refused request", async () => {
  const user = userEvent.setup();
  stubApi({
    "POST /home/review/refresh": () =>
      jsonResponse({ status: 409, title: "Conflict" }, 409),
  });
  render(header("complete", "2026-12-18T07:30:00Z"));
  await user.click(
    screen.getByRole("button", { name: en["home.refresh.request"] }),
  );
  expect((await screen.findByRole("alert")).textContent).toContain(
    en["home.refresh.limit"],
  );
  expect(screen.getByText(/Prepared at/)).toBeTruthy();
});

it.each([
  {
    daily: true,
    wait: 3600000,
    message: en["home.refresh.tomorrow"],
  },
  {
    daily: false,
    wait: 90000,
    message: "Refresh in 2 min",
  },
])(
  "shows the server's actual refresh limit in place of the button (daily=$daily)",
  async ({ daily, wait, message }) => {
    vi.useFakeTimers({ toFake: ["Date", "setInterval", "clearInterval"] });
    try {
      vi.setSystemTime(new Date("2026-12-19T10:32:00Z"));
      const user = userEvent.setup();
      stubApi({
        "POST /home/review/refresh": () =>
          jsonResponse(
            {
              status: 409,
              code: "conflict",
              details: { daily_limit: daily, retry_after_ms: wait },
            },
            409,
          ),
      });
      render(header("complete", "2026-12-19T09:01:00Z"));
      await user.click(
        screen.getByRole("button", { name: en["home.refresh.request"] }),
      );
      expect(await screen.findByText(message)).toBeTruthy();
      expect(screen.queryByRole("alert")).toBeNull();
      expect(
        screen.queryByRole("button", { name: en["home.refresh.request"] }),
      ).toBeNull();
      expect(screen.getByText(/Prepared at/)).toBeTruthy();
      await act(async () => {
        await vi.advanceTimersByTimeAsync(wait);
      });
      expect(
        screen.getByRole("button", { name: en["home.refresh.request"] }),
      ).toBeTruthy();
      expect(screen.queryByText(message)).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  },
);
