// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Locale } from "../i18n";
import { floorFigure } from "./figure";
import { formatNumber } from "./format";

// A count drawn on or beside a glyph stops at two digits, so its box never
// outgrows the room its layout made. Spoken text keeps the whole figure.
export const BADGE_MAX = 99;

export function formatBadgeCount(count: number, locale: Locale): string {
  const shown = Math.min(count, BADGE_MAX);
  return floorFigure(formatNumber(shown, locale), count > BADGE_MAX, shown);
}
