// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import type { Signal } from "./companychanges.fold";

type Technical = components["schemas"]["SignalTechnicalChange"];

const DIRECTION_WORDS: Readonly<Record<Technical["direction"], string>> = {
  appeared: "Now uses",
  gone: "No longer uses",
  moved: "Moved to",
};

export function signalFixture(more: Partial<Signal> = {}): Signal {
  return {
    id: "s-1",
    kind: "expansion",
    source_channel: "web",
    resolution_state: "resolved",
    severity: "info",
    summary: "Opens a second office in Hamburg",
    evidence: [],
    status: "open",
    detected_at: "2026-08-10T09:00:00Z",
    entity_type: "company",
    entity_id: "o-1",
    source: "automation",
    captured_by: "system",
    version: 1,
    created_at: "2026-08-10T09:00:00Z",
    updated_at: "2026-08-10T09:00:00Z",
    ...more,
  };
}

export function technologyFixture(
  id: string,
  direction: Technical["direction"],
  value: string,
  day: string,
  field: Technical["field"] = "technology",
): Signal {
  return signalFixture({
    id,
    kind: "technical_change",
    summary: `${DIRECTION_WORDS[direction]} ${value}`,
    detected_at: `${day}T09:00:00Z`,
    technical_change: { direction, field, value },
  });
}
