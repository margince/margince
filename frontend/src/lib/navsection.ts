// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { Glyph } from "../design-system/materialsymbols";
import type { Locale } from "../i18n";
import type { MessageKey } from "../i18n/en";

// What a screen publishes to the sidebar: a section of entries, which the rail
// draws at whatever depth the data describes.
//
// Who may see an entry is the screen's to decide. A section arrives filtered,
// so the shell knows no grants.

/**
 * What a fork calls its screen, in the reader's language.
 *
 * A `MessageKey` reuses a word the product already has. A fork's own noun has no
 * key, so the fork gives the words itself and leaves the product's catalogs
 * alone. English is required, because a fork may not carry every language.
 */
export type CustomLabel =
  | MessageKey
  | Readonly<Partial<Record<Locale, string>> & { en: string }>;

// One of the two is set, never both. The product's own entries take a key, and
// a fork's entry may bring its words.
type EntryLabel =
  | { labelKey: MessageKey; label?: never }
  | { label: CustomLabel; labelKey?: never };

export type NavLevelEntry = {
  // The route segment this entry addresses at its own depth.
  id: string;
  // Route segments between the level's path and `id`. One level can address two
  // depths: settings lists `#/settings/voice` and `#/settings/admin/privacy`.
  // `activeId` matches on `id` alone.
  prefix?: readonly string[];
  // Whether this row addresses the level itself, as Settings home does. Its id
  // then names a row and never a destination.
  level?: true;
  // Whose state this page changes: "Only you", "Company", "Installation". The
  // controls alone do not tell a reader that.
  scopeKey?: MessageKey;
  icon: Glyph;
  // The level this entry opens.
  children?: readonly NavLevelEntry[];
} & EntryLabel;

export type NavLevelGroup = {
  headingKey?: MessageKey;
  items: readonly NavLevelEntry[];
};

export type NavSection = {
  screen: string;
  titleKey: MessageKey;
  groups: readonly NavLevelGroup[];
  // The screen's own answer, fallbacks for an unknown or forbidden segment
  // included, so the rail and the content beside it agree.
  activeId?: string;
  // Stands above the rows without being one of them, as the search box of
  // settings does. The rail draws the copy on NavTrailLevel.
  lead?: ReactNode;
  // The same for a host that closes itself once the lead has moved the reader.
  // The phone-width drawer would otherwise stay open over the new page.
  leadFor?: (onPick: () => void) => ReactNode;
};
