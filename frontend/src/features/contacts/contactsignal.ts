// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import {
  lastActivityMoment,
  type RowSignal,
  touchSignal,
} from "../../lib/rowsignal";
import { isQuiet } from "./contactquiet";

type Contact = components["schemas"]["Contact"];

/**
 * A contact row's signal: the last touch, or "Quiet" past the span the
 * contact page calls quiet. So the list and the page change word on one day.
 */
export function contactSignal(
  contact: Pick<Contact, "last_activity_at">,
  now: number,
  zone: string,
): RowSignal | null {
  return touchSignal(lastActivityMoment(contact), now, zone, isQuiet);
}
