// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, userEvent, within } from "storybook/test";
import type { components } from "../../../api/schema";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { DealActions } from "./dealactions";
// The bar class the stories wrap the verbs in is styled by the record view.
import "../../../design-system/recordview.css";
import { en as englishCopy } from "../../../i18n/en";

// The verbs a deal's header offers: mail first, then what the reader RECORDS
// about the deal, and everything rarer behind the overflow. A verb this reader
// may not use is left out. One an archived deal refuses stays, and points at
// the page's one sentence instead of printing it four times.

type Deal = components["schemas"]["Deal"];
type Stage = components["schemas"]["Stage"];

const DEAL_ID = "01a03000-0000-7000-8000-000000000001";

const STAGES: Stage[] = [
  {
    id: "st-1",
    pipeline_id: "pl-1",
    name: "Qualified",
    position: 0,
    semantic: "open",
    win_probability: 20,
  },
  {
    id: "st-2",
    pipeline_id: "pl-1",
    name: "Proposal",
    position: 1,
    semantic: "open",
    win_probability: 50,
  },
];

const deal = (over: Partial<Deal> = {}): Deal =>
  ({
    id: DEAL_ID,
    name: "Fleet telematics rollout",
    amount_minor: 4_500_000,
    currency: "EUR",
    stage_id: "st-1",
    status: "open",
    stalled: false,
    source: "manual",
    version: 1,
    writable: true,
    archivable: true,
    created_at: "2026-01-01T00:00:00Z",
    updated_at: "2026-01-01T00:00:00Z",
    ...over,
  }) as Deal;

const meta: Meta = {
  title: "Records/Deal 360/Actions",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;

const DEAL_GRANTS: Parameters<typeof meRoute>[0] = {
  deal: ["read", "update"],
  activity: ["create"],
};

const actions = (
  over: Partial<Deal> = {},
  grants: Parameters<typeof meRoute>[0] = DEAL_GRANTS,
  refusedReasonId?: string,
) => {
  installFetchStub({ "GET /me": meRoute(grants) });
  return (
    <StoryProviders>
      <div style={{ maxWidth: "18.75rem" }}>
        <div className="record-split-verbs">
          <DealActions
            deal={deal(over)}
            openStages={STAGES}
            refusedReasonId={refusedReasonId}
            onEditDetails={() => undefined}
          />
        </div>
      </div>
      {refusedReasonId && (
        <p id={refusedReasonId}>This deal is not yours to change.</p>
      )}
    </StoryProviders>
  );
};

/** An open deal a rep may write to: every verb live. */
export const Open: Story = { render: () => actions() };

/** A deal whose company is not shared with this reader: Meet says so, rather
 * than claiming the deal has no company. */
export const CompanyWithheld: Story = {
  render: () => actions({ company_id: null, masked_fields: ["company_id"] }),
};

/**
 * A seat that may read the deal but not log against it. Permission withholds
 * the recording verbs, so the row keeps only what this reader can use.
 */
export const LoggingRefused: Story = {
  render: () => actions({}, { deal: ["read"] }),
};

/**
 * A closed deal this reader may not write: permission, not state, withholds
 * Reopen and the write verbs, so the overflow keeps only the link.
 */
export const ReadOnlyDeal: Story = {
  render: () => actions({ status: "lost", writable: false }),
  play: async ({ canvasElement }) => {
    // state: the overflow menu opens on a press
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: englishCopy["record.moreActions"],
      }),
    );
    await screen.findByRole("button", { name: englishCopy["record.copyLink"] });
  },
};

/** A deal this reader may change but not archive: the overflow has no Archive. */
export const ArchiveRefusedNotYours: Story = {
  render: () => actions({ archivable: false }),
  play: async ({ canvasElement }) => {
    // state: the overflow menu opens on a press
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: englishCopy["record.moreActions"],
      }),
    );
    await screen.findByRole("button", {
      name: englishCopy["deal.editDetails"],
    });
  },
};

/**
 * Archived. The page's one sentence refuses the logging verbs, Share, Correct
 * close day, Reopen and Archive; Edit details stays enabled, opening a
 * read-only drawer. Reopen is DRAWN (refused) rather than absent, because a
 * reader who archived a closed deal came here asking whether it can come back.
 */
export const Archived: Story = {
  render: () =>
    actions(
      { status: "won", archived_at: "2026-09-01T00:00:00Z" },
      { deal: ["read", "update"], activity: ["create"] },
      "deal-archived",
    ),
  play: async ({ canvasElement }) => {
    // state: the overflow menu opens on a press
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: englishCopy["record.moreActions"],
      }),
    );
    await screen.findByRole("button", { name: "Reopen" });
  },
};

/**
 * The overflow opened on a closed deal: Reopen is offered, with Archive under
 * it — the fixed order a reader learns once and keeps.
 *
 * Two things about driving it. The panel is PORTALLED to the body, so its rows
 * are reached through `screen` and never through a canvas-scoped query; and
 * `OverflowMenu` defers them to the first open, so they are FOUND after the
 * press rather than got before it.
 */
export const OverflowOnAClosedDeal: Story = {
  render: () => actions({ status: "lost" }),
  play: async ({ canvasElement }) => {
    // state: the overflow menu opens on a press
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: englishCopy["record.moreActions"],
      }),
    );
    await screen.findByRole("button", { name: "Reopen" });
  },
};

/** Reopen on a lost deal: the open stage it goes back to is picked first. */
export const ReopeningAClosedDeal: Story = {
  render: () => actions({ status: "lost" }),
  play: async ({ canvasElement }) => {
    // state: the overflow menu and the reopen dialog open on presses
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: englishCopy["record.moreActions"],
      }),
    );
    await userEvent.click(
      await screen.findByRole("button", { name: "Reopen" }),
    );
    await screen.findByRole("dialog", { name: englishCopy["deal.reopenPick"] });
  },
};
