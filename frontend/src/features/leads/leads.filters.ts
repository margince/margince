// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { QuickFilterSpec } from "../../components/listquery";
import { leadStatusLabel } from "../../format/leadstatus";
import { LEAD_HOT_MIN_SCORE } from "../../lib/leadscorebands";

const directions = [
  { value: "inbound", label: "lead.flow.inbound" },
  { value: "outbound", label: "lead.flow.outbound" },
] as const;

export const leadFlowFilter = {
  key: "lead_flow",
  label: "lead.flow" as const,
  allLabel: "lead.flow.all" as const,
  options: [
    ...directions,
    { value: "unclassified", label: "lead.flow.unclassified" as const },
  ],
};

const quickFilters: readonly QuickFilterSpec[] = [
  ...directions.map(({ value, label }) => ({
    label,
    filters: { lead_flow: value },
  })),
  { label: "lead.quickHot", filters: { min_score: LEAD_HOT_MIN_SCORE } },
  { label: leadStatusLabel("new"), filters: { status: "new" } },
  { label: "lead.sla.atRisk", filters: { sla_state: "at_risk" } },
];

export function leadQuickFilters(
  showDormant: boolean,
): readonly QuickFilterSpec[] {
  if (!showDormant) return quickFilters;
  return [
    ...quickFilters,
    { label: "lead.assessment.dormant", filters: { status: "dormant" } },
  ];
}

export const LEAD_SLA_STATES = [
  { value: "breached", label: "lead.sla.breached" },
  { value: "at_risk", label: "lead.sla.atRisk" },
  { value: "within_target", label: "lead.sla.withinTarget" },
] as const;
