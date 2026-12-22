// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { dailyQuiet } from "../../testing/daily.fixtures";
import {
  jsonResponse,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { DailyPress } from "./daily.press";

afterEach(() => {
  cleanup();
  Reflect.deleteProperty(document, "fonts");
  vi.restoreAllMocks();
});

it("prints the day once, however often the open dialog draws again", async () => {
  stubWithSession(
    {
      "GET /activities": () =>
        jsonResponse({ data: [], page: { has_more: false } }),
    },
    {},
  );
  // happy-dom loads no fonts, and the press waits for its two faces.
  Object.defineProperty(document, "fonts", {
    configurable: true,
    value: { load: () => Promise.resolve([]) },
  });
  const pages = vi
    .spyOn(HTMLCanvasElement.prototype, "toBlob")
    .mockImplementation((done) => done(new Blob(["page"])));
  const dialog = (name: string) => (
    <StoryProviders>
      <DailyPress
        data={dailyQuiet}
        firstName={name}
        stale={false}
        onClose={() => {}}
      />
    </StoryProviders>
  );
  const { rerender } = render(dialog("Sam"));
  await waitFor(() => expect(pages).toHaveBeenCalled(), { timeout: 5_000 });
  rerender(dialog("Sam"));
  rerender(dialog("Alex"));
  await screen.findByText(en["daily.press.done"], undefined, {
    timeout: 8_000,
  });
  expect(pages).toHaveBeenCalledTimes(1);
}, 15_000);
