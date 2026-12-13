// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { routeHash } from "../../lib/router";
import { settingsHref } from "../../lib/settingsrouting";
import { hashWithParams } from "../../lib/urlstate";
import { settingsHealthHref } from "../settings/systemhealthnavigation";

type HomeSystemFix = components["schemas"]["HomeSystemFix"];

/** Names the connection, page or rule on the screen a Fix opens. */
export const SYSTEM_RECORD_PARAM = "record";

/** The screen that fixes one System issue, opened on its record where it has one. */
export function systemFixHref(fix: HomeSystemFix): string {
  const base = {
    capture_settings: () => routeHash(settingsHref("connections")),
    booking_settings: () => routeHash({ screen: "book" }),
    ai_activity: () => routeHash(settingsHref("model-calls")),
    automation: () => routeHash(settingsHref("automations")),
    system_health: () => settingsHealthHref(undefined),
  }[fix.screen]();
  return fix.record_id
    ? hashWithParams(base, new Map([[SYSTEM_RECORD_PARAM, fix.record_id]]))
    : base;
}
