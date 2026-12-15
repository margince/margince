// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Translator } from "../../i18n";
import { settingsSectionKeys } from "./settingssections";

export function healthSectionKey(section: string | undefined, t: Translator) {
  return settingsSectionKeys("system-health").find(
    (key) => key === section || t(key) === section,
  );
}
