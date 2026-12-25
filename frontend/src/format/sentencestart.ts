// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Locale } from "../i18n";
import { INTL_LOCALE } from "./intllocale";

/** A sentence that opens with a filled-in word starts with a capital. */
export function sentenceStart(word: string, locale: Locale): string {
  return word.charAt(0).toLocaleUpperCase(INTL_LOCALE[locale]) + word.slice(1);
}
