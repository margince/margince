// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { withoutTitles } from "../format/nametitle";

// What a chip draws when no picture stands for the record. It draws a solid tone
// picked by the record's key, and its initials, in the outline of its kind.

/**
 * The tones, in the order a key picks from. Each is a ground, a figure and an
 * ink in tokens.css (`--avatarLilacGround` and so on), per theme.
 */
export const AVATAR_TONES = [
  "lilac",
  "rose",
  "peach",
  "butter",
  "sage",
  "mint",
  "sky",
  "stone",
] as const;

export type AvatarTone = (typeof AVATAR_TONES)[number];

/** The records a chip stands for. The kind picks the outline, never the tone. */
export const AVATAR_KINDS = [
  "human",
  "company",
  "deal",
  "lead",
  "project",
] as const;

export type AvatarKind = (typeof AVATAR_KINDS)[number];

const KIND_OF_RECORD: ReadonlyMap<string, AvatarKind> = new Map<
  string,
  AvatarKind
>([
  ["company", "company"],
  ["deal", "deal"],
  ["lead", "lead"],
  ["project", "project"],
]);

/** The kind for a record type as the API names it. A contact, a seat and any
 *  type with no kind of its own draw the human. */
export function avatarKindOf(recordType: string): AvatarKind {
  return KIND_OF_RECORD.get(recordType) ?? "human";
}

/** A chip's outline, each drawn by avatar.css. */
export type AvatarShape = "circle" | "square" | "plus" | "hexagon";

// The one map from kind to outline. A human is round, a lead being a human
// not yet a contact; a company, partners included, is a square.
const SHAPE_OF_KIND: Readonly<Record<AvatarKind, AvatarShape>> = {
  human: "circle",
  company: "square",
  lead: "circle",
  deal: "plus",
  project: "hexagon",
};

export function avatarShapeOf(kind: AvatarKind): AvatarShape {
  return SHAPE_OF_KIND[kind];
}

/**
 * FNV-1a over code points: 32 bits, well spread for short keys, and identical in
 * every engine and locale. NFC first, so a composed and a decomposed "ü" are
 * one key.
 */
export function hashOf(key: string): number {
  let hash = 0x811c9dc5;
  for (const char of key.normalize("NFC")) {
    hash ^= char.codePointAt(0) ?? 0;
    hash = Math.imul(hash, 0x01000193);
  }
  return hash >>> 0;
}

// FNV-1a's low bits see only each character's low bits, so murmur3's
// finaliser mixes the whole hash before the pick.
export function toneOf(key: string): AvatarTone {
  let x = hashOf(key);
  x = Math.imul(x ^ (x >>> 16), 0x85ebca6b);
  x = Math.imul(x ^ (x >>> 13), 0xc2b2ae35);
  x = (x ^ (x >>> 16)) >>> 0;
  return AVATAR_TONES[x % AVATAR_TONES.length] ?? "stone";
}

/**
 * The initials a chip falls back to, two letters at most. Split on the
 * punctuation an address uses too, so `jane.doe@example.com` reads "JD" and
 * not the "J" every colleague named J would share. A digit tells no names
 * apart, so "N6" is "N". A company's legal form is no part of its brand, so
 * "Acme GmbH" is "A". A human's name keeps every part ("Se Jin Park") but the
 * titles before it: "Dr. Sofia Meier" is "SM".
 */
export function monogramOf(name: string, kind: AvatarKind): string {
  const named = kind === "human" || kind === "lead" ? untitled(name) : name;
  const split = named.split(/[\s@._+\p{Pd}]+/u).filter(Boolean);
  const parts = kind === "company" ? brandOf(split) : split;
  const initials = parts.map(initialOf).filter(Boolean).slice(0, 2).join("");
  // With no letter left, the brand's first visible character, never the legal
  // form's. A zero-width or other format character would draw an empty chip.
  const brand = (parts.length > 0 ? parts : split).join("");
  return initials || (brand.match(/[^\p{Cf}\s]/u)?.[0] ?? "");
}

/** The name after its titles, or the title itself when that is all there is. */
function untitled(name: string): string {
  return withoutTitles(name.trim().split(/\s+/)).join(" ") || name;
}

// The legal forms a company name ends in, as the split leaves them ("Co." loses
// its dot). Lower case, the way a part is compared.
const TRAILING_FORMS = new Set([
  "gmbh",
  "ug",
  "ag",
  "kg",
  "ohg",
  "se",
  "co",
  "ltd",
  "plc",
  "inc",
  "corp",
  "llc",
  "jsc",
  "tnhh",
  "&",
]);

// The forms a Vietnamese company name starts with, longest first, as parts.
const LEADING_FORMS = [
  ["công", "ty", "cổ", "phần"],
  ["công", "ty", "tnhh"],
  ["công", "ty"],
];

/** The parts that name the brand: the name without a leading or trailing legal
 *  form, keeping at least one part. */
function brandOf(parts: readonly string[]): readonly string[] {
  const lower = parts.map((part) => part.normalize("NFC").toLowerCase());
  const lead =
    LEADING_FORMS.find(
      (form) =>
        form.length < parts.length &&
        form.every((word, index) => lower[index] === word),
    )?.length ?? 0;
  let end = parts.length;
  while (end > lead + 1 && TRAILING_FORMS.has(lower[end - 1] ?? "")) {
    end -= 1;
  }
  return parts.slice(lead, end);
}

/** The part's first letter, upper-cased to one letter even where that spells
 *  two ("ß" is "SS"); empty for a part with no letter. */
function initialOf(part: string): string {
  const letter = part.match(/\p{L}/u)?.[0];
  return letter === undefined ? "" : ([...letter.toUpperCase()][0] ?? "");
}
