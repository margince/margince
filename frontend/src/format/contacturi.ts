// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";

type ContactPhone = components["schemas"]["ContactPhone"];

// The one place that decides whether an address may be written to or a number
// may become a `tel:` link.
//
// Both values are untrusted record data: a connector wrote them, a crawl wrote
// them, or a contact pasted them. An address handed on by concatenation is an
// injection surface — `?subject=`, `&cc=` and a `%0a` in it all reach whatever
// consumes it as header fields — and a `tel:` built the same way dials whatever
// the string held. So each is admitted only in the shape it can honestly have,
// and everything else stays text. What a surface DRAWS for a refused value is
// the caller's decision (ContactLink keeps the fact and drops the action); the
// shapes are not.

// A mailbox with one `@` between two non-empty halves, and none of the
// characters that would let the address carry a second header, a second
// recipient (`,` and `;` separate mailboxes in an address list) or another
// scheme. Deliberately stricter than the addressing RFCs: a quoted local part
// is legal mail and a wrong thing to hand on unread.
const MAILBOX =
  /^[^\s@?#&%<>"'/\\,;:]+@[^\s@?#&%<>"'/\\,;:]+\.[^\s@?#&%<>"'/\\,;:.]+$/;

// The characters contacts put between digits when they write a number down.
const NUMBER_PUNCTUATION = /[\s().\-/]/g;

/** mailbox is the address itself, trimmed, or null when it is not one. */
export function mailbox(address: string): string | null {
  const trimmed = address.trim();
  return MAILBOX.test(trimmed) ? trimmed : null;
}

/**
 * telUri is the `tel:` for a phone number, or null when the value does not
 * reduce to one. The punctuation a contact writes between digits is dropped;
 * an optional leading `+` and at least three digits are what remain.
 */
export function telUri(number: string): string | null {
  const digits = number.trim().replace(NUMBER_PUNCTUATION, "");
  return /^\+?\d{3,}$/.test(digits) ? `tel:${digits}` : null;
}

// Declared mirror of values.ParsePhone in backend/internal/shared/kernel/values/phone.go:
// its trunk mark, its separators, its "00" for "+", and E164Pattern.
const NATIONAL_TRUNK_MARK = /^(\+|00)([0-9]{1,3})[ \t.\-/]*\(0\)/;
const PHONE_SEPARATORS = /[ \t().\-/]/g;
const E164 = /^\+([1-9]\d{7,14})$/;

function e164Digits(number: string): string | undefined {
  const cleaned = number
    .trim()
    .replace(NATIONAL_TRUNK_MARK, "$1$2")
    .replace(PHONE_SEPARATORS, "");
  const plus = cleaned.startsWith("00") ? `+${cleaned.slice(2)}` : cleaned;
  return E164.exec(plus)?.[1];
}

/** The chat with a number in each messenger, keyed by messenger. */
export type MessengerUris = Readonly<{
  whatsapp: string;
  telegram: string;
  zalo: string;
}>;

/**
 * messengerUris is the chat address for a number in each messenger, or null
 * unless the number is E.164. A messenger finds a contact only by country code.
 */
export function messengerUris(number: string): MessengerUris | null {
  const digits = e164Digits(number);
  if (digits === undefined) {
    return null;
  }
  return {
    whatsapp: `https://wa.me/${digits}`,
    telegram: `https://t.me/+${digits}`,
    zalo: `https://zalo.me/${digits}`,
  };
}

// Declared mirror of values.Phone.CountryCode in backend/internal/shared/kernel/values/phone.go.
// ITU calling codes are prefix-free, so the digits alone say where the code ends.
const ONE_DIGIT_CALLING_CODES = ["1", "7"];
const TWO_DIGIT_CALLING_CODES = new Set([
  "20",
  "27",
  "30",
  "31",
  "32",
  "33",
  "34",
  "36",
  "39",
  "40",
  "41",
  "43",
  "44",
  "45",
  "46",
  "47",
  "48",
  "49",
  "51",
  "52",
  "53",
  "54",
  "55",
  "56",
  "57",
  "58",
  "60",
  "61",
  "62",
  "63",
  "64",
  "65",
  "66",
  "81",
  "82",
  "84",
  "86",
  "90",
  "91",
  "92",
  "93",
  "94",
  "95",
  "98",
]);

function callingCodeLength(digits: string): number {
  if (ONE_DIGIT_CALLING_CODES.includes(digits.slice(0, 1))) {
    return 1;
  }
  return TWO_DIGIT_CALLING_CODES.has(digits.slice(0, 2)) ? 2 : 3;
}

// Non-breaking, so a narrow cell still breaks a number only where it would
// break one with no spaces: past the column's edge.
const GROUP_SPACE = "\u00a0";

/**
 * groupedPhone is a stored E.164 number spaced for reading: "+49 159 636 9485".
 * A value its writer spaced, or one that is not E.164, is shown as written.
 */
export function groupedPhone(number: string): string {
  const digits = E164.exec(number.trim())?.[1];
  if (digits === undefined) {
    return number;
  }
  const code = callingCodeLength(digits);
  return [`+${digits.slice(0, code)}`, ...digitGroups(digits.slice(code))].join(
    GROUP_SPACE,
  );
}

// Without each country's numbering plan the groups cannot be the national
// ones. So they are threes, with fours at the end so no digit stands alone.
function digitGroups(national: string): string[] {
  const fours = national.length % 3;
  const sizes =
    4 * fours > national.length
      ? [national.length - 3, 3]
      : [
          ...Array<number>((national.length - 4 * fours) / 3).fill(3),
          ...Array<number>(fours).fill(4),
        ];
  let at = 0;
  return sizes.map((size) => {
    at += size;
    return national.slice(at - size, at);
  });
}

// Mirror of contactaddress.ReachablePhoneOrder: the primary number first, then the
// server's list order (position, created_at, id, which ContactPhoneListOrder fixes).
export function primaryPhone(
  phones: readonly ContactPhone[] | undefined,
): ContactPhone | undefined {
  const live = (phones ?? []).filter((row) => row.phone !== "");
  return live.find((row) => row.is_primary) ?? live[0];
}
