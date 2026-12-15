// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import type { components } from "../../api/schema";
import { ActionRow } from "../../design-system/actionrow";
import { Badge, Button } from "../../design-system/atoms";
import {
  CopyableText,
  useClipboardCopy,
} from "../../design-system/clipboardcopy";
import { Disclosure } from "../../design-system/disclosure";
import { type Fact, FactList } from "../../design-system/factlist";
import { Heading } from "../../design-system/heading";
import { Panel, PanelBody } from "../../design-system/panel";
import { formatDateTime, formatNumber } from "../../format/format";
import { type Translator, useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { healthScope, useHealthScope } from "../../lib/healthscope";
import { labelFor } from "../../lib/labelfor";
import { navigate } from "../../lib/router";
import { settingsHref } from "../../lib/settingsrouting";
import { healthSectionForSource } from "../../lib/systemhealthlinks";
import { useViewerZone } from "../../lib/viewerzone";
import { jobKindNameKey } from "./jobkinds";
import { MailReviewRequests } from "./mailreviewrequests";
import {
  footerDetails,
  healthCodes,
  healthMeasures,
  healthRecovery,
  healthResponsible,
  healthSourceLabels,
} from "./systemhealth.copy";
import { findingEffectKey, findingNextStepKey } from "./systemhealth.effect";
import { readHealthReport } from "./systemhealth.report";
import { healthTone } from "./systemhealthstatus";

type Finding = components["schemas"]["HealthFinding"];

// The settings part a finding's fix is on, when it is not System health itself.
const SETTINGS_DESTINATIONS: Partial<
  Readonly<
    Record<
      Finding["action"]["destination"],
      { route: ReturnType<typeof settingsHref>; label: MessageKey }
    >
  >
> = {
  models: { route: settingsHref("models"), label: "health.openModels" },
  connections: {
    route: settingsHref("connections"),
    label: "health.openConnections",
  },
  messaging_accounts: {
    route: settingsHref("integrations", "telegram"),
    label: "health.openMessagingAccounts",
  },
  regional: {
    route: settingsHref("company", "regional"),
    label: "health.openRegional",
  },
  legal_entities: {
    route: settingsHref("company", "entities"),
    label: "health.openLegalEntities",
  },
  company_profile: {
    route: settingsHref("company", "profile"),
    label: "health.openCompanyProfile",
  },
  disclosures: {
    route: settingsHref("jurisdiction"),
    label: "health.openDisclosures",
  },
};

export function FindingPanel({
  finding,
  related,
  detail = false,
  lead = false,
}: Readonly<{
  finding: Finding;
  related?: Finding[];
  detail?: boolean;
  lead?: boolean;
}>) {
  const t = useT();
  const findings = related ?? [finding];
  const leading =
    findings.find((entry) => healthTone(entry) === "danger") ?? finding;
  return (
    <Panel
      tone={
        lead
          ? healthTone(leading) === "danger"
            ? "danger"
            : "warning"
          : undefined
      }
      title={related ? t(groupTitleKey(finding)) : findingTitle(finding, t)}
      titleAction={<FindingStatus finding={leading} />}
    >
      {findings.map((entry, index) => (
        <PanelBody key={entry.id}>
          {related && (
            <ActionRow>
              <Heading as="h3" size="small">
                {findingTitle(entry, t)}
              </Heading>
              <FindingStatus finding={entry} />
            </ActionRow>
          )}
          <FindingScope finding={entry} />
          {!findings
            .slice(0, index)
            .some(
              (previous) =>
                findingEffectKey(previous) === findingEffectKey(entry),
            ) && <p>{t(findingEffectKey(entry))}</p>}
        </PanelBody>
      ))}
      <PanelBody className="health-next">
        {![
          "capture_uncertain",
          "capture_owner_review",
          "capture_thread_uncertain",
        ].includes(finding.code) && <p>{t(findingNextStepKey(finding))}</p>}
        <FindingActions finding={finding} detail={detail} grouped={!!related} />
        {detail ? (
          findings.map((entry) => (
            <div key={entry.id}>
              <FindingFacts finding={entry} />
              <FindingReport finding={entry} />
            </div>
          ))
        ) : (
          <Disclosure summary={t("health.evidenceDetails")}>
            {findings.map((entry) => (
              <div key={entry.id}>
                <FindingFacts finding={entry} />
                <FindingReport finding={entry} />
              </div>
            ))}
          </Disclosure>
        )}
      </PanelBody>
    </Panel>
  );
}

function FindingScope({ finding }: Readonly<{ finding: Finding }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  return (
    <>
      <p className="t-caption">
        {finding.count !== undefined && finding.unit
          ? plural(healthMeasures[finding.unit], finding.count, {
              count: formatNumber(finding.count, locale),
            })
          : t("health.scopeUnknown")}{" "}
        · {t(labelFor(healthResponsible, finding.responsible))}
      </p>
      {finding.footer_gap && (
        <FactList
          facts={footerFacts(finding.footer_gap, t, (n) =>
            formatNumber(n, locale),
          )}
        />
      )}
    </>
  );
}

function FindingStatus({ finding }: Readonly<{ finding: Finding }>) {
  const t = useT();
  const tone = healthTone(finding);
  return (
    <Badge tone={tone} variant="primary">
      {t(
        finding.code === "queue_unverified"
          ? "health.failedRunsReview"
          : tone === "danger"
            ? "health.needsFix"
            : "health.needsReview",
      )}
    </Badge>
  );
}

function FindingActions({
  finding,
  detail,
  grouped,
}: Readonly<{ finding: Finding; detail: boolean; grouped: boolean }>) {
  const t = useT();
  const client = useQueryClient();
  const destination = finding.action.destination;
  const params = new Map([
    ["section", healthSectionForSource(finding.source) ?? ""],
    ["finding", grouped ? "" : finding.id],
    ["state", finding.code === "queue_unverified" ? "discarded" : ""],
    [
      "kind",
      finding.job_kinds?.length === 1 ? (finding.job_kinds[0] ?? "") : "",
    ],
  ]);
  const go = () => {
    client.invalidateQueries({ queryKey: ["system-health"] });
    const elsewhere = SETTINGS_DESTINATIONS[destination];
    if (elsewhere) navigate(elsewhere.route);
    else
      navigate(
        {
          ...settingsHref("system-health"),
          id2:
            destination === "configuration" ? "configuration" : "diagnostics",
        },
        params,
      );
  };
  if (detail) return null;
  if (
    [
      "capture_uncertain",
      "capture_owner_review",
      "capture_thread_uncertain",
    ].includes(finding.code)
  ) {
    return (
      <ActionRow>
        <MailReviewRequests
          primary
          review={
            finding.code === "capture_thread_uncertain" ? "held" : "senders"
          }
        />
      </ActionRow>
    );
  }
  return (
    <ActionRow>
      <Button
        variant="primary"
        onClick={go}
        disabled={!finding.action.available}
      >
        {t(findingActionLabel(finding))}
      </Button>
    </ActionRow>
  );
}

function FindingReport({ finding }: Readonly<{ finding: Finding }>) {
  const t = useT();
  const client = useQueryClient();
  const scope = useHealthScope();
  const copy = useClipboardCopy(
    {
      key: JSON.stringify([scope, finding]),
      read: async () => {
        const report = await client.fetchQuery({
          queryKey: ["system-health-report", scope, finding],
          queryFn: ({ signal }) => readHealthReport(finding, signal),
          staleTime: 0,
        });
        if (healthScope(client.getQueryData(["me"])) !== scope)
          throw new Error("Reader changed");
        return report;
      },
    },
    {
      copy: t("health.copy"),
      copied: t("health.copied"),
      remedy: t("health.copyRemedy"),
      pending: t("health.loading"),
      failureTitle: t("health.reportCopyFailed"),
    },
  );
  return (
    <>
      <Button variant="link" pending={copy.pending} onClick={copy.copy}>
        {copy.label}
      </Button>
      {copy.notice}
      {copy.notice && copy.preparedText && (
        <CopyableText text={copy.preparedText} label={t("health.copy")} />
      )}
    </>
  );
}

function findingActionLabel(finding: Finding): MessageKey {
  const elsewhere = SETTINGS_DESTINATIONS[finding.action.destination];
  if (elsewhere) return elsewhere.label;
  if (finding.source === "jobs")
    return finding.code === "queue_unverified"
      ? "health.inspectRuns"
      : "health.inspectWork";
  if (finding.source === "capture") return "health.inspectMail";
  if (finding.source === "updates") return "health.inspectUpdates";
  return "health.inspect";
}

// Messaging accounts report through the capture source, yet they are no
// mailbox, so their group is named for the page that fixes them.
function groupTitleKey(finding: Finding): MessageKey {
  if (finding.action.destination === "messaging_accounts")
    return "settings.part.integrations.telegram";
  return healthSourceLabels[finding.source] ?? "health.unknown";
}

function findingTitle(finding: Finding, t: Translator) {
  const kindKey =
    finding.job_kinds?.length === 1
      ? jobKindNameKey(finding.job_kinds[0] ?? "")
      : undefined;
  if (finding.code === "queue_overdue" && kindKey)
    return t("health.jobDelayed", { kind: t(kindKey) });
  if (finding.footer_gap)
    return t("health.footerIncompleteFor", {
      entity:
        finding.footer_gap.legal_entity_name || t("health.footerDefaultEntity"),
    });
  return finding.code === "queue_unverified" && kindKey
    ? t("health.jobStopped", { kind: t(kindKey) })
    : t(healthCodes[finding.code] ?? "health.unknown");
}

function FindingFacts({ finding }: Readonly<{ finding: Finding }>) {
  const readerZone = useViewerZone();
  const t = useT();
  const { locale } = useLocale();
  const date = (at?: string) =>
    at ? formatDateTime(at, locale, readerZone) : t("health.unknown");
  const facts: Fact[] = [];
  if (finding.window_start && finding.window_end)
    facts.push({
      key: "window",
      term: t("health.window"),
      value: `${date(finding.window_start)} – ${date(finding.window_end)}`,
    });
  for (const [key, label, value] of [
    ["observed", "health.observed", finding.observed_at],
    ["first", "health.firstObserved", finding.first_observed_at],
    ["next", "health.nextAttempt", finding.next_attempt_at],
  ] satisfies [string, MessageKey, string | undefined][]) {
    if (value) facts.push({ key, term: t(label), value: date(value) });
  }
  if (healthRecovery[finding.recovery])
    facts.push({
      key: "recovery",
      term: t("health.recovery"),
      value: t(healthRecovery[finding.recovery] ?? "health.unknown"),
    });
  return <FactList facts={facts} />;
}

function footerFacts(
  gap: NonNullable<Finding["footer_gap"]>,
  t: Translator,
  count: (n: number) => string,
): Fact[] {
  return [
    {
      key: "footer-missing",
      term: t("health.footerMissing"),
      value: gap.missing
        .map((kind) => t(labelFor(footerDetails, kind)))
        .join(", "),
    },
    {
      key: "footer-user",
      term: t("health.footerHeldByUser"),
      value: count(gap.held_by_user),
    },
    {
      key: "footer-background",
      term: t("health.footerHeldInBackground"),
      value: count(gap.held_in_background),
    },
  ];
}
