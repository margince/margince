/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { render } from "../../testing/brief.testkit";
import { dealRow, taskRow } from "../../testing/home.fixtures";
import { DueMark } from "./daily.due";
import { useEntryWhen } from "./daily.entry";
import type { QueueEntry } from "./home.queue";

afterEach(cleanup);

function When({ entry }: Readonly<{ entry: QueueEntry }>) {
  const { text, urgent, overdue } = useEntryWhen()(entry);
  return (
    <p data-testid="when">
      <DueMark text={text} urgent={urgent} overdue={overdue} />
    </p>
  );
}

const said = (entry: Partial<QueueEntry>) => {
  render(<When entry={{ key: "k", ...entry } as QueueEntry} />);
  return screen.getByTestId("when").textContent;
};

const late = { at: "2020-01-02T09:00:00Z", has_time: false };

it("says since when the reader's own deal is overdue", () => {
  const deal = dealRow("a", "review", { due: { ...late, owner: "seller" } });
  expect(said({ kind: "deal", deal })).toMatch(/^overdue since /);
});

it("calls no check of Margince's own overdue", () => {
  const deal = dealRow("a", "review", { due: { ...late, owner: "margince" } });
  expect(said({ kind: "deal", deal })).not.toMatch(/overdue/);
});

it("leaves a late task the words that already say how late it is", () => {
  const item = { ...taskRow("t", "Call Jan"), due_at: late.at, overdue: true };
  const text = said({ kind: "other", item });
  expect(text).toMatch(/late/);
  expect(text).not.toMatch(/overdue since/);
});
