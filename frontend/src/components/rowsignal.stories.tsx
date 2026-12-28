// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { RowSignal } from "../lib/rowsignal";
import { FIXTURE_TIMEZONE } from "../testing/mefixture";
import { RowSignalView } from "./rowsignal";

// One fact per list row, the one that most needs the reader. A fact that asks
// for action is a badge; a neutral one is secondary text.

const NOW = Date.parse("2026-12-11T11:00:00Z");
const ZONE = FIXTURE_TIMEZONE;

const meta: Meta<typeof RowSignalView> = {
  title: "Patterns/Record list/Row signal",
  component: RowSignalView,
  parameters: { layout: "padded" },
  args: { now: NOW, zone: ZONE },
};
export default meta;

type Story = StoryObj<typeof RowSignalView>;

const MISSED_STEP: RowSignal = {
  kind: "nextStep",
  due: "2026-12-08",
  overdueDays: 3,
  subject: "Call back about the pilot",
};

const EVERY_KIND: readonly [string, RowSignal][] = [
  ["Touched", { kind: "touched", age: { unit: "day", count: 3 } }],
  ["Touched yesterday", { kind: "touched", age: { unit: "day", count: 1 } }],
  ["Quiet", { kind: "quiet", days: 64 }],
  ["Never touched", { kind: "neverTouched" }],
  ["Stalled", { kind: "stalled", days: 24 }],
  [
    "Reply due",
    { kind: "replyDue", within: { unit: "hour", count: 6 }, soon: false },
  ],
  [
    "Reply due soon",
    { kind: "replyDue", within: { unit: "hour", count: 1 }, soon: true },
  ],
  ["Reply overdue", { kind: "replyOverdue", by: { unit: "day", count: 1 } }],
  [
    "Next step",
    {
      kind: "nextStep",
      due: "2026-12-13",
      overdueDays: 0,
      subject: "Send the price sheet",
    },
  ],
  ["Next step missed", MISSED_STEP],
];

/** Every kind, at the width of the list's Signal column. */
export const EveryKind: Story = {
  render: (args) => (
    <table className="lt-table">
      <tbody>
        {EVERY_KIND.map(([label, signal]) => (
          <tr key={label}>
            <th scope="row">{label}</th>
            <td style={{ inlineSize: 200, maxInlineSize: 200 }}>
              <RowSignalView {...args} signal={signal} />
            </td>
          </tr>
        ))}
      </tbody>
    </table>
  ),
};

/** A missed next step in a narrow column: the subject gives way, the badge
 * keeps its words. */
export const MissedStepSqueezed: Story = {
  args: { signal: MISSED_STEP },
  render: (args) => (
    <table className="lt-table" style={{ tableLayout: "fixed" }}>
      <tbody>
        <tr>
          <th scope="row">Missed step</th>
          <td style={{ inlineSize: 150 }}>
            <RowSignalView {...args} />
          </td>
        </tr>
      </tbody>
    </table>
  ),
};
