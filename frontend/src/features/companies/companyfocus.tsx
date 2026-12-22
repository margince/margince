// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Plus } from "lucide-react";
import type { components } from "../../api/schema";
import {
  useHealthReason,
  usePaymentHealth,
} from "../../components/companylookups";
import {
  overdueReadingOf,
  useFinanceSummary,
} from "../../components/financesummary";
import { useJustInStep } from "../../components/latestinbound";
import { LogActivityAction } from "../../components/logactivity.action";
import { Button, EmptyState } from "../../design-system/atoms";
import {
  FocusCard,
  FocusCardSkeleton,
  type FocusStep,
  withDoors,
} from "../../design-system/focuscard";
import { Panel, PanelBody } from "../../design-system/panel";
import { useRecordTimeline } from "../../design-system/recordtimeline";
import { StandingCitations } from "../../design-system/standingcitations";
import { omitted } from "../../design-system/surfacestate";
import { useLocale, usePlural, useT } from "../../i18n";
import { useCanWrite } from "../../lib/capability";
import type { CompanyTab } from "../../lib/companytab";
import { useSourceOpener } from "../../lib/opensource";
import { saidEvidence } from "../../lib/standinglatest";
import { withStandingLine } from "../../lib/standingline";
import { useViewerZone } from "../../lib/viewerzone";
import { companyActivityVerdict } from "./companyactivity";
import { companyFocusSignals, companyFocusStatus } from "./companyfocusmap";
import {
  CompanyMeasures,
  CompanyTimeline,
  ratedDimensions,
} from "./companyhowitstands";
import { useCompanyNext } from "./companynextbar";
import { overdueWords } from "./companyoverdue";
import { DismissFailed } from "./companysetaside";
import { companyVerdict } from "./companystanding";

type Company360 = components["schemas"]["Company360"];

type FocusProps = Readonly<{
  view: Company360;
  onOpenTab: (tab: CompanyTab) => void;
  onOpenRecord?: (entityType: string, entityId: string) => void;
  onOpenTask?: (activityId: string) => void;
  onOpenTasks: () => void;
  onPrepareMeeting?: (activityId: string) => void;
  onDraftTo?: (contactId: string) => void;
  onLogActivity?: () => void;
  // The page's own message drawer, where a cited email opens.
  onOpenEmail?: (activityId: string) => void;
  // Why this reader takes no verb on the account, in place of every verb.
  statement?: string;
}>;

/**
 * The top of the account's Overview while its 360 is read. The card holds its
 * place and no word: a neutral status before the read lands would be a call
 * nobody made.
 */
export function CompanyFocus({
  view,
  loading,
  failed,
  ...props
}: Omit<FocusProps, "view"> &
  Readonly<{ view?: Company360; loading: boolean; failed: boolean }>) {
  const t = useT();
  if (loading) {
    return <FocusCardSkeleton />;
  }
  if (failed || !view) {
    return (
      <Panel>
        <PanelBody>
          <EmptyState>{t("state.unavailable")}</EmptyState>
        </PanelBody>
      </Panel>
    );
  }
  return <CompanyFocusCard view={view} {...props} />;
}

/**
 * The account's Focus card. The status is the worst rated dimension with its
 * reason, else the dormancy rung. The step is the moment's promise, else the
 * first open task, else what just came in or the overdue invoice. The evidence
 * is the newest thing said. The ratings open from the status line, and the
 * account's time runs across the card's foot.
 */
