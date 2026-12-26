// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { useLocale, useT } from "../../../i18n";
import { SERVICE_FACT, SITE_FACTS } from "../../../testing/sitefacts.fixtures";
import { StoryProviders } from "../../../testing/story-utils";
import { type CompanyFieldName, EMPTY_DRAFT } from "../onboarding";
import { useFactSelection } from "../onboarding-facts";
import type { ReviewRow } from "./company-review-state";
import type { SiteFact } from "./confirm-card";
import { CompanyIdentityCard, GroupBody } from "./confirm-card.groups";
import { SectionNav } from "./confirm-card.nav";
import { FACTS_KEY, type FrozenGroup } from "./confirm-card.row";
import "./conversation.css";

const facts: readonly SiteFact[] = [
  ...SITE_FACTS,
  {
    ...SERVICE_FACT,
    value: "Forecast reviews",
    value_key: "service:forecast-reviews",
  },
];

function Facts() {
  const t = useT();
  const { locale } = useLocale();
  const [selected, setSelected] = useState<string[]>([]);
  const selection = useFactSelection(facts, selected, setSelected);
  return (
    <GroupBody
      group={{
        key: FACTS_KEY,
        labelKey: "ob.conv.triage.factsLabel",
        order: [],
        workCount: 0,
        openByDefault: new Set(),
      }}
      rowByField={new Map()}
      setField={() => {}}
      read={null}
      facts={facts}
      factSelection={selection}
      locale={locale}
      t={t}
    />
  );
}

const meta: Meta = {
  title: "Onboarding/Conversation/Company review sections",
  parameters: { layout: "padded" },
  decorators: [
    (Story) => (
      <StoryProviders>
        <div style={{ maxWidth: "40rem" }}>
          <Story />
        </div>
      </StoryProviders>
    ),
  ],
};
export default meta;
type Story = StoryObj;

/** The identity summary: monogram, name, and the fields that identify the business. */
export const Identity: Story = {
  render: () => (
    <CompanyIdentityCard
      companyId="o-1"
      draft={{
        ...EMPTY_DRAFT,
        values: {
          ...EMPTY_DRAFT.values,
          display_name: "Gradion",
          legal_name: "Gradion Software GmbH",
          website: "https://gradion.test",
        },
      }}
    />
  ),
};

/** Each fact type carries its count; the rows are the facts of that type. */
export const FactsByType: Story = { render: () => <Facts /> };

export const FactsByTypeDark: Story = {
  ...FactsByType,
  globals: { theme: "dark" },
};

const reviewRow = (
  field: CompanyFieldName,
  label: string,
  state: ReviewRow["state"],
): [CompanyFieldName, ReviewRow] => [
  field,
  {
    field,
    label,
    state,
    value: state === "required" || state === "empty" ? "" : "Gradion",
    multiline: false,
    evidence: null,
    confidence: null,
    emptyHintKey: null,
    omissionReasonKey: null,
  },
];
const section = (
  key: string,
  labelKey: FrozenGroup["labelKey"],
  order: readonly CompanyFieldName[],
): FrozenGroup => ({
  key,
  labelKey,
  order,
  workCount: 0,
  openByDefault: new Set(),
});

function Sections() {
  const t = useT();
  return (
    <SectionNav
      groups={[
        section("identity", "ob.s1.identityLabel", ["display_name"]),
        section("offer", "ob.s1.offerLabel", ["offer_summary"]),
        section("customer", "ob.s1.customerLabel", ["icp", "industry"]),
        section(FACTS_KEY, "ob.conv.triage.factsLabel", []),
      ]}
      activeKey="customer"
      rowByField={
        new Map([
          reviewRow("display_name", "Company name", "typed"),
          reviewRow("offer_summary", "What you offer", "low"),
          reviewRow("icp", "Ideal customer", "required"),
          reviewRow("industry", "Industry", "empty"),
        ])
      }
      contactsCount={null}
      factsCount={12}
      t={t}
    />
  );
}

/** One settled section, one with a weak value, and one that blocks Confirm. */
export const SectionList: Story = {
  render: () => (
    <div style={{ maxInlineSize: "13rem" }}>
      <Sections />
    </div>
  ),
};
