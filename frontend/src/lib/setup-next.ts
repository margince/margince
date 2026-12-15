// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { routeHash } from "./router";
import type { SettingsReach } from "./settingscatalog";
import { useSettingsReach } from "./settingsreach";
import { settingsHref } from "./settingsrouting";
import {
  type SetupChecklist,
  stepDials,
  useSetupChecklist,
} from "./setup-checklist";
import { hashWithParams } from "./urlstate";

const NO_REACH: SettingsReach = { acts: [], looksUp: [] };

/**
 * The checklist while the reminder has something to ask, otherwise null. With
 * `enabled` false it reads nothing, for a caller that shows it at one width.
 */
export function useSetupReminder(enabled = true): SetupChecklist | null {
  const reach = useSettingsReach();
  const setup = useSetupChecklist(enabled ? reach : NO_REACH, enabled);
  if (!setup.settled || setup.hidden || setup.total === 0 || setup.complete) {
    return null;
  }
  return setup;
}

/** The step to do next: the current one, else the first not done. */
export function nextSetupStep(setup: SetupChecklist) {
  return (
    setup.steps.find((step) => step.state === "current") ??
    setup.steps.find((step) => step.state !== "done")
  );
}

/**
 * Where the reminder leads without its panel: the page of the step to do next.
 * While every open step waits on someone else, it is the first open one. The
 * address carries the dials that bring that step into view.
 */
export function nextStepHref(setup: SetupChecklist): string {
  const next = nextSetupStep(setup);
  const path = routeHash(settingsHref(next?.page));
  const dials = next ? stepDials(next.id) : undefined;
  return dials ? hashWithParams(path, dials) : path;
}
