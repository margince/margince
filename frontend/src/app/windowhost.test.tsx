// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useTaskUpdate } from "../components/taskactions";
import { Button } from "../design-system/atoms";
import { en } from "../i18n/en";
import { useHostedWindows } from "../lib/hostedwindows";
import { STORAGE_KEYS, writeStored } from "../lib/storage";
import { useViewerZone } from "../lib/viewerzone";
import { memoryStorage, renderApp, teardownApp } from "../testing/appharness";
import { ACTIVITY, presentation } from "../testing/emailpresentation.fixtures";
import { meFixture } from "../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { day, row } from "../testing/worklist.testkit";
import "../testing/shellwindows.preload";

const TASK = {
  id: "task-1",
  kind: "task",
  subject: "Agree the next step",
  is_done: false,
  writable: true,
  version: 1,
  occurred_at: "2026-08-24T12:00:00Z",
  occurred_precision: "instant",
  source: "manual",
  links: [],
};
const GRANTS = { activity: ["read", "create", "update"] } as const;

beforeEach(() => {
  vi.stubGlobal("localStorage", memoryStorage());
  vi.stubGlobal("scrollTo", vi.fn());
});

afterEach(async () => {
  cleanup();
  await teardownApp();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

// A shared part: it keeps what is open, and draws the window beside its button.
function Part({ kind }: Readonly<{ kind: "task" | "email" }>) {
  const windows = useHostedWindows();
  const update = useTaskUpdate([]);
  const zone = useViewerZone();
  const [open, setOpen] = useState(false);
  const onClose = () => setOpen(false);
  return (
    <section aria-label="Part">
      <Button onClick={() => setOpen(true)}>Open it</Button>
      {kind === "email"
        ? windows?.email({
            activityId: open ? ACTIVITY : null,
            zone,
            onClose,
          })
        : windows?.task({
            activityId: open ? TASK.id : null,
            readOnly: false,
            onClose,
            update,
          })}
    </section>
  );
}

describe("the windows the shell draws for a shared part", () => {
  it.each([
    ["task", TASK.subject],
    ["email", "Attached, as agreed."],
  ] as const)(
    "opens the %s window on a press, and closing it returns focus to the button",
    async (asked, shown) => {
      const reads: string[] = [];
      installFetchStub({
        "GET /me": meRoute(GRANTS),
        [`GET /activities/${TASK.id}`]: () => {
          reads.push("task");
          return jsonResponse(TASK);
        },
        [`GET /activities/${ACTIVITY}/email-presentation`]: () => {
          reads.push("email");
          return jsonResponse(presentation());
        },
      });
      render(
        <StoryProviders>
          <Part kind={asked} />
        </StoryProviders>,
      );
      const button = await screen.findByRole("button", { name: "Open it" });
      expect(screen.queryByRole("dialog")).toBeNull();
      expect(reads).toEqual([]);

      const user = userEvent.setup();
      await user.click(button);
      const dialog = await screen.findByRole("dialog");
      expect(await within(dialog).findByText(shown)).toBeTruthy();
      expect(reads).toContain(asked);

      await user.click(
        within(dialog).getByRole("button", { name: en["common.close"] }),
      );
      await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
      await waitFor(() => expect(document.activeElement).toBe(button));
    },
  );

  // The page has drawn the closed window, so the press waits for no code.
  it.each(["task", "email"] as const)(
    "has the %s window on screen as soon as it is pressed for",
    async (kind) => {
      installFetchStub({
        "GET /me": meRoute(GRANTS),
        [`GET /activities/${TASK.id}`]: () => jsonResponse(TASK),
        [`GET /activities/${ACTIVITY}/email-presentation`]: () =>
          jsonResponse(presentation()),
      });
      render(
        <StoryProviders>
          <Part kind={kind} />
        </StoryProviders>,
      );
      const button = await screen.findByRole("button", { name: "Open it" });
      await act(() => vi.dynamicImportSettled());
      fireEvent.click(button);
      expect(screen.getByRole("dialog")).toBeTruthy();
    },
  );

  // The created follow-up draws its way in only under a host, so the app's own
  // shell has to mount one.
  it("opens a Worklist row's created task under the app's own shell", async () => {
    writeStored(STORAGE_KEYS.sessionSeen, "1");
    writeStored(
      { family: STORAGE_KEYS.onboardingComplete, member: meFixture().user.id },
      "1",
    );
    installFetchStub(
      {
        "GET /me": () => jsonResponse(meFixture({ allow: GRANTS })),
        "GET /worklist": () =>
          jsonResponse(
            day({
              queue: [
                row({
                  id: "deal-1",
                  source: "deal_at_risk",
                  title: "Fleet renewal",
                  actions: ["open"],
                  subject: { type: "deal", id: "deal-1" },
                  move: {
                    action: "create_task",
                    arguments: { subject: TASK.subject },
                  },
                }),
              ],
              summary: { urgent: 0, due: 1, lower_priority: 0, total: 1 },
            }),
          ),
        "POST /tasks": () => jsonResponse(TASK, 201),
        [`GET /activities/${TASK.id}`]: () => jsonResponse(TASK),
      },
      () => jsonResponse({ code: "service_unavailable" }, 503),
    );
    window.location.hash = "#/worklist/unassigned";
    renderApp();
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole(
        "button",
        { name: en["deal360.createTask"] },
        { timeout: 10_000 },
      ),
    );
    await user.click(
      await screen.findByRole("button", { name: en["deal360.openTask"] }),
    );
    expect(
      await screen.findByRole("dialog", { name: TASK.subject }),
    ).toBeTruthy();
  });
});
