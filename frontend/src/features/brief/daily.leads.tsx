// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { type ReactNode, useId, useState } from "react";
import { AppLink } from "../../design-system/applink";
import { ArrowRight } from "../../design-system/icons";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { HomeDeals } from "../../lib/homedeals";
import { missingAssessment } from "../../lib/leadassessment";
import { routeHash } from "../../lib/router";
import { usePhoneViewport } from "../../lib/viewport";
import { DailyAdd, DailyEmptyLine, DailyStrip } from "./daily.empty";
import { DormantLine, LeadCard, QuietLeads } from "./daily.leads.rows";
import { leadCards } from "./daily.leads.shown";
import {
  PageOpening,
  SectionHead,
  SeeSection,
  ShowMore,
} from "./daily.section";
import { useSectionView } from "./home.currency";
import { FoldedLine, WaitingLines } from "./home.leads";
import { type HomeLeadRow, leadsInHomeOrder } from "./homeleadrow";

type SectionRead = Parameters<typeof useSectionView>[2];

type LeadsProps = Readonly<{
  data: HomeDeals | undefined;
  read: SectionRead;
}>;

function useLeads({ data, read }: LeadsProps, full: boolean) {
  const rows = leadsInHomeOrder(data?.leads.rows ?? []);
  const view = useSectionView(data?.sections.leads, rows.length, read);
  return { rows, view, ...leadCards(data, rows, full, view.currency) };
}

/** How many leads a phone's front page starts with; a wide one sets them all side by side. */
const SHOWN_ON_PHONE = 2;

/** Leads on the front page: the first three, side by side. */
export function DailyLeads({ data, read }: LeadsProps) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const titleId = useId();
  const listId = useId();
  const phone = usePhoneViewport();
  const [whole, setWhole] = useState(false);
  const leads = useLeads({ data, read }, false);
  const { rows, view, shown, waiting, none, cards } = leads;
  const quiet =
    !cards.length && !waiting?.length && view.currency === "confirmed_empty";
  const listed = phone && !whole ? shown.slice(0, SHOWN_ON_PHONE) : shown;
  const open = rows.filter((row) => row.unassigned).length;
  return (
    <section
      className="daily-section"
      id="home-leads"
      aria-labelledby={titleId}
    >
      <SectionHead
        id={titleId}
        title={t("daily.page.leads")}
        note={
          open > 0 && (
            <span data-urgent>
              {plural("daily.leads.unassigned", open, {
                count: formatNumber(open, locale),
              })}
            </span>
          )
        }
        more={<SeeSection page="leads" label={t("daily.leads.seeAll")} />}
      />
      {quiet ? (
        <QuietLine leads={data?.leads} none={none} label={view.emptyLabel} />
      ) : (
        <>
          {leads.showActive && (
            <SurfaceState
              state={view.state}
              emptyLabel={view.emptyLabel}
              loadingLabel={t("daily.page.leads")}
              detail={view.detail}
            >
              <ul className="daily-lead-cards" id={listId}>
                {listed.map((row) => (
                  <LeadCard key={row.id} row={row} full={false} />
                ))}
              </ul>
              {phone && (
                <ShowMore
                  hidden={shown.length - SHOWN_ON_PHONE}
                  open={whole}
                  controls={listId}
                  onToggle={() => setWhole(!whole)}
                />
              )}
            </SurfaceState>
          )}
          {leads.outsideOnly && !cards.length && (
            <p className="daily-foot">{t("daily.review.outsideSales")}</p>
          )}
          {waiting && <WaitingLines waiting={waiting} />}
          <QuietLeads
            folded={leads.folded}
            full={false}
            shown={cards}
            prospects={leads.prospects}
          />
          <DormantLine leads={data?.leads} />
        </>
      )}
    </section>
  );
}

