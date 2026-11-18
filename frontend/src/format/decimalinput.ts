// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** Why a typed number could not be read. */
export type DecimalRefusal = "grouping" | "notNumber";

export type ParsedDecimal =
  | Readonly<{ value: number }>
  | Readonly<{ refused: DecimalRefusal }>;

/**
 * A number as a reader types it, read the same in every browser and language.
 *
 * One comma or one dot is always the decimal sign. A second separator, or a
 * space inside the digits, is a thousands separator, which is refused rather
 * than guessed: "1.234,56" read either way is wrong for half the readers.
 * Exponents are refused too, because nobody types a price as `15e-1`.
 */
export function parseTypedDecimal(text: string): ParsedDecimal {
  const trimmed = text.trim();
  if (/^[-+]?(\d+[.,]?\d*|[.,]\d+)$/.test(trimmed)) {
    return { value: Number(trimmed.replace(",", ".")) };
  }
  if (/\d/.test(trimmed) && /^[-+]?[\d.,'\s  ]+$/.test(trimmed)) {
    return { refused: "grouping" };
  }
  return { refused: "notNumber" };
}
