/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { type EvidenceMarkSource, SourceReceipt } from "./sourcereceipt";

afterEach(cleanup);

const READER = { kind: "agent", job: "site_read" } as const;

function show(
  source: EvidenceMarkSource,
  handlers: Readonly<{ onOpenHistory?: () => void; onLeave?: () => void }> = {},
) {
  return render(
    <LocaleProvider initial="en">
      <SourceReceipt source={source} {...handlers} />
    </LocaleProvider>,
  ).container;
}

it("names the reader, the confidence, the page and the day it was read", () => {
  const receipt = show({
    provenance: READER,
    confidence: "med",
    snippet: "Founded in 1974",
    sourceUrl: "https://www.nordwerk.example/about/",
    at: "22 Dec 2026",
  });
  expect(receipt.textContent).toContain(en["agentJob.site_read"]);
  expect(receipt.textContent).toContain(en["evidence.confidence.med"]);
  expect(receipt.querySelector("blockquote")?.textContent).toBe(
    "Founded in 1974",
  );
  const page = screen.getByRole("link", { name: "nordwerk.example/about" });
  expect(page.getAttribute("href")).toBe("https://www.nordwerk.example/about/");
  expect(page.getAttribute("title")).toBe(
    "https://www.nordwerk.example/about/",
  );
  expect(screen.getByText("Read on 22 Dec 2026")).toBeTruthy();
});

it("leaves out a quote that only repeats the value, and still says it was read", () => {
  const receipt = show({
    provenance: READER,
    value: "HydraCore 400",
    snippet: "… HydraCore 400 …",
    at: "22 Dec 2026",
  });
  expect(receipt.querySelector("blockquote")).toBeNull();
  expect(screen.getByText("Read on 22 Dec 2026")).toBeTruthy();
});

it("shows a bare day for a value nobody read from a text", () => {
  show({
    provenance: { kind: "connector", connector: "gmail" },
    at: "10 Jul 2026",
  });
  expect(screen.getByText("10 Jul 2026")).toBeTruthy();
});

it("keeps an address it may not follow as text", () => {
  show({ provenance: READER, sourceUrl: "javascript:alert(1)" });
  expect(screen.queryByRole("link")).toBeNull();
  expect(screen.getByText("javascript:alert(1)")).toBeTruthy();
});

it("leaves its panel before it opens the history", async () => {
  const user = userEvent.setup();
  const steps: string[] = [];
  show(
    { provenance: READER },
    {
      onLeave: () => steps.push("leave"),
      onOpenHistory: () => steps.push("history"),
    },
  );
  await user.click(
    screen.getByRole("button", { name: en["evidence.fullHistory"] }),
  );
  expect(steps).toEqual(["leave", "history"]);
});
