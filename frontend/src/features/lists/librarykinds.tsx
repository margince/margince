// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The library's marks: the record type's glyph before each name, and the
// three ways a filter is kept.

import {
  Bookmark,
  Building2,
  ListChecks,
  type LucideIcon,
  Radar,
  Users,
} from "lucide-react";
import { RECORD_CHIP_ICONS } from "../../components/recordlinks";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import type { LibraryType } from "../../lib/filtersaddress";
import "./library.css";

// Contacts and companies come from the sidebar's set. A record chip draws
// those two as an avatar, so the chip map holds no glyph for them.
const TYPE_GLYPHS: Partial<Record<LibraryType, LucideIcon>> = {
  contacts: Users,
  companies: Building2,
  deals: RECORD_CHIP_ICONS.deal,
  leads: RECORD_CHIP_ICONS.lead,
  projects: RECORD_CHIP_ICONS.project,
};

/** The record type's glyph; a kind with none keeps the glyph's place empty. */
export function TypeGlyph({ type }: Readonly<{ type: LibraryType }>) {
  const Glyph = TYPE_GLYPHS[type];
  return Glyph ? (
    <Glyph className="library-glyph" aria-hidden="true" />
  ) : (
    <span className="library-glyph" aria-hidden="true" />
  );
}

type KeptAs = Readonly<{
  glyph: LucideIcon;
  name: MessageKey;
  says: MessageKey;
}>;

const SAVED_VIEW: KeptAs = {
  glyph: Bookmark,
  name: "filters.library.kindView",
  says: "filters.library.explainView",
};

const LISTS: readonly KeptAs[] = [
  {
    glyph: Radar,
    name: "lists.kind.live",
    says: "filters.library.explainLive",
  },
  {
    glyph: ListChecks,
    name: "lists.kind.shortlist",
    says: "filters.library.explainShortlist",
  },
];

/** The ways a filter is kept, one line each; with lists off, the view alone. */
export function KeptAsLines({ listsOn }: Readonly<{ listsOn: boolean }>) {
  const t = useT();
  const kinds = listsOn ? [SAVED_VIEW, ...LISTS] : [SAVED_VIEW];
  return (
    <ul className="library-kinds">
      {kinds.map(({ glyph: Glyph, name, says }) => (
        <li key={name}>
          <Glyph className="library-glyph" aria-hidden="true" />
          <span>
            <span className="library-kind-name">{t(name)}</span> {t(says)}
          </span>
        </li>
      ))}
    </ul>
  );
}
