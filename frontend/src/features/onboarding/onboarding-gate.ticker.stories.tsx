// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useT } from "../../i18n";
import { SERVICE_FACT, SITE_FACTS } from "../../testing/sitefacts.fixtures";
import type { CompanySiteReadPage } from "./onboarding-gate";
import { ScanTickerEntry } from "./onboarding-gate.ticker";
import "./onboarding.css";
import "./onboarding-gate.css";

// The line that names the page the site read has just walked.

function TickerLine({ page }: Readonly<{ page: CompanySiteReadPage }>) {
  const t = useT();
  return (
    <div className="ob-scan-ticker">
      <ul className="ob-scan-ticker-row" aria-label={t("ob.scan.logLabel")}>
        <ScanTickerEntry page={page} facts={SITE_FACTS} t={t} />
      </ul>
    </div>
  );
}

const meta: Meta<typeof TickerLine> = {
  title: "Onboarding/Gate ticker",
  component: TickerLine,
};
export default meta;

type Story = StoryObj<typeof TickerLine>;

export const FactFound: Story = {
  args: {
    page: { url: SERVICE_FACT.evidence_url, status: "fetched" },
  },
};

export const NothingFoundYet: Story = {
  args: { page: { url: "https://gradion.com/team", status: "fetched" } },
};

export const Skipped: Story = {
  args: {
    page: {
      url: "https://gradion.com/careers",
      status: "skipped",
      reason: "not company context",
    },
  },
};

export const Failed: Story = {
  args: { page: { url: "https://gradion.com/blog", status: "failed" } },
};
