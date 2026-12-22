// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import type { HomeDealRow } from "../../lib/homedeals";
import { dealRow } from "../../testing/home.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DealStatusCardPanel } from "./dealstatus";

// The deal overview headed by the deal's Home row. Home's state word, sentence,
// source, due time and action replace the card's own verdict and move.

type DealStatusReading = components["schemas"]["DealStatusReading"];

const DEAL = "00000000-0000-4000-8000-0000000000d1";

const buyer = {
  id: "00000000-0000-4000-8000-0000000000a1",
  name: "Ruth Keller",
};

function reading(row: HomeDealRow): DealStatusReading {
  return {
    deal_id: DEAL,
    story: {
      sentences: [
        { text: "The buyer is reviewing the proposal.", evidence: [] },
      ],
    },
    verdict: { standing: "live", because: { sentences: [] } },
    generated_at: "2026-09-05T09:00:00Z",
    generated_by: "deterministic",
    home_row: row,
  };
}

function overview(row: HomeDealRow): Story["render"] {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ deal: ["read"], activity: ["read"] }),
      [`GET /deals/${DEAL}/status`]: () => jsonResponse(reading(row)),
      [`GET /deals/${DEAL}/coverage`]: () =>
        jsonResponse({ stakeholders: [], risks: [] }),
    });
    return (
      <StoryProviders>
        <DealStatusCardPanel deal={{ id: DEAL, name: row.name }} />
      </StoryProviders>
    );
  };
}

const meta: Meta = { title: "Records/Deal 360/Home row" };
export default meta;
type Story = StoryObj;

const callBack = dealRow(DEAL, "act_now", {
  name: "Pilot rollout",
  sentence: {
    text: "Ruth asked for the revised quote by Friday.",
    made_by: "rule",
    made_at: "2026-09-05T08:00:00Z",
  },
  source: { kind: "request", party: buyer, at: "2026-09-04T15:20:00Z" },
  due: { at: "2026-09-11T23:59:59Z", has_time: false, owner: "buyer" },
  action: { kind: "call", label: { verb: "Call", object: "Ruth Keller" } },
});

export const ActNowWithCall: Story = { render: overview(callBack) };

export const ActNowWithCallDark: Story = {
  ...ActNowWithCall,
  globals: { theme: "dark" },
};

// The task is the step: how late it is by its title, who holds it under it.
export const OpenTask: Story = {
  render: overview(
    dealRow(DEAL, "review", {
      name: "Quarterly audit",
      source: {
        kind: "task",
        activity_kind: "task",
        task_title: "Send the audit dates",
        task_assignee: "Ada Seller",
        at: "2026-09-03T10:00:00Z",
      },
      due: { at: "2026-09-08T09:00:00Z", has_time: true, owner: "seller" },
      action: {
        kind: "open_task",
        label: { verb: "Open", object: "the follow-up" },
        task_id: "00000000-0000-4000-8000-0000000000f1",
      },
    }),
  ),
};

// A planned task with no action of its own still opens.
export const PlannedTask: Story = {
  render: overview(
    dealRow(DEAL, "scheduled", {
      name: "Site visit",
      source: {
        kind: "task",
        activity_kind: "task",
        task_title: "Book the site visit",
        task_assignee: "Ada Seller",
        at: "2026-09-03T10:00:00Z",
        ref: {
          type: "activity",
          id: "00000000-0000-4000-8000-0000000000f2",
        },
      },
      due: { at: "2099-09-08T09:00:00Z", has_time: false, owner: "seller" },
    }),
  ),
};

// A colleague answers this deal, so the row carries no action and the card
// draws no step.
export const ColleagueAnswers: Story = {
  render: overview(
    dealRow(DEAL, "waiting", {
      name: "Framework agreement",
      reader_role: "viewer",
      source: { kind: "exchange", party: buyer, at: "2026-09-02T11:00:00Z" },
    }),
  ),
};
