// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { unitsForSecretScope } from "./extensions";
import { useMe } from "./session";
import {
  type CatalogContext,
  type SettingsPageId,
  type SettingsReach,
  settingsReach,
} from "./settingscatalog";

// Which extension units this build composed. Read here rather than inside the
// catalog: the extensions registry reaches `@composition/screens`, and
// importing it there would drag React into a module importable from anywhere.
export function catalogContext(): CatalogContext {
  return {
    composedUnitScopes: (["workspace", "user"] as const).filter(
      (scope) => unitsForSecretScope(scope).length > 0,
    ),
  };
}

/**
 * The settings pages, split into the ones this reader can act on and the ones
 * they can only consult.
 *
 * The hook half of `settingsReach`. The rail, the settings home, the setup
 * reminder and Home all resolve this one partition.
 */
export function useSettingsReach(): SettingsReach {
  return settingsReach(useMe().data, catalogContext());
}

/**
 * Whether the settings page may be opened at all, by the test the route and
 * the rail use. A shortcut to a page shows only when this holds.
 */
export function useCanOpenSettingsPage(id: SettingsPageId): boolean {
  const reach = useSettingsReach();
  return [...reach.acts, ...reach.looksUp].some((page) => page.id === id);
}
