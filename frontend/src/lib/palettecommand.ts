// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { AvatarKind } from "../design-system/avatarfallback";
import type { Glyph } from "../design-system/materialsymbols";
import type { StatusKind } from "../design-system/statusbadge";
import type { ShortcutId } from "./keymap";
import type { RecentEntry } from "./paletterecents.storage";
import type { Route } from "./router";
import type { SearchHitGroup } from "./searchkinds";
import type { UrlParams } from "./urlstate";

// One row of the ⌘K palette or of the search results page: a screen, setting,
// action or record. The palette runs it; the results page links it.
export type Command = {
  id: string;
  label: string;
  subtitle?: string;
  // Extra terms the row answers to but does not display. A nav label is a
  // presentation choice, and the domain vocabulary outlives it. Pipeline is
  // still the place deals live, and Decisions is still the inbox. Someone typing
  // the older word must not be told the screen does not exist.
  keywords?: readonly string[];
  // A settings page is a "setting": several share a list screen's name, and the
  // badge is what tells the two rows apart.
  type: "screen" | "setting" | "action" | "record";
  // The heading the row is drawn under, already translated. A record hit names
  // its kind here rather than in a badge. So a company and three emails read as
  // two groups, not as four rows saying "Record".
  group?: string;
  // A message, drawn as the product's one citation of an email (subject and
  // date) in place of the label and second line. The date arrives formatted:
  // the caller owns the reader's timezone.
  cite?: Readonly<{ subject: string | null | undefined; occurredAt: string }>;
  // A contact's or a company's mark, drawn in place of the row's glyph: the
  // same chip the record wears everywhere else, keyed on its id.
  mark?: Readonly<{
    identity: string;
    name: string;
    logo?: string | null;
    kind?: AvatarKind;
  }>;
  // Where the row goes. Absent on a row that opens something over the page
  // instead of leaving it, as asking does. A route it never follows would
  // claim a place the reader never ends up.
  route?: Route;
  // A binding the row presses instead of going anywhere, as the keyboard
  // shortcuts list does.
  presses?: ShortcutId;
  // How the page at `route` opens narrowed: the query half of the address.
  dials?: UrlParams;
  // Execution provenance keeps replay separate from recording a new search.
  executedQuery?: string;
  searchedRecord?: Extract<RecentEntry, { kind: "record" }>;
  recent?: RecentEntry;
  pending?: boolean;
  // The row's glyph where it has no mark: a screen's own nav icon.
  icon?: Glyph;
  // The kind of record a hit is, which picks its glyph.
  kind?: SearchHitGroup;
  // Where the record stands, drawn on the right: a status, or a quiet fact.
  status?: Readonly<{ kind: StatusKind; label: string; dot?: boolean }>;
  aside?: string;
};
