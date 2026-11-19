// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Locale } from "../i18n";
import { formatNumber } from "./format";

// A count on a glyph's shoulder stops at two digits, so a third never covers
// the glyph it counts. The control's name still carries the whole figure.
const BADGE_MAX = 99;

export function formatBadgeCount(count: number, locale: Locale): string {
  return count > BADGE_MAX
    ? `${formatNumber(BADGE_MAX, locale)}+`
    : formatNumber(count, locale);
}
