// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, within } from "storybook/test";
import { en } from "../../i18n/en";
import type { SignalKind } from "../../lib/recordlabels";
import type { GrantSpec } from "../../testing/mefixture";
import {
  emptyPage,
  installFetchStub,
  jsonResponse,
  meRoute,
  permissionDenied,
  StoryProviders,
} from "../../testing/story-utils";
import { CompanyChanges } from "./companychanges";
import { signalFixture, technologyFixture } from "./companychanges.fixtures";
import type { Signal } from "./companychanges.fold";

const MAY_DO_BOTH: GrantSpec = {
  signal: ["read", "update"],
  activity: ["read", "create"],
};

const website = [
  technologyFixture("t-1", "gone", "WordPress", "2026-08-05"),
  technologyFixture("t-2", "gone", "Shopify", "2026-08-04"),
  technologyFixture("t-3", "gone", "SAP", "2026-08-04"),
  technologyFixture("t-4", "appeared", "Plausible Analytics", "2026-08-03"),
  technologyFixture("t-5", "appeared", "WordPress", "2026-08-01"),
];

const changes: readonly Signal[] = [
  signalFixture({
    id: "s-1",
    kind: "champion_left",
    severity: "urgent",
    summary: "Dana Ronkin left Brandt Automotive",
  }),
  signalFixture({
    id: "s-2",
    kind: "contract_ended",
    severity: "warn",
    summary: "Current contract ends on 31 March",
  }),
  signalFixture({
    id: "s-3",
    evidence: [
      {
        snippet: "Opens a second office in Hamburg",
        source_type: "page",
        source_id: "https://brandt.example/news/hamburg",
      },
    ],
  }),
  signalFixture({
    id: "s-4",
    kind: "ext:finance-demo:ledger_loss",
    summary:
      "The published accounts for last year show a loss in every quarter, and the auditor added a note on the credit line",
    detected_at: "2026-08-02T09:00:00Z",
  }),
  ...website,
];

const page = (data: readonly Signal[]) => () =>
  jsonResponse({ ...emptyPage, data });

function Section({
  list,
  allow = MAY_DO_BOTH,
}: Readonly<{
  list: () => Response | Promise<Response>;
  allow?: GrantSpec;
}>) {
  installFetchStub({ "GET /me": meRoute(allow), "GET /signals": list });
  return (
    <StoryProviders>
      <div style={{ maxWidth: 880 }}>
        <CompanyChanges
          company={{ id: "o-1", writable: true }}
          onOpenTask={() => undefined}
        />
      </div>
    </StoryProviders>
  );
}

const meta: Meta<typeof Section> = {
  title: "Records/Company 360/Company changes",
  component: Section,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof Section>;

/** Urgent, then important, then the newest; the website's technology last. */
export const Changes: Story = { args: { list: page(changes) } };

export const ChangesDark: Story = { ...Changes, globals: { theme: "dark" } };

export const ChangesPhone: Story = {
  ...Changes,
  globals: { viewport: { value: "phone" } },
};

const KINDS: readonly SignalKind[] = [
  "stalled_deal",
  "champion_left",
  "reengagement",
  "buying_intent",
  "risk",
  "other",
  "contract_ended",
  "new_opportunity",
  "commitment_made",
  "ghosted_thread",
  "project_gone_quiet",
  "funding",
  "leadership_change",
  "expansion",
  "product_launch",
  "technical_change",
];

/** Each kind's icon, and the one for a kind this build does not know. */
export const EveryKind: Story = {
  args: {
    list: page(
      [...KINDS, "ext:finance-demo:ledger_loss"].map((kind) =>
        signalFixture({ id: kind, kind, summary: kind }),
      ),
    ),
  },
};

/** The technology row, opened by key: each change with its day and verbs. */
export const TechnologyOpened: Story = {
  args: { list: page(website) },
  play: async ({ canvasElement }) => {
    // browser: keys, Enter opens the row and focus stays on its control
    const canvas = within(canvasElement);
    const toggle = await canvas.findByRole("button", {
      name: en["co.changes.tech.show"],
    });
    toggle.focus();
    await userEvent.keyboard("{Enter}");
    await expect(canvas.getByText("No longer uses SAP")).toBeVisible();
    await expect(
      canvas.getByRole("button", { name: en["co.changes.tech.hide"] }),
    ).toHaveFocus();
  },
};

export const ReadOnly: Story = {
  args: { list: page(changes), allow: { signal: ["read"] } },
};

export const NothingChanged: Story = { args: { list: page([]) } };

export const Loading: Story = {
  args: { list: () => new Promise<Response>(() => undefined) },
};

export const Failed: Story = {
  args: { list: () => jsonResponse({ title: "Broken", status: 500 }, 500) },
};

export const Withheld: Story = { args: { list: permissionDenied } };
