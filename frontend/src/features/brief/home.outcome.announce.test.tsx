/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useRef } from "react";
import { expect, it, vi } from "vitest";
import { Heading } from "../../design-system/heading";
import { render } from "../../testing/brief.testkit";
import { dealRow } from "../../testing/home.fixtures";
import { useAnnounceOutcome } from "./home.outcome.announce";
import type { LoggedOutcome } from "./home.outcomelog";
import type { QueueEntry } from "./home.queue";

let logged: readonly LoggedOutcome[] = [];
vi.mock("./home.outcomelog", () => ({
  useLoggedOutcomes: () => logged,
}));

const show = vi.fn();
vi.mock("../../design-system/toast", () => ({
  useToast: () => ({ show, dismiss: () => {} }),
}));

const entry = (id: string, at: string) =>
  ({
    call_id: `call-${id}`,
    item_kind: "deal",
    item_id: id,
    item_name: `Deal ${id}`,
    outcome: "no_answer",
    at,
  }) as LoggedOutcome;

const queue = ["c", "d"].map((id) => {
  const deal = { ...dealRow(id, "act_now"), name: `Deal ${id}` };
  return { key: `deal:${deal.id}`, kind: "deal", deal } as QueueEntry;
});

function Probe() {
  const panel = useRef<HTMLDivElement>(null);
  useAnnounceOutcome(queue, queue[0], panel);
  return <div ref={panel} />;
}

it("says each of two outcomes that arrive in one update, oldest first, and says neither again", () => {
  logged = [];
  const view = render(<Probe />);
  expect(show).not.toHaveBeenCalled();
  logged = [
    entry("b", "2026-12-11T09:01:00Z"),
    entry("a", "2026-12-11T09:00:00Z"),
  ];
  view.rerender(<Probe />);
  expect(show.mock.calls.map(([text]) => text)).toEqual([
    expect.stringContaining("Deal a"),
    expect.stringContaining("Deal b"),
  ]);
  view.rerender(<Probe />);
  expect(show).toHaveBeenCalledTimes(2);
});

function Panel({ selected }: Readonly<{ selected: QueueEntry }>) {
  const panel = useRef<HTMLDivElement>(null);
  useAnnounceOutcome(queue, selected, panel);
  return (
    <div ref={panel}>
      <div className="work-detail-head" key={selected.key}>
        <Heading size="medium" as="h2" tabIndex={-1}>
          {selected.key}
        </Heading>
      </div>
    </div>
  );
}

it("moves focus to the next item when the finished one leaves a render after its outcome", () => {
  logged = [];
  const [finished, next] = queue;
  if (finished?.kind !== "deal" || !next) throw new Error("two deals expected");
  const view = render(<Panel selected={finished} />);
  view.getByRole("heading", { name: finished.key }).focus();
  logged = [entry(finished.deal.id, "2026-12-11T09:00:00Z")];
  view.rerender(<Panel selected={finished} />);
  expect(document.activeElement).toBe(
    view.getByRole("heading", { name: finished.key }),
  );
  view.rerender(<Panel selected={next} />);
  expect(document.activeElement).toBe(
    view.getByRole("heading", { name: next.key }),
  );
});
