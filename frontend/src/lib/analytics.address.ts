// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Analytics' own address dials.
//
// Its own file for the reason `leads.address.ts` is one: a caller that builds a
// link to this screen must not import the screen to learn what the address is
// called. The Brief's pipeline reading opens the section its figure was read
// from, and reaching `analytics.tsx` for that one function would pull every
// report card and its queries into the morning's bundle.

import { navigate, routeHash } from "./router";
import { currentParams, hashWithParams, type UrlParams } from "./urlstate";

// A SECTION is what the address names and what the tabs choose between; a
// REPORT is one result inside it. They were the same thing while every section
// held exactly one report, and keeping them the same would have meant the
// address changing the day a section grew a second result — breaking every
// link anyone had saved to it.
//
// The order is the tab strip's. `analytics.reports.tsx` declares each section's
// reports against this type, so a section cannot be addressable here and
// missing there.
export const SECTIONS = [
  "overview",
  "performance",
  "sdr",
  "leads",
  "partners",
  "conversion",
  "forecast",
  "revenue-by-month",
  "reports",
  "targets",
  "definitions",
  "pipeline",
  "accounts",
  "outcomes",
  "coverage",
  "delivery",
  "questions",
] as const;

export type Section = (typeof SECTIONS)[number];

/** isSection narrows a URL segment, which is any string a reader can type. */
function isSection(value: string | undefined): value is Section {
  return SECTIONS.some((section) => section === value);
}

// The old address named a report. Those links are in bookmarks and in sent
// mail, so each one still answers, with the section that now holds it.
// Keyed by string rather than by a report name, because a RETIRED one is still
// an address somebody saved. `deals-by-stage` names no report the screen draws
// any more — the stage view reads pipeline-current — and the link in a
// bookmark or a sent mail must still land on the section that answers it.
const SECTION_OF_REPORT: Readonly<Record<string, Section>> = {
  forecast: "pipeline",
  "pipeline-current": "pipeline",
  "deals-by-stage": "pipeline",
  "open-deals-per-company": "pipeline",
  "win-loss": "performance",
  "stage-age": "performance",
  "projects-by-phase": "delivery",
  "project-commitments": "delivery",
  "projects-gone-quiet": "delivery",
};

// Performance once held its four views behind one switch, named by `?view=`.
// Each is a tab of its own now, and an address that still names one through the
// switch opens it. Sales stayed under the old name, so it needs no entry.
// A Map, because the key is whatever the address carries: an object literal
// would answer `?view=constructor` with an inherited function.
const SECTION_OF_VIEW: ReadonlyMap<string, Section> = new Map([
  ["sdr", "sdr"],
  ["leads", "leads"],
  ["partners", "partners"],
]);

export function sectionFromAddress(
  segment: string | undefined,
  fallback: Section = "overview",
  view: string | null = null,
): Section {
  if ((segment === undefined || segment === "performance") && view) {
    const named = SECTION_OF_VIEW.get(view);
    if (named) return named;
  }
  if (isSection(segment)) {
    return segment;
  }
  if (segment && segment in SECTION_OF_REPORT) {
    return SECTION_OF_REPORT[segment] ?? fallback;
  }
  return fallback;
}

/**
 * Open one section of Analytics.
 *
 * Which section is open is an ADDRESS and not local state, so a reader can link
 * to one and Back steps between the sections they looked at. One spelling of
 * that navigation, because the tab strip and a reading's door are the same
 * move: the strip chooses a view, and a door sends a reader to the section
 * holding the rows their figure was read from.
 */
export function openAnalyticsSection(section: Section): void {
  // The dials travel, so every tab reads the period the reader chose. The old
  // view switch does not: the section is the view now.
  const params = new Map(currentParams());
  params.delete("view");
  navigate({ screen: "analytics", id: section }, params);
}

/**
 * The address of one section asked with `dials` alone, for a door that
 * carries the question it was read under rather than whatever the bar holds.
 * A link, so a modified click opens it in a new tab.
 */
export function analyticsSectionHref(
  section: Section,
  dials: UrlParams,
): string {
  return hashWithParams(routeHash({ screen: "analytics", id: section }), dials);
}

/**
 * Open one saved question, answered for whoever follows the link. The run id
 * rides a segment below the section, so the address is the thing to share.
 */
export function openSavedQuestion(runId: string): void {
  navigate({ screen: "analytics", id: "questions", id2: runId });
}
