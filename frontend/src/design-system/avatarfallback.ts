// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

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
 * The initials a chip falls back to.
 *
 * Split on whitespace and on the punctuation an address uses, `+` included for
 * a plus-addressed inbox. The product often knows the signed-in reader only by
 * their address. Here `jane.doe@example.com` reads as "JD". A whitespace-only
 * split gives "J", and every colleague whose address starts with a J gets the
 * same chip. Two letters at most: a third is no monogram but text set too small
 * to read. A digit or a legal form tells no names apart, so "N6 GmbH" is "N".
 */
export function monogramOf(name: string): string {
  const parts = name.split(/[\s@._+\p{Pd}]+/u).filter(Boolean);
  const initials = parts
    .filter((part) => !LEGAL_FORMS.has(part.toLowerCase()))
    .map(initialOf)
    .filter(Boolean)
    .slice(0, 2)
    .join("");
  return initials || ([...(parts[0] ?? "")][0] ?? "");
}

// The legal forms a company name ends in, as the split leaves them ("Co." loses
// its dot). Lower case, the way a part is compared.
const LEGAL_FORMS = new Set([
  "gmbh",
  "ag",
  "ltd",
  "inc",
  "llc",
  "se",
  "kg",
  "co",
]);

/** The part's first letter, upper-cased to one letter even where that spells
 *  two ("ß" is "SS"); empty for a part with no letter. */
function initialOf(part: string): string {
  const letter = part.match(/\p{L}/u)?.[0];
  return letter === undefined ? "" : ([...letter.toUpperCase()][0] ?? "");
}
