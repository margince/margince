// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { MessageKey } from "../i18n/en";

// Progress is named for whose number it opens on: a manager reads a team.
// Until that is known it goes by its plain name rather than a guess.
export function progressLabelKey(readsTeam: boolean | undefined): MessageKey {
  if (readsTeam === undefined) return "nav.progress";
  return readsTeam ? "progress.teamTitle" : "nav.myProgress";
}
