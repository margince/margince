// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What a chip draws when no picture stands for the record: a solid tone picked
// by the record's key and its initials, in the outline of the record's kind.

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

/** A chip's outline: a circle, or a square with a quarter-side corner. */
export type AvatarShape = "circle" | "square";

// The one map from kind to outline; avatar.css draws each outline. A person is
// round and an organisation square. A lead is a person not yet a contact.
const SHAPE_OF_KIND: Readonly<Record<AvatarKind, AvatarShape>> = {
  human: "circle",
  company: "square",
  lead: "circle",
  deal: "circle",
  project: "circle",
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
 * Split on whitespace AND on the punctuation an address uses — `+` included,
 * for a plus-addressed inbox — because the
 * signed-in reader is frequently known to the product only by their address:
 * `jane.doe@example.com` reads as "JD" here, where a whitespace-only split
 * gives the single letter "J" and every colleague whose address starts with a
 * J gets the same chip. Two letters at most — a third stops being a monogram
 * and starts being text set too small to read.
 */
export function monogramOf(name: string): string {
  return name
    .split(/[\s@._+\p{Pd}]+/u)
    .filter(Boolean)
    .slice(0, 2)
    .map(initialOf)
    .join("");
}

/** One letter per part, even where uppercasing a letter spells two: "ß"
 *  uppercases to "SS", and a chip is two letters at most. */
function initialOf(part: string): string {
  const [first] = part;
  return first === undefined ? "" : ([...first.toUpperCase()][0] ?? "");
}
