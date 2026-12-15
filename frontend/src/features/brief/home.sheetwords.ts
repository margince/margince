// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** Words as the sheet prints them: a dash stays at the end of the line it
 *  closes and a numeral with the word before it, so no line opens on
 *  "— zweiter Mandant", "2 — Übersetzungen" or "04:08". */
export function sheetWords(text: string): string {
  return text
    .replaceAll(/ ([—–]) /g, "\xa0$1 ")
    .replaceAll(/(\p{L}) (?=\d)/gu, "$1\xa0");
}
