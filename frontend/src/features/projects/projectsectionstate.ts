// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import {
  type SectionState,
  sectionState,
} from "../../design-system/surfacestate";

type Project360 = components["schemas"]["Project360"];
type Project360Section = components["schemas"]["Project360Section"];

// Every section of the page the reader may lack a grant for. `documents`
// rides the project grant itself and is never in `sections_omitted`, so it is
// not in this union either.
type SectionKey = Project360Section | "documents";

export function stateOf(
  view: Project360 | undefined,
  section: SectionKey,
  present: boolean,
  count: number,
): SectionState {
  if (section === "documents") {
    // Documents ride the project grant: the page carries them whenever it
    // carries the project, so absent means the read failed, never withheld.
    if (!view) {
      return "unavailable";
    }
    return present ? (count === 0 ? "empty" : "ready") : "unavailable";
  }
  return sectionState(view, section, present, count);
}
