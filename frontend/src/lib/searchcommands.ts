// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Search hits as rows: the one reading the ⌘K palette and the results page
// share, so a hit looks the same in both.

import type { components } from "../api/schema";
import { avatarKindOf } from "../design-system/avatarfallback";
import { MessageSquare } from "../design-system/icons";
import { TIMELINE_ICON } from "../design-system/timelineicons";
import { activityDay } from "../format/activitywhen";
import type { Translator } from "../i18n";
import { SCREEN_ENTITY } from "./entity";
import { valueFor } from "./labelfor";
import type { Command } from "./palettecommand";
import type { Route } from "./router";
import {
  bestIdentifierMatch,
  groupSearchHits,
  type KindDirectory,
  type SearchHitType,
  searchGroupHeading,
  searchHitDestination,
  searchHitGroup,
  searchHitHasCard,
  searchHitType,
} from "./searchkinds";
import { describeHit, type HitReading } from "./searchstanding";

type SearchResult = components["schemas"]["SearchResult"];

/** How many hits of each type an answer carries; a floor where it held more. */
export type HitCounts = Readonly<{
  counts: Partial<Record<SearchHitType, number>>;
  floors: Partial<Record<SearchHitType, boolean>>;
}>;

// The second line says which one of a kind this is; the group heading
// already says what kind. A project's is its key and its account, which is
// how two projects called "Rollout" are told apart, and the server sends it.
function secondLine(hit: SearchResult, t: Translator): string | undefined {
  // A partner is a property of a company rather than a kind of its own.
  if (hit.type === "company" && hit.is_partner === true) {
    return t("search.partner.badge");
  }
  // A contact found through its employer, which is why it is listed at all.
  if (hit.works_at) {
    return t("search.contact.worksAt", {
      company: hit.works_at.company_name,
    });
  }
  return hit.snippet ?? undefined;
}

/**
 * Hits as the rows the palette and the results page both draw, grouped and
 * in group order. An activity's route is the results screen with it open in
 * its panel, the one page that already owns both drawers. A hit with nowhere
 * to go (an extension's kind) has no route.
 */
export function searchHitCommands(
  hits: readonly SearchResult[],
  query: string,
  reading: HitReading,
  directory: KindDirectory = [],
): Command[] {
  const { t, locale, zone } = reading;
  return groupSearchHits([...hits]).flatMap(({ group, hits: inGroup }) =>
    inGroup.map(
      (hit): Command => ({
        id: `record:${hit.type}:${hit.id}`,
        label: hit.title ?? hit.id,
        ...describeHit(hit, secondLine(hit, t), reading),
        kind: searchHitGroup(hit),
        // An activity wears its own kind's glyph, as on the timeline: a call
        // and a note with one title are told apart at a glance.
        icon: hit.activity?.kind
          ? valueFor(TIMELINE_ICON, hit.activity.kind, MessageSquare)
          : undefined,
        // A message is cited the way every surface cites one; this file
        // carries the subject and the date and draws neither.
        cite: hit.email_summary
          ? {
              subject: hit.email_summary.subject,
              occurredAt: activityDay(
                hit.email_summary.occurred_at,
                hit.email_summary.occurred_precision,
                locale,
                zone,
              ),
            }
          : undefined,
        mark: searchHitHasCard(hit.type)
          ? {
              identity: hit.id,
              name: hit.title ?? hit.id,
              logo: hit.logo_url,
              kind: avatarKindOf(hit.type),
            }
          : undefined,
        // The palette draws no extension's hit, so it passes no directory.
        group: searchGroupHeading(group, t, directory),
        type: "record",
        ...hitRoute(hit, query),
      }),
    ),
  );
}

function hitRoute(
  hit: SearchResult,
  query: string,
): Pick<Command, "route" | "executedQuery" | "searchedRecord"> {
  const route = searchHitDestination(hit, query);
  if (!route) return {};
  return {
    route,
    executedQuery: query,
    searchedRecord: recentRecord(hit, route),
  };
}

/** Puts the hit whose whole name the words are first, under its own heading. */
export function withBestMatch(
  commands: Command[],
  hits: readonly SearchResult[],
  t: Translator,
): void {
  const best = bestIdentifierMatch([...hits]);
  const command =
    best &&
    commands.find((item) => item.id === `record:${best.type}:${best.id}`);
  if (command) {
    commands.unshift({
      ...command,
      id: `best:${command.id}`,
      group: t("search.bestMatch"),
    });
  }
}

export function hitCounts(
  hits: readonly SearchResult[],
  more: readonly string[],
): HitCounts {
  const counts: Partial<Record<SearchHitType, number>> = {};
  const floors: Partial<Record<SearchHitType, boolean>> = {};
  for (const hit of hits) {
    const type = searchHitType(hit.type);
    if (!type) continue;
    counts[type] = (counts[type] ?? 0) + 1;
    floors[type] = more.includes(type);
  }
  return { counts, floors };
}

function recentRecord(
  hit: SearchResult,
  route: Route,
): Command["searchedRecord"] {
  const kind = SCREEN_ENTITY[route.screen];
  if (!kind || route.id !== hit.id) return undefined;
  return {
    kind: "record",
    entity_type: kind,
    id: hit.id,
    label: hit.title ?? hit.id,
  };
}
