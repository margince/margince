// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { Chapter, Chapters } from "../../design-system/chapter";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { CompanyTriageSection } from "./companytriage";

// Domains the row can name, and a read that did not answer.

const COMPANY_ID = "01a02000-0000-7000-8000-000000000001";

const meta: Meta<typeof CompanyTriageSection> = {
  title: "Records/Company 360/Rail/Capture triage",
  component: CompanyTriageSection,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj<typeof CompanyTriageSection>;

function rung(over: Record<string, unknown> = {}) {
  return {
    stage: "company_check",
    order: 40,
    subject_kind: "domain",
    status: "done",
    reason: "matched_domain",
    at: "2026-09-12T08:14:00Z",
    ...over,
  };
}

function section(body: unknown, { error = false } = {}) {
  return () => {
    installFetchStub({
      "GET /me": meRoute({ company: ["read"] }),
      [`GET /companies/${COMPANY_ID}/capture-triage`]: () =>
        error
          ? jsonResponse({ title: "unavailable" }, 503)
          : jsonResponse(body),
    });
    return (
      <StoryProviders>
        <Chapters>
          <Chapter id="co-record" title="Record keeping">
            <CompanyTriageSection companyId={COMPANY_ID} />
          </Chapter>
        </Chapters>
      </StoryProviders>
    );
  };
}

const openIt =
  (domain: string): Story["play"] =>
  async ({ canvasElement }) => {
    // state: the check opens from its domain, which no prop presses
    const name = await within(canvasElement).findByText(domain);
    await userEvent.click(name);
    await waitFor(() =>
      expect(name.closest("details")).toHaveAttribute("open"),
    );
  };

/**
 * Two domains, settled differently. What to look at is the tone pair, and it
 * comes from the ladder's own map rather than a copy here: a settled rung is
 * `success` and one still running is `info` — work in flight is not a caution,
 * and amber told a member to act on a check that is simply not finished.
 */
export const Domains: Story = {
  render: section({
    domains: [
      { domain: "nordwind-logistik.example", rung: rung() },
      {
        domain: "nordwind.example",
        rung: rung({ status: "pending", reason: null, at: null }),
      },
    ],
  }),
  play: openIt("nordwind-logistik.example"),
};

/** A domain the check refused, and one it did not report on at all. */
export const RefusedAndUnreported: Story = {
  render: section({
    domains: [
      {
        domain: "brandt-automotive.example",
        rung: rung({ status: "failed", reason: "ambiguous_domain" }),
      },
      {
        domain: "brandt.example",
        rung: rung({ status: "not_reported", reason: "retention", at: null }),
      },
    ],
  }),
  play: openIt("brandt-automotive.example"),
};

/** The read did not answer, so the row stays and says so. */
export const Unavailable: Story = {
  render: section(null, { error: true }),
};
