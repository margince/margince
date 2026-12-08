// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import {
  CHANGE_PARAM,
  ENTRY_PARAM,
  useHistoryChange,
  useHistoryEntry,
  useScrollToHistoryEntry,
} from "./historyentry";
import { navigate } from "./router";

afterEach(cleanup);

const named = "018f3a1b-0000-7000-8000-0000000000a2";

function History({ drawn }: Readonly<{ drawn: boolean }>) {
  const entry = useHistoryEntry();
  useScrollToHistoryEntry(entry, drawn);
  return (
    <ul>
      <li data-entry="018f3a1b-0000-7000-8000-0000000000a1" tabIndex={-1}>
        Earlier
      </li>
      <li data-entry={named} tabIndex={-1}>
        The posted message
      </li>
    </ul>
  );
}

it("focuses the History entry a channel post links to once it is drawn", () => {
  navigate(
    { screen: "deals", id: "018f3a1b-0000-7000-8000-0000000000d1" },
    new Map([[ENTRY_PARAM, named]]),
  );
  const { rerender } = render(<History drawn={false} />);
  expect(screen.getByText("The posted message")).not.toHaveFocus();
  rerender(<History drawn />);
  expect(screen.getByText("The posted message")).toHaveFocus();
});

it("ignores an entry that is not an id", () => {
  navigate(
    { screen: "deals", id: "018f3a1b-0000-7000-8000-0000000000d1" },
    new Map([[ENTRY_PARAM, "<script>"]]),
  );
  render(<History drawn />);
  expect(document.activeElement).toBe(document.body);
});

function Changes() {
  useScrollToHistoryEntry(useHistoryChange(), true);
  return (
    <ul>
      <li data-entry={`change:${named}:name`} tabIndex={-1}>
        The deal was renamed
      </li>
    </ul>
  );
}

it("focuses the field row of the record change a channel post links to", () => {
  navigate(
    { screen: "deals", id: "018f3a1b-0000-7000-8000-0000000000d1" },
    new Map([[CHANGE_PARAM, named]]),
  );
  render(<Changes />);
  expect(screen.getByText("The deal was renamed")).toHaveFocus();
});
