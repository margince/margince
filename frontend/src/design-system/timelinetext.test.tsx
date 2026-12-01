// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { de } from "../i18n/de";
import { TimelineBody } from "./timelinetext";

afterEach(cleanup);

describe("TimelineBody", () => {
  it("shows a task written in the reader's language as it is, with no way to translate it", () => {
    render(
      <QueryClientProvider client={new QueryClient()}>
        <LocaleProvider initial="de">
          <TimelineBody
            body="Bitte den Vertrag prüfen."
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

    expect(screen.getByText("Bitte den Vertrag prüfen.")).toBeVisible();
    expect(
      screen.queryByRole("button", { name: de["readerRendering.show"] }),
    ).toBeNull();
  });
});