/** One group on the Leads page, under its own head. */
function LeadGroup({
  title,
  rows,
}: Readonly<{ title: string; rows: readonly HomeLeadRow[] }>) {
  const titleId = useId();
  const { locale } = useLocale();
  if (!rows.length) return null;
  return (
    <section className="daily-section" aria-labelledby={titleId}>
      <SectionHead
        as="h3"
        id={titleId}
        title={title}
        note={formatNumber(rows.length, locale)}
      />
      <ul className="daily-lead-cards" data-page>
        {rows.map((row) => (
          <LeadCard key={row.id} row={row} full />
        ))}
      </ul>
    </section>
  );
}

/** The Leads page: every lead Home lists, then the ones that owe nothing today. */
export function LeadsPage({ data, read }: LeadsProps) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const titleId = useId();
  const leads = useLeads({ data, read }, true);
  const { rows, view, waiting, none, cards, folded } = leads;
  const free = rows.filter((row) => row.unassigned);
  if (view.currency === "confirmed_empty" && none)
    return (
      <section id="home-leads" aria-labelledby={titleId}>
        <DailyStrip
          titleId={titleId}
          title={t("daily.leads.empty")}
          words={{ said: t("daily.leads.emptyNote"), step: true }}
          action={<DailyAdd kind="lead" />}
        />
      </section>
    );
  return (
    <section id="home-leads" aria-labelledby={titleId}>
      <PageOpening
        id={titleId}
        scene="beacon"
        title={
          !view.answered
            ? t("daily.page.leads")
            : rows.length
              ? plural("daily.leads.needYou", rows.length, {
                  count: formatNumber(rows.length, locale),
                })
              : t("daily.leads.noneDue")
        }
        note={
          view.answered && free.length > 0
            ? plural("daily.leads.free", free.length, {
                count: formatNumber(free.length, locale),
              })
            : undefined
        }
      />
      <p className="daily-pages-more">
        <AppLink
          className="daily-arrow-link"
          href={routeHash({ screen: "leads" })}
        >
          {t("daily.leads.seeAll")}
          <ArrowRight aria-hidden="true" />
        </AppLink>
      </p>
      {leads.showActive && (
        <SurfaceState
          state={view.state}
          emptyLabel={view.emptyLabel}
          loadingLabel={t("daily.page.leads")}
          detail={view.detail}
        >
          <LeadGroup
            title={t("daily.leads.yours")}
            rows={rows.filter((row) => !row.unassigned)}
          />
          <LeadGroup title={t("home.lead.unassigned")} rows={free} />
        </SurfaceState>
      )}
      {leads.outsideOnly && !cards.length && (
        <p className="daily-foot">{t("daily.review.outsideSales")}</p>
      )}
      {waiting && <WaitingLines waiting={waiting} />}
      {(cards.length > 0 || folded) && (
        <QuietGroup>
          <QuietLeads
            folded={folded}
            full
            shown={cards}
            prospects={leads.prospects}
          />
        </QuietGroup>
      )}
      <DormantLine leads={data?.leads} />
    </section>
  );
}

function QuietGroup({ children }: Readonly<{ children: ReactNode }>) {
  const t = useT();
  const titleId = useId();
  return (
    <section className="daily-section" aria-labelledby={titleId}>
      <SectionHead as="h3" id={titleId} title={t("daily.leads.later")} />
      {children}
    </section>
  );
}

function QuietLine({
  leads,
  label,
  none,
}: Readonly<{ none: boolean; leads?: HomeDeals["leads"]; label: string }>) {
  const folded = leads?.folded;
  const t = useT();

  return none ? (
    <DailyEmptyLine
      text={t("daily.leads.empty")}
      action={<DailyAdd kind="lead" />}
    />
  ) : (
    <div className="daily-leads-quiet-line">
      {!folded?.entries?.some(missingAssessment) && (
        <p className="daily-foot">{label}</p>
      )}
      {folded && <FoldedLine folded={folded} />}
      <DormantLine leads={leads} />
    </div>
  );
}
