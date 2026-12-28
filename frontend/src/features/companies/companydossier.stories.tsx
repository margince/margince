// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { DossierPanel } from "./companydossier";

// What the company IS, read from its own recorded facts (see companydossier.tsx's
// own doc comment). Fixture mirrors companydossier.test.tsx's DESCRIBED — a
// COMPLETE CompanyDossier, not a cast one, so a missing required field
// fails here rather than rendering an unlabelled heading.

const meta: Meta = {
  title: "Records/Company 360/Dossier",
  parameters: { layout: "padded" },
};
export default meta;

type Story = StoryObj;
type Dossier = components["schemas"]["CompanyDossier"];

const described: Dossier = {
  company_id: "o-1",
  generated_at: "2026-08-08T09:00:00Z",
  generated_by: "deterministic",
  sections: [
    {
      kind: "summary",
      sentences: [
        {
          text: "What they offer: load-shifting software.",
          nature: "fact",
          evidence: [{ entity_type: "profile_field", entity_id: "p-1" }],
        },
      ],
    },
    {
      kind: "markets",
      sentences: [
        {
          text: "Ideal customer: energy-intensive manufacturers.",
          nature: "fact",
          evidence: [{ entity_type: "profile_field", entity_id: "p-2" }],
        },
      ],
    },
  ],
};

function Dossier({ body }: Readonly<{ body: unknown }>) {
  installFetchStub({
    "GET /companies/o-1/dossier": () => jsonResponse(body),
  });
  return (
    <StoryProviders>
      <div style={{ maxWidth: 480 }}>
        <DossierPanel companyId="o-1" onOpenReceipt={() => undefined} />
      </div>
    </StoryProviders>
  );
}

// Put together from the records: plain lines, their sources once underneath, and
// the foot names the writer.
export const Described: Story = { render: () => <Dossier body={described} /> };

export const DescribedDark: Story = {
  ...Described,
  globals: { theme: "dark" },
};

// The same prose from a model: the indigo head and the bubbles say so. Both
// themes, because the band and its ink are color-mix() of tokens that lift on
// dark while the tint behind them does not.
export const ModelWritten: Story = {
  render: () => <Dossier body={{ ...described, generated_by: "model" }} />,
};

export const ModelWrittenDark: Story = {
  ...ModelWritten,
  globals: { theme: "dark" },
};

// Said out loud beside the content, never instead of it — a stale dossier is
// more useful than none.
export const Stale: Story = {
  render: () => <Dossier body={{ ...described, needs_refresh: true }} />,
};

// A company nobody has described, distinct from one this build cannot read.
export const NothingRecorded: Story = {
  render: () => <Dossier body={{ ...described, sections: [] }} />,
};
