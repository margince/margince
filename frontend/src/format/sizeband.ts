// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Locale } from "../i18n";
import { formatNumber } from "./format";

/**
 * A company size band as a range alone, for a place whose label already says
 * "employees": "1,001-5,000", each figure grouped the reader's way.
 */
export function sizeBandRange(band: string, locale: Locale): string {
  return band.replace(/\d+/g, (figure) => formatNumber(Number(figure), locale));
}
