// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { RelationshipMapLabels } from "../design-system/relationshipmap";
import { formatNumber } from "../format/format";
import type { Locale, useT } from "../i18n";

/**
 * The words of the relationship map, which a company and a contact page both
 * draw. `region` names what the drawing is of, so the contact page passes its
 * own: "at this account" is wrong there.
 */
export function mapLabels(
  t: ReturnType<typeof useT>,
  locale: Locale,
  region = t("co.contacts.map.region"),
): RelationshipMapLabels {
  return {
    region,
    band: {
      strong: t("co.routeIn.band.strong"),
      developing: t("co.routeIn.band.some"),
      cold: t("co.routeIn.band.faint"),
    },
    bestRoute: t("co.contacts.map.bestRoute"),
    alternatives: t("co.contacts.map.alternatives"),
    noRoute: t("co.contacts.map.noRoute"),
    laneMore: (hidden: number) =>
      t("co.contacts.map.more", { count: formatNumber(hidden, locale) }),
    clearFocus: t("co.contacts.map.clear"),
    emptyTitle: t("co.contacts.map.emptyTitle"),
    emptyBody: t("co.contacts.map.emptyBody"),
    nothingSelected: t("co.contacts.map.nothingSelected"),
  };
}
