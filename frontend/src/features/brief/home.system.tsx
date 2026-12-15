// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "../../design-system/applink";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import type { HomeDeals } from "../../lib/homedeals";
import { useHomeDeals } from "../../lib/homedeals";
import { labelFor, valueFor } from "../../lib/labelfor";
import { useSectionView } from "./home.currency";
import { HomeRow } from "./home.row";
import { useSystemFixHref } from "./home.systemfix";

type Issue = HomeDeals["system"]["issues"][number];
type IssueGroup = Readonly<{ key: string; issue: Issue; occurrences: number }>;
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

/** A group of several records opens their screen: a link to one record hides the rest. */
export function groupIssues(issues: readonly Issue[]): IssueGroup[] {
  const groups = new Map<string, IssueGroup>();
  for (const issue of issues) {
    const key = [
      issue.kind,
      issue.title ?? "",
      issue.fix.screen,
      issue.messaging?.provider ?? "",
      issue.messaging?.concern ?? "",
    ].join("|");
    const seen = groups.get(key);
    groups.set(
      key,
      seen
        ? {
            key,
            issue: sameRecord(seen.issue, issue)
              ? seen.issue
              : { ...seen.issue, fix: { screen: issue.fix.screen } },
            occurrences: seen.occurrences + issue.occurrences,
          }
        : { key, issue, occurrences: issue.occurrences },
    );
  }
  return [...groups.values()];
}

const sameRecord = (a: Issue, b: Issue) =>
  (a.fix.record_id ?? "") === (b.fix.record_id ?? "");

function IssueRow({
  issue,
  occurrences,
}: Readonly<{ issue: Issue; occurrences: number }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const fixHref = useSystemFixHref();
  const kind = t(labelFor(KIND_WORD, issue.kind));
  const title = issue.title ?? kind;
  const messaging = issue.messaging;
  const provider =
    messaging && valueFor(PROVIDER_WORD, messaging.provider, undefined);
  const concern =
    messaging && valueFor(CONCERN_SENTENCE, messaging.concern, undefined);
  return (
    <HomeRow
      mark="other"
      title={title}
      context={provider ? t(provider) : issue.title ? kind : undefined}
      sentence={
        concern
          ? t(concern)
          : plural("worklist.batch.system_incident", occurrences, {
              cause: title,
              count: formatNumber(occurrences, locale),
            })
      }
      action={
        <AppLink
          className="btn btn-ghost"
          href={fixHref(issue.fix)}
          aria-label={t("home.row.verbFor", {
            verb: t("home.system.fix"),
            title,
          })}
        >
          {t("home.system.fix")}
        </AppLink>
      }
    />
  );
}

/**
 * The System tab of the drawer, from Home's own read. A read that is partial or
 * failed is never drawn as an empty list: it names what did not answer.
 */
export function HomeSystem() {
  const t = useT();
  const query = useHomeDeals();
  const issues = query.data?.system.issues ?? [];
  const view = useSectionView(query.data?.system.state, issues.length, {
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
        {groupIssues(issues).map((group) => (
          <IssueRow
            key={group.key}
            issue={group.issue}
            occurrences={group.occurrences}
          />
        ))}
      </SurfaceState>
    </div>
  );
}
