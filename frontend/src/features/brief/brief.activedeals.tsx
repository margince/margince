// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { toBoardDeal } from "../../components/boarddeal";
import { useCompanyMarksByID } from "../../components/companymarks";
import { AppLink } from "../../design-system/applink";
import { DealCard } from "../../design-system/dealcard";
import { OverviewCard } from "../../design-system/overviewcard";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import { useHealthScope } from "../../lib/healthscope";
import { inPositionOrder, usePipelines } from "../../lib/pipelines.queries";
import { problemFieldErrorsOf, unwrap } from "../../lib/problem";
import { routeHash } from "../../lib/router";
import { useMe } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import type { Worklist, WorklistItem } from "../../lib/worklisttypes";
import { taskName } from "./brief.taskcard";

type Deal = components["schemas"]["Deal"];
type Pipeline = components["schemas"]["Pipeline"];

// One row of cards fits a screen's width; the board holds the rest. The read
// takes a few more, so a smaller deal the day's work names can still lead.
const SHOWN = 5;
const READ = 8;

/** The first of the day's work naming each deal, by the deal's id. */
function dealsTheDayNames(day: Worklist): ReadonlyMap<string, WorklistItem> {
  const named = new Map<string, WorklistItem>();
  for (const item of [...(day.focus?.items ?? []), ...day.queue]) {
    if (item.subject?.type === "deal" && !named.has(item.subject.id))
      named.set(item.subject.id, item);
  }
  return named;
}

type Step = Readonly<{ name: string; n: number; total: number }>;

/** Each open stage by id: its name and its place among its pipeline's open stages. */
function openSteps(pipelines: readonly Pipeline[]): Map<string, Step> {
  const steps = new Map<string, Step>();
  for (const pipeline of pipelines) {
    const open = inPositionOrder(
      (pipeline.stages ?? []).filter(
        (stage) => stage.semantic === "open" && !stage.archived_at,
      ),
    );
    for (const [index, stage] of open.entries()) {
      steps.set(stage.id, {
        name: stage.name,
        n: index + 1,
        total: open.length,
      });
    }
  }
  return steps;
}

/** How far the deal has come, one segment per open stage. */
function StageSteps({ step }: Readonly<{ step: Step }>) {
  const t = useT();
  const { locale } = useLocale();
  return (
    <span
      className="hz-deal-steps"
      role="img"
      aria-label={`${step.name}, ${t("standing.ladder.position", { n: formatNumber(step.n, locale), total: formatNumber(step.total, locale) })}`}
    >
      {Array.from({ length: step.total }, (_, index) => (
        <span
          // biome-ignore lint/suspicious/noArrayIndexKey: a segment is its stage's place
          key={index}
          className={index < step.n ? "hz-deal-step-on" : undefined}
        />
      ))}
    </span>
  );
}

/** The reader's largest open deals, with the ones the day's work names first. */
function inOrder(
  deals: readonly Deal[],
  named: ReadonlyMap<string, WorklistItem>,
): Deal[] {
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
  const { locale } = useLocale();
  const zone = useViewerZone();
  const viewer = useMe(false).data?.user;
  const ownerId = viewer?.id;
  const deals = useOpenDeals(ownerId, enabled).data ?? [];
  const named = day ? dealsTheDayNames(day) : new Map<string, WorklistItem>();
  const shown = inOrder(deals, named).slice(0, SHOWN);
  const pipelines = usePipelines(shown.length > 0).data;
  const naming = useCompanyMarksByID(
    shown.flatMap((deal) => (deal.company_id ? [deal.company_id] : [])),
  );
  if (shown.length === 0) return null;
  const steps = openSteps(pipelines ?? []);
  return (
    <OverviewCard
      title={t("brief.deals.title")}
      action={
        <AppLink className="btn btn-link" href={routeHash({ screen: "deals" })}>
          {t("brief.deals.all")}
        </AppLink>
      }
    >
      <ol className="hz-deals-row">
        {shown.map((deal) => {
          const step = deal.stage_id ? steps.get(deal.stage_id) : undefined;
          const work = named.get(deal.id);
          return (
            <li
              key={deal.id}
              className={
                deal.expected_close_date ? undefined : "hz-deal-undated"
              }
            >
              <DealCard
                // The stage steps already gauge progress; a ring is a second one.
                deal={{ ...toBoardDeal(deal, naming), probabilityPct: null }}
                href={routeHash({ screen: "deals", id: deal.id })}
                zone={zone}
                standing={
                  (work || step) && (
                    <>
                      {step && <StageSteps step={step} />}
                      {work && (
                        <span className="hz-deal-why">
                          <span className="sr-only">
                            {t("brief.deals.needsYou")}:{" "}
                          </span>
                          {taskName(work, viewer, t, locale)}
                        </span>
                      )}
                    </>
                  )
                }
              />
            </li>
          );
        })}
      </ol>
    </OverviewCard>
  );
}
