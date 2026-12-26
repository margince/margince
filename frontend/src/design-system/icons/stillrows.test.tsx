// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../../i18n";
import { EmailEntry } from "../emailentry";
import { EmailReference } from "../emailreference";
import { FileChip } from "../filechip";
import { RecordChip } from "../recordchip";

afterEach(cleanup);

const open = () => {};
const EMAIL = {
  activity_id: "11111111-1111-4111-8111-111111111111",
  occurred_at: "2026-09-01T09:12:00Z",
  occurred_precision: "instant",
  display_status: "team",
  attachment_count: 2,
  move: "needs_reply",
  version: 3,
  subject: "Angebot Q4",
  preview: "Können wir Dienstag sprechen?",
  direction: "inbound",
  counterparty: "Ana Sommer",
} as const;

describe("a row or chip that is one control", () => {
  it.each([
    ["a mail row", <EmailEntry key="row" summary={EMAIL} onOpen={open} />],
    [
      "a mail row to pick",
      <EmailEntry
        key="pick"
        summary={EMAIL}
        onSelect={open}
        selected={false}
      />,
    ],
    [
      "a mail named in a line",
      <EmailReference key="ref" subject="Angebot Q4" onOpen={open} />,
    ],
    [
      "a stored file",
      <FileChip key="file" href="/v1/attachments/a" filename="a.pdf" />,
    ],
    [
      "a linked file",
      <FileChip key="link" link="https://example.test/a" filename="Notes" />,
    ],
    [
      "a meeting in a sentence",
      <RecordChip
        key="chip"
        kind="meeting"
        label="Kick-off"
        identity="m-1"
        pressed={false}
        onPress={open}
      />,
    ],
  ])("keeps its icons still: %s", (_what, control) => {
    const { container } = render(<LocaleProvider>{control}</LocaleProvider>);
    const icons = [...container.querySelectorAll("button svg, a svg")].filter(
      (svg) => svg.classList.contains("line-icon"),
    );
    expect(icons.length).toBeGreaterThan(0);
    for (const icon of icons)
      expect(icon.closest("button, a")).toHaveAttribute("data-icons-still");
  });
});
