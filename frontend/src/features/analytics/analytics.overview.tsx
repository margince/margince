// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { UseQueryResult } from "@tanstack/react-query";
import { type ReactNode, useLayoutEffect, useRef } from "react";
import type { components } from "../../api/schema";
import { EmptyState, PendingBody } from "../../design-system/atoms";
import { ViewTabs } from "../../design-system/listsurface";
import { QueryGate } from "../../design-system/querystates";
import { useT } from "../../i18n";
import { useCan } from "../../lib/capability";
import { useMe } from "../../lib/session";
import {
  currentParams,
  replaceParams,
  type UrlParams,
  useAddressWriters,
  useUrlParams,
} from "../../lib/urlstate";
import type { AnalyticsScope } from "./analytics.context";
import type { OverviewView } from "./analytics.overview.choice";
import {
  chooseContext,
  dialsOf,
  noteContext,
  type OverviewDials,
  rememberView,
  withContext,
} from "./analytics.overview.context";
import { overviewOpening } from "./analytics.overview.opening";
import { MyProspecting } from "./analytics.overview.prospecting";
import { SalesReview } from "./analytics.overview.sales";
import { TeamProspecting } from "./analytics.overview.team";
import { useReturnFocus } from "./analytics.returnfocus";
import {
  useReportingCatalog,
  useReportingFramework,
} from "./reporting.queries";

type AnalyticsContext = components["schemas"]["AnalyticsContext"];
type Catalog = components["schemas"]["ReportingCatalog"];
type Framework = components["schemas"]["ReportingFramework"];

type OverviewProps = Readonly<{
  context: AnalyticsContext;
  scope: AnalyticsScope;
  scopeControl: ReactNode;
  emptyNotice: (holdsDeals: boolean | undefined) => ReactNode;
}>;

/**
 * Analytics' opening page: Sales review, My prospecting or Team prospecting,
 * prepared from the server's presets. The address names the view, then the
 * reader's last choice, then the one their work suggests. Each view keeps
 * its own question the same way: the address, then what was remembered.
 */
export function AnalyticsOverview(props: OverviewProps) {
  const t = useT();
  const catalog = useReportingCatalog();
  const me = useMe();
  const framework = useReportingFramework(
    useCan("reporting_framework", "read"),
  );
  const surface = useRef<HTMLDivElement>(null);
  useReturnFocus(surface);
  return (
    <div ref={surface} className="analytics-overview">
      {/* What was remembered belongs to an account, so the page waits for
          the session rather than asking twice. */}
      {me.isPending ? (
        <PendingBody label={t("analytics.sectionOverview")} />
      ) : (
        <QueryGate
          query={catalog}
          pendingLabel={t("analytics.sectionOverview")}
        >
          {(catalog) => (
            <OverviewBoard
              {...props}
              catalog={catalog}
              framework={framework}
              account={me.data?.user.id ?? null}
            />
          )}
        </QueryGate>
      )}
    </div>
  );
}

function OverviewBoard({
  context,
  scope,
  scopeControl,
  emptyNotice,
  catalog,
  framework,
  account,
}: OverviewProps &
  Readonly<{
    catalog: Catalog;
    framework: UseQueryResult<Framework>;
    account: string | null;
  }>) {
  const t = useT();
  const [params] = useUrlParams();
  const { offered, view, restore, waitsForWork } = overviewOpening({
    catalog,
    context,
    params,
    framework,
    account,
  });
  useOverviewMemory(account, view, params, restore);
  // Only a recommendation waits on the framework, and a remembered question
  // is put in the address first, so the wrong figures are never asked for.
  if (waitsForWork || restore)
    return <PendingBody label={t("analytics.sectionOverview")} />;
  if (!view) return <EmptyState>{t("reporting.noViews")}</EmptyState>;
  const viewLabels = {
    sales: t("analytics.overview.sales"),
    prospecting: t("analytics.overview.prospecting"),
    team: t("analytics.overview.team"),
  };
  const switcher =
    offered.length > 1 ? (
      <ViewTabs
        views={offered.map((id) => ({ id, label: viewLabels[id] }))}
        activeView={offered.indexOf(view)}
        label={t("analytics.overview.views")}
        onViewChange={(index) => {
          const next = offered[index];
          if (next) chooseView(account, next);
        }}
      />
    ) : null;
  if (view === "team")
    return (
      <TeamProspecting
        key={view}
        catalog={catalog}
        scope={scope}
        workflow={framework}
        switcher={switcher}
        scopeControl={scopeControl}
      />
    );
  return view === "sales" ? (
    <SalesReview
      key={view}
      catalog={catalog}
      scope={scope}
      switcher={switcher}
      scopeControl={scopeControl}
      emptyNotice={emptyNotice}
    />
  ) : (
    <MyProspecting
      key={view}
      catalog={catalog}
      context={context}
      workflow={framework}
      switcher={switcher}
    />
  );
}

/**
 * Puts a remembered question in the address, and keeps each view's question
 * as it changes. Every question shown is noted for this tab. Only a dial the
 * reader turns becomes their own choice, so opening a shared link changes
 * nothing they chose.
 */
function useOverviewMemory(
  account: string | null,
  view: OverviewView | undefined,
  params: UrlParams,
  restore: OverviewDials | undefined,
): void {
  const shown = useRef<string | null>(null);
  const dials = view ? dialsOf(params, view) : {};
  const signature = `${view}:${JSON.stringify(restore ?? dials)}`;
  const writers = useAddressWriters();
  // biome-ignore lint/correctness/useExhaustiveDependencies: the signature spells view, dials and restore
  useLayoutEffect(() => {
    if (!account || !view) return;
    const before = shown.current;
    shown.current = signature;
    if (restore) {
      writers.replaceParams(withContext(currentParams(), view, restore));
      return;
    }
    const turned = before?.startsWith(`${view}:`) && before !== signature;
    if (turned) chooseContext(account, view, dials);
    else noteContext(account, view, dials);
  }, [account, signature, writers]);
}

// An explicit choice of view is remembered and written to the address. Back
// from a record and a copied link then open the same view. The view opens on
// its own question, never on the one just left.
function chooseView(account: string | null, view: OverviewView): void {
  if (account) rememberView(account, view);
  replaceParams(withContext(currentParams(), view, {}));
}