export function CompanyFocusCard({
  view,
  onOpenTab,
  onOpenEmail,
  statement,
  ...handlers
}: FocusProps) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const companyId = view.company.id;
  const finance = useFinanceSummary(companyId);
  const canAddTask = useCanWrite("activity", "create") && !statement;
  // The 360's page seeds the line; a wider zoom pages older rows from the list.
  const history = useRecordTimeline("company", companyId, {
    firstPage: view.activities,
    enabled: Boolean(view.activities),
  });
  const next = useCompanyNext({
    view,
    onOpenMeetings: () => onOpenTab("meetings"),
    ...handlers,
  });
  const inbound = useJustInStep(next.about);
  const overdue = overdueReadingOf(finance.data);
  const { focus, line, dimensions, withheld } = useCompanyStanding(
    view,
    history.activities,
    onOpenEmail,
  );
  const invoice = overdue && {
    ...overdueWords(overdue, { t, plural, locale, zone }),
    onOpen: () => onOpenTab("finance"),
  };
  return (
    <>
      <FocusCard
        status={focus.status}
        modelSources={
          line.sources?.by === "model" ? line.sources.count : undefined
        }
        receipts={
          line.citations && <StandingCitations citations={line.citations} />
        }
        receiptIds={line.citations?.map((citation) => citation.id)}
        steps={[
          ...next.steps,
          inbound,
          invoice && invoiceStep(invoice, t),
        ].filter((step): step is FocusStep => Boolean(step))}
        statement={statement}
        // A task on the account, which its next step then reads.
        add={
          canAddTask ? (
            <LogActivityAction
              entityType="company"
              entityId={companyId}
              askedKind="task"
              triggerIcon={<Plus aria-hidden />}
            />
          ) : undefined
        }
        more={next.more}
        evidence={saidEvidence(
          history.activities,
          view,
          { t, locale, zone },
          () => onOpenTab("timeline"),
        )}
        signals={withDoors(
          companyFocusSignals(
            view,
            { read: finance, overdue },
            { t, locale, zone },
          ),
          {
            pipeline: { onOpen: () => onOpenTab("deals") },
            lastContact: { onOpen: () => onOpenTab("timeline") },
            revenue: { onOpen: () => onOpenTab("finance") },
            engaged: { onOpen: () => onOpenTab("contacts") },
          },
        )}
        driving={focus.driving}
        measures={
          <CompanyMeasures
            view={view}
            dimensions={dimensions}
            withheld={withheld}
          />
        }
        timeline={
          <CompanyTimeline
            view={view}
            history={history}
            gapTone={
              focus.driving === "lastContact" ? focus.status.tone : undefined
            }
            onOpenTab={onOpenTab}
          />
        }
      />
      {next.failure && <DismissFailed failure={next.failure} />}
    </>
  );
}

// The account's call, as the status line and its Breakdown read it. It is the
// worst rated dimension with its reason, else the dormancy rung. A model's line
// takes the reason's place where one was written.
function useCompanyStanding(
  view: Company360,
  rows: Parameters<typeof saidEvidence>[0],
  onOpenEmail?: (activityId: string) => void,
) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const payment = usePaymentHealth(view.company.id);
  const healthReason = useHealthReason();
  const openSource = useSourceOpener(onOpenEmail);
  const dimensions = ratedDimensions({
    view,
    payment,
    healthReason,
    plural,
    locale,
  });
  const withheld = omitted(view, "health");
  const verdict = companyVerdict({
    dimensions,
    withheld,
    unrated: companyActivityVerdict(view, { t, locale, zone }),
  });
  const line = withStandingLine(
    { sentence: verdict.sentence },
    view.standing_line,
    { rows, t, locale, zone, open: openSource },
  );
  return {
    focus: companyFocusStatus(
      verdict,
      line.verdict.sentence,
      line.writtenBy,
      t,
    ),
    line,
    dimensions,
    withheld,
  };
}

// Money overdue is a step of its own. The band that says it on every other
// tab gives its place on the Overview to this one.
function invoiceStep(
  invoice: ReturnType<typeof overdueWords> & Readonly<{ onOpen: () => void }>,
  t: ReturnType<typeof useT>,
): FocusStep {
  return {
    key: "invoice",
    kind: "invoice",
    title: invoice.title,
    writtenBy: "deterministic",
    sub: invoice.lines.join(" ") || undefined,
    open: (
      <Button variant="ghost" onClick={invoice.onOpen}>
        {t("co.focus.openFinance")}
      </Button>
    ),
  };
}
