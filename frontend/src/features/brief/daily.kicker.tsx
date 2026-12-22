// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "../../design-system/applink";
import { activityDay } from "../../format/activitywhen";
import { formatDateAbbrev } from "../../format/format.dates";
import { type Locale, type Translator, useLocale, useT } from "../../i18n";
import { recordRoute } from "../../lib/entity";
import { dealHref } from "../../lib/homedealrow";
import type { HomeDealRow, HomeDeals } from "../../lib/homedeals";
import { routeHash } from "../../lib/router";
import { useViewerZone } from "../../lib/viewerzone";
import { subjectHref } from "../../lib/worklistcopy";
import type { Recommendation } from "./daily.model";
import { conciseDealName } from "./daily.pipeline";
import { type HomeLeadRow, leadHref, leadSourceText } from "./homeleadrow";

type WorklistItem = HomeDeals["other_work"][number];

/** The record a recommendation is about, linked: company and deal, the lead, or the subject. */
export function Kicker({ rec }: Readonly<{ rec: Recommendation }>) {
  const deal =
    rec.deal ?? (rec.entry?.kind === "deal" ? rec.entry.deal : undefined);
  const lead =
    rec.lead ?? (rec.entry?.kind === "lead" ? rec.entry.lead : undefined);
  const item =
    rec.item ?? (rec.entry?.kind === "other" ? rec.entry.item : undefined);
  if (deal) return <DealKicker deal={deal} />;
  if (lead) return <LeadKicker lead={lead} />;
  return item ? <ItemKicker item={item} /> : null;
}

/** Who a piece of work on its own is with, or its subject, and when it was sent. */
export function itemKicker(item: WorklistItem, locale: Locale, zone: string) {
  return {
    label: item.contact?.label ?? item.subject?.label,
    sent:
      item.source === "awaiting_reply" && item.occurred_at
        ? activityDay(
            item.occurred_at,
            item.occurred_precision,
            locale,
            zone,
            formatDateAbbrev,
          )
        : undefined,
  };
}

/** The lead's own line: its company, where it came from and the day it arrived. */
export function leadKicker(
  lead: HomeLeadRow,
  t: Translator,
  locale: Locale,
  zone: string,
) {
  return {
    source: leadSourceText(lead, t),
    arrived: activityDay(
      lead.arrived_at,
      "instant",
      locale,
      zone,
      formatDateAbbrev,
    ),
  };
}

function ItemKicker({ item }: Readonly<{ item: WorklistItem }>) {
  const { locale } = useLocale();
  const zone = useViewerZone();
  const subject = item.subject;
  const href = subject ? subjectHref({ subject }) : undefined;
  const { label, sent } = itemKicker(item, locale, zone);
  if (!label && !sent) return null;
  return (
    <p className="daily-kicker">
      {label &&
        (href ? <AppLink href={href}>{label}</AppLink> : <span>{label}</span>)}
      {label && sent && (
        <span className="daily-kicker-rule" aria-hidden="true">
          /
        </span>
      )}
      {sent && <span className="t-num">{sent}</span>}
    </p>
  );
}

function DealKicker({ deal }: Readonly<{ deal: HomeDealRow }>) {
  const company = deal.company;
  const companyRoute = company ? recordRoute("company", company.id) : null;
  return (
    <p className="daily-kicker">
      {company &&
        (companyRoute ? (
          <AppLink href={routeHash(companyRoute)}>{company.name}</AppLink>
        ) : (
          <span>{company.name}</span>
        ))}
      {company && (
        <span className="daily-kicker-rule" aria-hidden="true">
          /
        </span>
      )}
      <AppLink href={dealHref(deal)}>{conciseDealName(deal.name)}</AppLink>
    </p>
  );
}

/** The lead, its company, where it came from and the day it arrived. */
function LeadKicker({ lead }: Readonly<{ lead: HomeLeadRow }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const { source, arrived } = leadKicker(lead, t, locale, zone);
  return (
    <p className="daily-kicker">
      <AppLink href={leadHref(lead)}>{lead.name}</AppLink>
      {lead.company && (
        <>
          <span className="daily-kicker-rule" aria-hidden="true">
            /
          </span>
          <span>{lead.company}</span>
        </>
      )}
      <span className="daily-kicker-rule" aria-hidden="true">
        /
      </span>
      <span>{source}</span>
      <span className="daily-kicker-rule" aria-hidden="true">
        /
      </span>
      <span className="t-num">{arrived}</span>
    </p>
  );
}
