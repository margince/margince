// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  extensionApps,
  extensionHomes,
  extensionPanels,
  extensionScreens,
} from "@composition/screens";
import { declaresHomeReplacement, homeReplacement } from "./extensionhome";
import type {
  ExtensionAppRegistry,
  ExtensionHomeRegistry,
  ExtensionPanelRegistry,
  ExtensionScreenRegistry,
} from "./extensions";
import { useMe } from "./session";

// The component registries an installation composes, typed at their one
// import site, so a unit export that is not a component fails here.
//
// Loading the registry loads every unit, and a unit imports the app surface
// (surface/index.ts). So only the screens that mount a unit import this file.

export const composedScreens: ExtensionScreenRegistry = extensionScreens;

export const composedPanels: ExtensionPanelRegistry = extensionPanels;

export const composedApps: ExtensionAppRegistry = extensionApps;

export const composedHomes: ExtensionHomeRegistry = extensionHomes;

/**
 * The Home a unit offers this reader in the core's place, "pending" while the
 * grants load and only when a unit declares one, or null for the core's own.
 */
export function useHomeReplacement() {
  const me = useMe();
  if (declaresHomeReplacement() && me.isPending) return "pending" as const;
  return homeReplacement(me.data, composedHomes);
}
