// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { useCan } from "../../lib/capability";
import { SYSTEM_RECORD_PARAM } from "../../lib/recordfocus";
import { routeHash } from "../../lib/router";
import { useCanOpenSettingsPage } from "../../lib/settingsreach";
import { settingsHref } from "../../lib/settingsrouting";
import { hashWithParams } from "../../lib/urlstate";

type HomeSystemFix = components["schemas"]["HomeSystemFix"];

/** Which of the Fix screens the reader may open. */
export type FixGrants = Readonly<{
  /** `ai_diagnostics` read, which the model-calls page needs. */
  aiActivity: boolean;
  /** `automation` update, which the automations page needs. */
  automation: boolean;
  /** The Integrations page with `channel_connection` update, without which
   *  it withholds the messaging accounts. */
  messagingAccounts: boolean;
}>;

/**
 * The screen that fixes one System issue, opened on its record where it has
 * one. A screen the reader's grants cannot open falls back to system health.
 */
export function systemFixHref(fix: HomeSystemFix, can: FixGrants): string {
  const health = () =>
    routeHash({ ...settingsHref("system-health"), id2: "diagnostics" });
  const base = fixBase(fix.screen, can, health);
  return fix.record_id
    ? hashWithParams(base, new Map([[SYSTEM_RECORD_PARAM, fix.record_id]]))
    : base;
}

function fixBase(
  screen: HomeSystemFix["screen"],
  can: FixGrants,
  health: () => string,
): string {
  switch (screen) {
    case "capture_settings":
      return routeHash(settingsHref("connections"));
    case "booking_settings":
      return routeHash({ screen: "book" });
    case "messaging_accounts":
      return can.messagingAccounts
        ? routeHash(settingsHref("integrations", "telegram"))
        : health();
    case "ai_activity":
      return can.aiActivity ? routeHash(settingsHref("model-calls")) : health();
    case "automation":
      return can.automation ? routeHash(settingsHref("automations")) : health();
    default:
      return health();
  }
}

/** The Fix address for an issue, for the reader in this session. */
export function useSystemFixHref(): (fix: HomeSystemFix) => string {
  const aiActivity = useCan("ai_diagnostics", "read");
  const automation = useCan("automation", "update");
  const integrations = useCanOpenSettingsPage("integrations");
  const accounts = useCan("channel_connection", "update");
  const messagingAccounts = integrations && accounts;
  return (fix) =>
    systemFixHref(fix, { aiActivity, automation, messagingAccounts });
}
