// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "../../design-system/applink";
import { FactLine } from "../../design-system/factline";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import type { HomeDeals } from "../../lib/homedeals";
import { useHomeDeals } from "../../lib/homedeals";
import { labelFor, valueFor } from "../../lib/labelfor";
import { useSectionView } from "./home.currency";
import { useSystemFixHref } from "./home.systemfix";

type Issue = HomeDeals["system"]["issues"][number];
type Messaging = NonNullable<Issue["messaging"]>;

const KIND_WORD: Record<Issue["kind"], MessageKey> = {
  capture: "home.system.kind.capture",
  booking: "home.system.kind.booking",
  ai_work: "home.system.kind.ai_work",
  automation: "home.system.kind.automation",
  messaging: "home.system.kind.messaging",
  other: "home.system.kind.other",
};

const PROVIDER_WORD: Record<Messaging["provider"], MessageKey> = {
  whatsapp: "home.system.provider.whatsapp",
  zalo_oa: "home.system.provider.zalo_oa",
  telegram: "home.system.provider.telegram",
  telegram_business: "home.system.provider.telegram_business",
};

/** The cause System health counts the account under, with its fix on the row. */
const CONCERN_SENTENCE: Record<Messaging["concern"], MessageKey> = {
  token_refused: "home.system.messaging.token_refused",
  token_expiring: "home.system.messaging.token_expiring",
  stopped: "home.system.messaging.stopped",
  permission_missing: "home.system.messaging.permission_missing",
  deliveries_refused: "home.system.messaging.deliveries_refused",
  filing_failed: "home.system.messaging.filing_failed",
  awaiting_approval: "home.system.messaging.awaiting_approval",
  polling_stopped: "home.system.messaging.polling_stopped",
};

/** What nameless failures of a kind are called beside named ones. */
const OTHERS_WORD: Partial<Record<Issue["kind"], MessageKey>> = {
  capture: "home.system.others.capture",
  ai_work: "home.system.others.ai_work",
  automation: "home.system.others.automation",
};

type Row = Readonly<{
  key: string;
  issue: Issue;
  href: string;
  /** Failures summed over the issues that read alike and open the same fix. */
  count: number;
}>;

/** One row for each kind, title, cause and fix, the nameless ones last. */
function systemRows(
  issues: readonly Issue[],
  fixHref: ReturnType<typeof useSystemFixHref>,
): Row[] {
  const rows = new Map<string, Row>();
  for (const issue of issues) {
    const href = fixHref(issue.fix);
    const { messaging } = issue;
    const key = JSON.stringify([
      issue.kind,
      issue.title,
      messaging?.provider,
      messaging?.concern,
      href,
    ]);
    const count = (rows.get(key)?.count ?? 0) + issue.occurrences;
    rows.set(key, { key, issue, href, count });
  }
  return [...rows.values()].sort(
    (a, b) => Number(!a.issue.title) - Number(!b.issue.title),
  );
}

/** The rows the System tab draws, and so what it counts. */
export function useSystemRows(data: HomeDeals | undefined): readonly Row[] {
  return systemRows(data?.system.issues ?? [], useSystemFixHref());
}

function IssueRow({
  row: { issue, href, count },
  besideNamed,
}: Readonly<{
  row: Row;
  /** Whether a named issue of the same kind stands in the list. */
  besideNamed: boolean;
}>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const { messaging } = issue;
  const kind = t(labelFor(KIND_WORD, issue.kind));
  const others = besideNamed ? OTHERS_WORD[issue.kind] : undefined;
  const title = issue.title ?? (others ? t(others) : kind);
  const provider =
    messaging && valueFor(PROVIDER_WORD, messaging.provider, undefined);
  const concern =
    messaging && valueFor(CONCERN_SENTENCE, messaging.concern, undefined);
  const failed = plural(
    issue.title ? "home.system.failed" : "home.system.failures",
    count,
    { count: formatNumber(count, locale) },
  );
  const facts = [
    provider ? t(provider) : issue.title && kind,
    concern ? t(concern) : failed,
  ].filter((fact): fact is string => Boolean(fact));
  return (
    <li className="home-system-row">
      <div>
        <p className="home-system-title">{title}</p>
        <p className="t-caption">
          <FactLine facts={facts} />
        </p>
      </div>
      <AppLink
        className="btn btn-primary"
        href={href}
        aria-label={t("home.row.verbFor", {
          verb: t("home.system.fix"),
          title,
        })}
      >
        {t("home.system.fix")}
      </AppLink>
    </li>
  );
}

/**
 * The System tab of the drawer, from Home's own read. A read that is partial or
 * failed is never drawn as an empty list: it names what did not answer.
 */
export function HomeSystem() {
  const t = useT();
  const query = useHomeDeals();
  const rows = useSystemRows(query.data);
  const view = useSectionView(query.data?.system.state, rows.length, {
    pending: query.isPending,
    refreshFailed: query.isRefetchError,
    answeredAt: query.dataUpdatedAt,
    onRetry: () => void query.refetch(),
  });
  return (
    <div className="home-system">
      <SurfaceState
        state={view.state}
        emptyLabel={t("worklist.clear.system")}
        loadingLabel={t("worklist.view.system")}
        detail={view.detail}
      >
        <ul className="home-system-rows">
          {rows.map((row) => (
            <IssueRow
              key={row.key}
              row={row}
              besideNamed={rows.some(
                ({ issue }) => issue.title && issue.kind === row.issue.kind,
              )}
            />
          ))}
        </ul>
      </SurfaceState>
    </div>
  );
}
