// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import type { Translator } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { labelFor } from "./labelfor";

// The rungs the two decision lanes stamp on their calls (decidetrace.go). No
// ladder holds them, and the task contract never declares them. So they are
// spelled here once, for every screen that meets them in a health or usage row.
export const DECIDE_RUNG = "decide";
export const DECIDE_PREMIUM_RUNG = "decide_premium";

// Cheapest first. Typed by the task contract's enum, so a tier it grows
// without a name here fails the typecheck.
export type Tier = components["schemas"]["AssistantConfiguredModel"]["tier"];

const TIER_NAMES = {
  local_small: "aiTier.local_small",
  cheap_cloud: "aiTier.cheap_cloud",
  premium: "aiTier.premium",
  frontier: "aiTier.frontier",
  local_large: "aiTier.local_large",
} as const satisfies Record<Tier, MessageKey>;

// The lanes bound beside the ladder, under their routing keys and the rungs
// their calls are stamped with (embedlane.go, decidetrace.go).
const LANE_NAMES = {
  embeddings: "aiTier.embeddings",
  embed: "aiTier.embeddings",
  decisions: "aiTier.decide",
  [DECIDE_RUNG]: "aiTier.decide",
  premium_decisions: "aiTier.decidePremium",
  [DECIDE_PREMIUM_RUNG]: "aiTier.decidePremium",
} as const satisfies Record<string, MessageKey>;

function isLane(key: string): key is keyof typeof LANE_NAMES {
  return Object.hasOwn(LANE_NAMES, key);
}

function isTier(key: string): key is Tier {
  return Object.hasOwn(TIER_NAMES, key);
}

export const TIER_ORDER: readonly Tier[] =
  Object.keys(TIER_NAMES).filter(isTier);

/** A tier or lane by its display name; one this build cannot name shows as sent. */
export function tierLabel(tier: string, t: Translator): string {
  if (isTier(tier)) return t(labelFor(TIER_NAMES, tier));
  return isLane(tier) ? t(LANE_NAMES[tier]) : tier;
}

export function tierRank(tier: string): number {
  return isTier(tier) ? TIER_ORDER.indexOf(tier) : TIER_ORDER.length;
}
