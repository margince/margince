// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { useId } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { toBoardDeal } from "../../components/boarddeal";
import { useCompanyMarksByID } from "../../components/companymarks";
import { AppLink } from "../../design-system/applink";
import { Badge } from "../../design-system/atoms";
import { DealCard } from "../../design-system/dealcard";
import { Eyebrow } from "../../design-system/eyebrow";
import { useT } from "../../i18n";
import { useHealthScope } from "../../lib/healthscope";
import { stageNames, usePipelines } from "../../lib/pipelines.queries";
import { problemFieldErrorsOf, unwrap } from "../../lib/problem";
import { routeHash } from "../../lib/router";
import { useMe } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import type { Worklist } from "../../lib/worklisttypes";

type Deal = components["schemas"]["Deal"];

// One row of cards fits a screen's width; the board holds the rest. The read
// takes a few more, so a smaller deal the day's work names can still lead.
const SHOWN = 4;
const READ = 8;

/** The deals the day's work names, by id. */
function dealsTheDayNames(day: Worklist): ReadonlySet<string> {
  const ids = new Set<string>();
  for (const item of [...(day.focus?.items ?? []), ...day.queue]) {
    if (item.subject?.type === "deal") ids.add(item.subject.id);
  }
  return ids;
}

/** The reader's largest open deals, with the ones the day's work names first. */
function inOrder(deals: readonly Deal[], named: ReadonlySet<string>): Deal[] {
  return [...deals].sort(
    (a, b) => Number(named.has(b.id)) - Number(named.has(a.id)),
  );
}

function useOpenDeals(ownerId: string | undefined, enabled: boolean) {
  // The rows one reader scope may see; nothing is read before /me names it.
  const readerScope = useHealthScope();
  return useQuery({
    queryKey: ["deals", "home-open", readerScope ?? "", ownerId],
    enabled: enabled && ownerId !== undefined && readerScope !== undefined,
    queryFn: async ({ signal }) => {
      const read = async (sort?: string) =>
        unwrap(
          await api.GET("/deals", {
            params: {
              query: { owner_id: ownerId, status: "open", sort, limit: READ },
            },
            signal,
          }),
        ).data;
      try {
        return await read("-amount_minor");
      } catch (error) {
        // A role that masks a deal's value may not order by it; it reads the
        // same deals in the list's own order instead.
        const masked = problemFieldErrorsOf(error).some(
          (fault) => fault.code === "field_masked",
        );
        if (!masked) throw error;
        return read();
      }
    },
  });
}

/**
 * The reader's own open deals as the board draws them, under the day's work.
 * It reads once the day has answered, so it never competes with the day's
 * paint. A deal the day's work names leads and says so.
 */
export function ActiveDeals({
  day,
  enabled,
}: Readonly<{ day: Worklist | undefined; enabled: boolean }>) {
  const t = useT();
  const titleId = useId();
  const zone = useViewerZone();
  const ownerId = useMe(false).data?.user?.id;
  const deals = useOpenDeals(ownerId, enabled).data ?? [];
  const named = day ? dealsTheDayNames(day) : new Set<string>();
  const shown = inOrder(deals, named).slice(0, SHOWN);
  const pipelines = usePipelines(shown.length > 0).data;
  const naming = useCompanyMarksByID(
    shown.flatMap((deal) => (deal.company_id ? [deal.company_id] : [])),
  );
  if (shown.length === 0) return null;
  const stages = stageNames(pipelines ?? []);
  return (
    <section className="hz-deals" aria-labelledby={titleId}>
      <div className="hz-deals-head">
        <Eyebrow as="h2" size="small" id={titleId}>
          {t("brief.deals.title")}
        </Eyebrow>
        <AppLink
          className="entity-link t-caption"
          href={routeHash({ screen: "deals" })}
        >
          {t("brief.deals.all")}
        </AppLink>
      </div>
      <ol className="hz-deals-row">
        {shown.map((deal) => {
          const stage = deal.stage_id ? stages.get(deal.stage_id) : undefined;
          return (
            <li key={deal.id}>
              <DealCard
                deal={toBoardDeal(deal, naming)}
                href={routeHash({ screen: "deals", id: deal.id })}
                zone={zone}
                standing={
                  (named.has(deal.id) || stage) && (
                    <>
                      {named.has(deal.id) && (
                        <Badge job="status" tone="warning" dot>
                          {t("brief.deals.needsYou")}
                        </Badge>
                      )}
                      {stage && <Badge job="category">{stage}</Badge>}
                    </>
                  )
                }
              />
            </li>
          );
        })}
      </ol>
    </section>
  );
}
