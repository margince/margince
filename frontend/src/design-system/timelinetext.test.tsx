// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { de } from "../i18n/de";
import { en } from "../i18n/en";
import { TimelineBody } from "./timelinetext";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const ACTIVITY = "01a05500-0000-7000-8000-0000000000b2";
const SHORT = "Bitte den Vertrag prüfen.";
const LONG = "Wir haben lange über die Verlängerung gesprochen. ".repeat(6);

// happy-dom lays nothing out, so the clamp hides lines when its words run past
// a few dozen characters.
function clampFoldsLongText() {
  vi.spyOn(HTMLElement.prototype, "scrollHeight", "get").mockImplementation(
    function (this: HTMLElement) {
      return (this.textContent?.length ?? 0) > 80 ? 100 : 40;
    },
  );
  vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(40);
}

function answerWith(body: string) {
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(
          JSON.stringify({
            activity_id: ACTIVITY,
            source_language: "de",
            target_language: "en",
            body,
            unchanged: false,
            model_used: "stub-model",
            generated_at: "2026-11-04T09:00:00Z",
          }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        ),
    ),
  );
}

function note(body: string, locale: "de" | "en" = "en") {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial={locale}>
        <TimelineBody
          body={body}
          entry={{
            id: ACTIVITY,
            kind: "note",
            language: "de",
            sourceVersion: 1,
          }}
        />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

describe("TimelineBody", () => {
  it("shows a task written in the reader's language as it is, with no way to translate it", () => {
    render(
      <QueryClientProvider client={new QueryClient()}>
        <LocaleProvider initial="de">
          <TimelineBody
            body={SHORT}
            entry={{
              id: "task-original",
              kind: "task",
              language: "de",
              sourceVersion: 1,
            }}
          />
        </LocaleProvider>
      </QueryClientProvider>,
    );

    expect(screen.getByText(SHORT)).toBeVisible();
    expect(
      screen.queryByRole("button", { name: de["readerRendering.show"] }),
    ).toBeNull();
  });

  it("keeps the keyboard on Show more as a text that offers Translate opens and folds", async () => {
    clampFoldsLongText();
    note(LONG);
    const user = userEvent.setup();
    const more = await screen.findByRole("button", {
      name: en["timeline.textMore"],
    });
    more.focus();

    await user.keyboard("{Enter}");
    expect(more).toHaveFocus();
    expect(more).toHaveAccessibleName(en["timeline.textLess"]);

    await user.keyboard("{Enter}");
    expect(more).toHaveFocus();
    expect(more).toHaveAccessibleName(en["timeline.textMore"]);
  });

  it("hands focus to the press's new place when the rendering no longer folds", async () => {
    clampFoldsLongText();
    answerWith("Please check the contract.");
    note(LONG);
    const user = userEvent.setup();
    (
      await screen.findByRole("button", { name: en["readerRendering.show"] })
    ).focus();

    await user.keyboard("{Enter}");

    expect(
      await screen.findByRole("button", {
        name: en["readerRendering.showOriginal"],
      }),
    ).toHaveFocus();
    expect(
      screen.queryByRole("button", { name: en["timeline.textMore"] }),
    ).toBeNull();
  });

  it("moves focus out of the folded words when the rendering runs past the clamp", async () => {
    clampFoldsLongText();
    answerWith("We talked at length about the renewal. ".repeat(6));
    note(SHORT);
    const user = userEvent.setup();
    (
      await screen.findByRole("button", { name: en["readerRendering.show"] })
    ).focus();

    await user.keyboard("{Enter}");

    const press = await screen.findByRole("button", {
      name: en["readerRendering.showOriginal"],
    });
    expect(press).toHaveFocus();
    expect(press.closest("[inert]")).toBeNull();
  });
});
