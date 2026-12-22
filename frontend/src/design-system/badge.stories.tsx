// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Lock, Mail } from "lucide-react";
import type { CSSProperties } from "react";
import { expect, within } from "storybook/test";
import { type BADGE_JOBS, BADGE_TONES, Badge } from "./atoms";
import { Heading } from "./heading";
import { Voice } from "./voice";

const meta: Meta<typeof Badge> = {
  title: "Components/Labels/Badge",
  component: Badge,
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj<typeof Badge>;

const row: CSSProperties = {
  display: "flex",
  gap: "0.75rem",
  alignItems: "center",
  flexWrap: "wrap",
};
const stack: CSSProperties = {
  display: "flex",
  flexDirection: "column",
  gap: "1rem",
};

const BADGE_VARIANTS = ["soft", "primary"] as const;
// Walked from the component's own tones, so the newest tone is drawn the day it
// lands; `default` heads each row on its own.
const BADGE_TINTS = BADGE_TONES.filter((tone) => tone !== "default");
const badgeDocs = (story: string) => ({ docs: { description: { story } } });

export const Variants: Story = {
  parameters: badgeDocs(`A badge states one status or label fact beside a name.
- **Soft** is the default. **Primary** is for the one status a reader must
  not miss, and for counts. One variant per context, never mixed in a column.
- An icon sits LEFT of the label, never right; a badge has no trailing slot.
- Soft has a tone hairline, primary none; add no border, caps or pill class.
  Only \`ai\` is in capitals: the chip a \`Voice\` names its words with.
- Don't make a badge interactive: a pressable fact is \`Chip\`, a filter is
  \`FilterPills\`, a verb is \`Button\`.
- No new colours. \`ai\` (always with the sparks) means an agent proposed it, and
  \`discovery\` means something new rather than something going well.`),
  render: () => (
    <div style={stack}>
      {BADGE_VARIANTS.map((variant) => (
        <div key={variant} style={row}>
          <Badge variant={variant}>default</Badge>
          {BADGE_TINTS.map((tone) => (
            <Badge key={tone} variant={variant} tone={tone}>
              {tone}
            </Badge>
          ))}
        </div>
      ))}
    </div>
  ),
};

export const WithIcon: Story = {
  parameters: badgeDocs(
    "A glyph names the kind of status; ai's is the sparks.",
  ),
  render: () => (
    <div style={stack}>
      {BADGE_VARIANTS.map((variant) => (
        <div key={variant} style={row}>
          <Badge variant={variant} tone="success" icon={Mail}>
            Replied
          </Badge>
          <Badge variant={variant} tone="danger" icon={Lock}>
            Restricted
          </Badge>
          <Badge variant={variant} tone="ai">
            Drafted
          </Badge>
        </div>
      ))}
    </div>
  ),
};

const AI_GROUNDS = [
  ["Page", "var(--bgPage)"],
  ["Pane", "var(--ladder1Solid)"],
  ["Card on a pane", "var(--ladder3)"],
  ["Violet panel head", "var(--aiLight)"],
  ["Selected row", "var(--groundHover)"],
] as const;

function AiChips() {
  return (
    <div style={stack}>
      {AI_GROUNDS.map(([ground, background]) => (
        <div
          key={ground}
          data-ground={ground}
          style={{ ...row, background, padding: "0.75rem" }}
        >
          <Badge job="status" tone="ai">
            Drafted
          </Badge>
          <Badge job="status" tone="ai">
            Needs approval
          </Badge>
          <Badge job="category" tone="ai">
            Margince
          </Badge>
          <Badge job="count" tone="ai">
            4 sources
          </Badge>
          <Badge job="count" tone="ai">
            12
          </Badge>
          <Badge job="status" variant="primary" tone="ai">
            Drafted
          </Badge>
          <Badge job="count" variant="primary" tone="ai">
            12
          </Badge>
          <span className="t-caption">{ground}</span>
        </div>
      ))}
      <Voice kind="insight">Call Behamics about the retainer renewal</Voice>
      <div style={{ inlineSize: 200 }}>
        <Badge job="category" tone="ai" wrap>
          Filled with the close reason, when the rep gave one
        </Badge>
      </div>
    </div>
  );
}

export const Ai: Story = {
  parameters: badgeDocs(
    "One chip for every job and both variants, the same one a `Voice` draws. Its ground is opaque, so it reads alike on every surface.",
  ),
  render: () => <AiChips />,
  play: async ({ canvasElement }) => {
    // browser: layout, every one-line chip is 20px high whatever its job
    const chips = canvasElement.querySelectorAll(".badge-ai:not(.badge-wrap)");
    await expect(chips.length).toBeGreaterThan(30);
    for (const chip of chips)
      await expect(chip.getBoundingClientRect().height).toBeCloseTo(20, 1);
  },
};

export const AiDark: Story = { ...Ai, globals: { theme: "dark" } };

export const AiDetail: Story = {
  parameters: badgeDocs(
    "One word for what it is; `detail` says who made it, on hover and to a screen reader.",
  ),
  render: () => (
    <div style={row}>
      <Badge job="category" tone="ai" detail="Written by Margince">
        Summary
      </Badge>
      <Badge job="category" tone="ai" detail="Made by Claude for Anna Weber">
        Agent
      </Badge>
    </div>
  ),
};

export const Live: Story = {
  parameters: badgeDocs("Happening now; the dot stops under reduced motion."),
  render: () => (
    <div style={row}>
      <Badge tone="success" live>
        Live
      </Badge>
      <Badge variant="primary" tone="accent" live>
        Publishing
      </Badge>
    </div>
  ),
};

export const Dot: Story = {
  parameters: badgeDocs(
    "A status that asks for the reader's move; the dot rests.",
  ),
  render: () => (
    <div style={row}>
      <Badge tone="warning" dot>
        Your move
      </Badge>
      <Badge tone="danger" dot>
        Overdue
      </Badge>
    </div>
  ),
};

export const LongLabel: Story = {
  parameters: badgeDocs("At 200px, alone and beside a sibling: an ellipsis."),
  render: () => (
    <div style={{ ...stack, alignItems: "flex-start", inlineSize: 200 }}>
      <Badge tone="warning">
        extensions/acme/routes/partner-portal/settings
      </Badge>
      <div style={{ ...row, flexWrap: "nowrap", inlineSize: "100%" }}>
        <span>Route</span>
        <Badge icon={Lock}>extensions/acme/routes/partner-portal</Badge>
      </div>
    </div>
  ),
};

export const Wrapping: Story = {
  parameters: badgeDocs(
    "`wrap`: every word is read, so a long label takes a second line.",
  ),
  render: () => (
    <div style={{ ...stack, alignItems: "flex-start", inlineSize: 200 }}>
      <Badge tone="accent" wrap>
        Stored in the vault · Google Gemini
      </Badge>
      <Badge tone="accent" wrap>
        Stored
      </Badge>
    </div>
  ),
};

export const WrappingLongWord: Story = {
  parameters: badgeDocs(
    "`wrap` in a box narrower than one word: the word breaks, and none of it is cut.",
  ),
  render: () => (
    <div style={{ ...stack, alignItems: "flex-start", inlineSize: 96 }}>
      <Badge tone="accent" wrap>
        Handelsregisternummer
      </Badge>
    </div>
  ),
  play: async ({ canvasElement }) => {
    // browser: layout, the word breaks across lines and none of it is cut
    const label = await within(canvasElement).findByText(
      "Handelsregisternummer",
    );
    const lines = document.createRange();
    lines.selectNodeContents(label);
    await expect(lines.getClientRects().length).toBeGreaterThan(1);
    await expect(label.scrollWidth).toBeLessThanOrEqual(label.clientWidth);
  },
};

export const InsideUppercaseParent: Story = {
  parameters: badgeDocs("A parent's case, tracking and face stop at its edge."),
  render: () => (
    <div style={stack}>
      <Heading size="medium" className="t-eyebrow">
        Pipeline <Badge tone="accent">Three open</Badge>
      </Heading>
      <code>
        run 4f2a <Badge tone="success">Passed</Badge>
      </code>
    </div>
  ),
};

// The three jobs, laid out for a side-by-side read against the plain pill.
const JOB_SAMPLES = {
  count: "12",
  status: "Overdue",
  category: "Logistics",
} as const;

const jobGrid: CSSProperties = {
  display: "grid",
  gridTemplateColumns: "repeat(6, max-content)",
  gap: "0.75rem 1.25rem",
  alignItems: "center",
  justifyItems: "start",
  overflowX: "auto",
  maxInlineSize: "100%",
};

function JobsSideBySide() {
  return (
    <div style={stack}>
      <div style={jobGrid}>
        <span className="t-caption">No job (today)</span>
        <span className="t-caption">Count, soft</span>
        <span className="t-caption">Count, primary</span>
        <span className="t-caption">Status, soft</span>
        <span className="t-caption">Status, primary</span>
        <span className="t-caption">Category</span>
        {BADGE_TONES.filter((tone) => tone !== "ai").map((tone) => (
          <JobRow key={tone} tone={tone} />
        ))}
      </div>
      <div style={row}>
        <span>Acme Logistics</span>
        <Badge job="status" tone="warning">
          Deal at risk
        </Badge>
        <Badge job="count" variant="primary" tone="accent">
          3
        </Badge>
        <Badge job="category">Logistics</Badge>
        <Badge job="category">Partner</Badge>
      </div>
    </div>
  );
}

function JobRow({
  tone,
}: Readonly<{ tone: Exclude<(typeof BADGE_TONES)[number], "ai"> }>) {
  return (
    <>
      <Badge tone={tone}>{JOB_SAMPLES.status}</Badge>
      <Badge job="count" tone={tone}>
        {JOB_SAMPLES.count}
      </Badge>
      <Badge job="count" variant="primary" tone={tone}>
        {JOB_SAMPLES.count}
      </Badge>
      <Badge job="status" tone={tone}>
        {JOB_SAMPLES.status}
      </Badge>
      <Badge job="status" variant="primary" tone={tone}>
        {JOB_SAMPLES.status}
      </Badge>
      <Badge job="category" tone={tone}>
        {JOB_SAMPLES.category}
      </Badge>
    </>
  );
}

export const Jobs: Story = {
  parameters:
    badgeDocs(`What a badge is for, beside the plain pill it draws today.
- **Count**: a figure. Tabular digits in a disc that grows with them.
- **Status**: what changes how a reader acts on a record, set bold.
- **Category**: a label that only sorts, with a tag's corner and no line.
  It takes no primary fill.`),
  render: () => <JobsSideBySide />,
};

export const JobsDark: Story = {
  parameters: badgeDocs("The same comparison in the dark theme."),
  globals: { theme: "dark" },
  render: () => <JobsSideBySide />,
};

const JOB_VARIANTS = {
  count: BADGE_VARIANTS,
  status: BADGE_VARIANTS,
  category: ["soft"],
} as const;

function JobAcrossTones({
  job,
}: Readonly<{ job: (typeof BADGE_JOBS)[number] }>) {
  return (
    <div style={stack}>
      {JOB_VARIANTS[job].map((variant) => (
        <div key={variant} style={row}>
          {BADGE_TONES.map((tone) =>
            job === "category" ? (
              <Badge key={tone} job={job} tone={tone}>
                {tone}
              </Badge>
            ) : (
              <Badge key={tone} job={job} variant={variant} tone={tone}>
                {job === "count" ? JOB_SAMPLES.count : tone}
              </Badge>
            ),
          )}
        </div>
      ))}
    </div>
  );
}

export const Count: Story = {
  parameters: badgeDocs(
    '`job="count"` across the tones, soft over primary: one figure, tabular digits.',
  ),
  render: () => (
    <div style={stack}>
      <JobAcrossTones job="count" />
      <div style={row}>
        {["1", "7", "12", "128", "1,024"].map((figure) => (
          <Badge key={figure} job="count">
            {figure}
          </Badge>
        ))}
      </div>
    </div>
  ),
};

export const Status: Story = {
  parameters: badgeDocs(
    '`job="status"` across every tone, soft over primary: how the bold type sits on each fill. A status itself takes only the four tones `StatusBadge` gives it, never `info` or `accent`.',
  ),
  render: () => <JobAcrossTones job="status" />,
};

export const Category: Story = {
  parameters: badgeDocs(
    '`job="category"` across the tones, soft only: a label that sorts.',
  ),
  render: () => <JobAcrossTones job="category" />,
};
