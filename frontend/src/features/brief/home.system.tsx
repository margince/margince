// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "../../design-system/applink";
import { SurfaceState } from "../../design-system/surfacestate";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT, type Words } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { groupIssues, type HomeDeals, useHomeDeals } from "../../lib/homedeals";
import { labelFor, valueFor } from "../../lib/labelfor";
import { useSectionView } from "./home.currency";
import { HomeRow } from "./home.row";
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

/** What each Fix screen lets the reader do, as the verb that opens it. */
const FIX_VERB: Record<Issue["fix"]["screen"], MessageKey> = {
  capture_settings: "home.system.verb.capture_settings",
  booking_settings: "home.system.verb.booking_settings",
  ai_activity: "home.system.verb.ai_activity",
  automation: "home.system.verb.automation",
  messaging_accounts: "home.system.verb.messaging_accounts",
  system_health: "home.system.verb.system_health",
};

/** The verb on an issue's way to its fix, named for the screen it opens. */
export function fixVerb(issue: Issue, t: ReturnType<typeof useT>): string {
  return t(labelFor(FIX_VERB, issue.fix.screen));
}

/**
 * One line naming what went wrong, as Notices prints it: "50 AI tasks failed",
 * "Record summary failed 5 times", or a messaging account's own concern.
 */
export function issueSentence(
  issue: Issue,
  occurrences: number,
  { t, plural, locale }: Words,
): string {
  const count = formatNumber(occurrences, locale);
  const messaging = issue.messaging;
  const concern =
    messaging && valueFor(CONCERN_SENTENCE, messaging.concern, undefined);
  if (messaging && concern) {
    const provider = valueFor(PROVIDER_WORD, messaging.provider, undefined);
    const who = issue.title ?? (provider ? t(provider) : undefined);
    return who ? `${who}: ${t(concern)}` : t(concern);
  }
  if (!issue.title && issue.kind === "ai_work")
    return plural("home.notices.aiTasks", occurrences, { count });
  if (!issue.title && issue.kind === "automation")
    return plural("home.notices.automationRuns", occurrences, { count });
  return plural("home.notices.failed", occurrences, {
    cause: issueTitle(issue, t),
    count,
  });
}

/** The name a group of issues goes by: its own title, else the kind of issue. */
export function issueTitle(issue: Issue, t: ReturnType<typeof useT>): string {
  return issue.title ?? t(labelFor(KIND_WORD, issue.kind));
}

function IssueRow({
  issue,
  occurrences,
}: Readonly<{ issue: Issue; occurrences: number }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const fixHref = useSystemFixHref();
  const kind = t(labelFor(KIND_WORD, issue.kind));
  const title = issueTitle(issue, t);
  const verb = fixVerb(issue, t);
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
          aria-label={t("home.row.verbFor", { verb, title })}
        >
          {verb}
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
