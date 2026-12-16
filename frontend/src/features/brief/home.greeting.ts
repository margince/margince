// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { MessageKey } from "../../i18n/en";
import { looksLikeEmail } from "../../lib/emailshape";

// Four greetings. The boundaries are the reader's day, not the clock's
// quarters. Work starts before noon. The afternoon runs to the end of the
// working day and the evening to the end of the waking one. What is left over
// is somebody working at an hour nobody should have to.
function greetingKey(hour: number): MessageKey {
  if (hour >= 5 && hour < 12) {
    return "brief.glance.morning";
  }
  if (hour >= 12 && hour < 18) {
    return "brief.glance.afternoon";
  }
  if (hour >= 18 && hour < 22) {
    return "brief.glance.evening";
  }
  return "brief.glance.night";
}

function anonGreetingKey(hour: number): MessageKey {
  if (hour >= 5 && hour < 12) {
    return "brief.glance.morningAnon";
  }
  if (hour >= 12 && hour < 18) {
    return "brief.glance.afternoonAnon";
  }
  if (hour >= 18 && hour < 22) {
    return "brief.glance.eveningAnon";
  }
  return "brief.glance.nightAnon";
}

/** The greeting for the reader at this hour, by name where one is known. */
export function greetingText(
  firstName: string | null,
  hour: number,
  t: (key: MessageKey, values?: Record<string, string>) => string,
): string {
  return firstName && !looksLikeEmail(firstName)
    ? t(greetingKey(hour), { name: firstName })
    : t(anonGreetingKey(hour));
}
