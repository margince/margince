// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { FIXTURE_TIMEZONE } from "../testing/mefixture";
import { StoryProviders } from "../testing/story-utils";
import { dayRepeats, TimelineDay, TimelineWhen } from "./timelinewhen";

// The day as a quiet heading over its first row, and each row's time of day in
// the gutter. A row known only to its day has no time.

const ZONE = FIXTURE_TIMEZONE;
const NOW = new Date("2026-10-20T09:00:00Z");
const ROWS = [
  {
    atIso: "2026-10-19T14:30:00Z",
    atPrecision: "instant",
    title: "Call with Anna Weber",
  },
  {
    atIso: "2026-10-19T08:05:00Z",
    atPrecision: "instant",
    title: "Proposal sent",
  },
  {
    atIso: "2025-12-03T00:00:00Z",
    atPrecision: "day",
    title: "Contract signed",
  },
] as const;

function Rows() {
  const repeats = dayRepeats(ROWS, "en", ZONE);
  return (
    <StoryProviders>
      <ol className="tl">
        {ROWS.map((row, index) => (
          <TimelineRow key={row.atIso} row={row} first={!repeats[index]} />
        ))}
      </ol>
    </StoryProviders>
  );
}

function TimelineRow({
  row,
  first,
}: Readonly<{ row: (typeof ROWS)[number]; first: boolean }>) {
  return (
    <>
      {first && <TimelineDay entry={row} zone={ZONE} now={NOW} />}
      <li className="tl-row">
        <TimelineWhen entry={row} zone={ZONE} />
        <span className="tl-title">{row.title}</span>
      </li>
    </>
  );
}

const meta = {
  title: "Components/Text and data display/Timeline when",
  component: TimelineWhen,
  parameters: { layout: "padded" },
} satisfies Meta<typeof TimelineWhen>;
export default meta;
type Story = StoryObj<typeof meta>;

export const DaysAndTimes: Story = {
  args: { entry: ROWS[0], zone: ZONE },
  render: () => <Rows />,
};
