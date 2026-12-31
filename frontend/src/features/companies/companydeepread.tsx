// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The company's website read: the verb that starts it, the sentence that says
// how the last one ended, and the notice for whatever that sentence leaves out.

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useMemo, useRef } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Badge, Button } from "../../design-system/atoms";
import {
  ModelWorkError,
  useConnectAiGate,
} from "../../design-system/connectai";
import { OffsiteLink } from "../../design-system/offsitelink";
import { AutonomyDot } from "../../design-system/trust";
import {
  formatDateAbbrev,
  formatDateTimeAbbrev,
  formatNumber,
} from "../../format/format";
import { webUrl } from "../../format/weburl";
import { useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { deferralDetail } from "../../lib/deferral-detail";
import { throwProblem } from "../../lib/problem";
import { navigate } from "../../lib/router";
import { watchStartedAiRun } from "../../lib/startedairuns";
import { factsKey } from "./companyfacts.query";
import "../../components/company360.css";
import "./companydeepread.css";
import { labelFor } from "../../lib/labelfor";
import {
  type ConfiguredStopReason,
  stopIsConfigured,
} from "../../lib/sitereadkind";
import { useViewerZone } from "../../lib/viewerzone";
import { SiteReadFailure } from "./companydeepread.failure";

type SiteReadReport = components["schemas"]["SiteReadReport"];

const SITE_READ_STATUS_LABELS: Record<SiteReadReport["status"], MessageKey> = {
  queued: "deepread.statusQueued",
  deferred: "deepread.statusDeferred",
  running: "deepread.statusRunning",
  done: "deepread.statusDone",
  partial: "deepread.statusPartial",
  cancelled: "deepread.statusCancelled",
  failed: "deepread.statusFailed",
};

// How far a read has got, as the two stages the engine actually reports.
//
// TWO, not the four a reader might imagine — the server's `phase` says
// `crawling` or `extracting` and nothing finer, and a ladder with invented
// rungs would be a progress bar that moves on its own schedule. Two honest
// stages tell a reader more than four made-up ones.
export type ScanState = "done" | "running" | "queued";

const SCAN_STAGES = ["crawling", "extracting"] as const;

type ScanStage = (typeof SCAN_STAGES)[number];

const SCAN_STAGE_LABELS: Record<ScanStage, MessageKey> = {
  crawling: "deepread.stage.crawling",
  extracting: "deepread.stage.extracting",
};

/**
 * Where each stage stands, read off the report rather than timed.
 *
 * A read that has not started has both stages waiting; one in `extracting` has
 * finished crawling by definition, which is the only inference here and it is
 * the engine's own ordering rather than a guess about elapsed time.
 */
export function scanStates(
  report: SiteReadReport,
): Record<ScanStage, ScanState> {
  if (report.status === "queued" || report.status === "deferred") {
    return { crawling: "queued", extracting: "queued" };
  }
  // `phase` is null the moment a read goes terminal, so a running read with no
  // phase is one whose first stage is under way and has not said so yet.
  return report.phase === "extracting"
    ? { crawling: "done", extracting: "running" }
    : { crawling: "running", extracting: "queued" };
}

function ScanSteps({ report }: Readonly<{ report: SiteReadReport }>) {
  const t = useT();
  const states = scanStates(report);
  return (
    <ol className="deepread-steps">
      {SCAN_STAGES.map((stage) => (
        <li key={stage} className={`deepread-step t-sub is-${states[stage]}`}>
          <span className="deepread-step-mark" aria-hidden="true" />
          {t(labelFor(SCAN_STAGE_LABELS, stage))}
          {/* The state in words as well as in the mark: three tinted circles
              are three tinted circles to a reader who cannot tell them
              apart. */}
          <span className="t-caption">
            {t(`deepread.step.${states[stage]}`)}
          </span>
        </li>
      ))}
    </ol>
  );
}

type SiteReadStopReason = NonNullable<SiteReadReport["stopped_reason"]>;

/**
 * What a read that spent one of its own ceilings is CALLED.
 *
 * Exhaustive over `ConfiguredStopReason`, so adding a ceiling to that list in
 * sitereadkind.ts fails the build here until this names it. One line per
 * ceiling: a crawl stopped by the byte cap did not reach a page limit, and the
 * point of naming a configured stop is that the name is right about which
 * budget ran out.
 */
const SITE_READ_CAPPED_LABELS: Record<ConfiguredStopReason, MessageKey> = {
  page_cap: "deepread.statusPageCapped",
  byte_cap: "deepread.statusByteCapped",
  deadline: "deepread.statusTimeCapped",
};

/**
 * Why a read was interrupted, for the warning badge. A configured ceiling is
 * named by the status instead.
 */
const SITE_READ_STOP_LABELS: Record<
  Exclude<SiteReadStopReason, ConfiguredStopReason>,
  MessageKey
> = {
  budget: "deepread.stopBudget",
};

/**
 * What to call a read's outcome.
 *
 * The wire says `partial` for every bounded read, which lumps two different
 * events under one word: a crawl that spent its configured page or byte budget,
 * and one that lost its model budget or its wall clock. The first is a complete
 * run of the size an operator asked for, so it is named for what it did rather
 * than for what it stopped short of.
 */
function statusLabelOf(report: SiteReadReport): MessageKey {
  if (report.status === "deferred") {
    if (report.deferral_reason === "provider")
      return "deepread.statusProviderWait";
    if (report.deferral_reason === "budget") return "deepread.statusBudgetWait";
  }

  if (report.status !== "partial" || !report.stopped_reason) {
    return labelFor(SITE_READ_STATUS_LABELS, report.status);
  }
  return stopIsConfigured(report.stopped_reason)
    ? labelFor(SITE_READ_CAPPED_LABELS, report.stopped_reason)
    : SITE_READ_STATUS_LABELS[report.status];
}

function SiteReadDeferral({ report }: Readonly<{ report: SiteReadReport }>) {
  const readerZone = useViewerZone();
  const t = useT();
  const { locale } = useLocale();
  if (report.status !== "deferred") {
    return null;
  }
  return (
    <p className="t-caption companydeepread-note">
      {deferralDetail(t, report)}
      {report.next_attempt_at && (
        <>
          {" "}
          {t("deepread.resumesAt", {
            when: formatDateTimeAbbrev(
              report.next_attempt_at,
              locale,
              readerZone,
            ),
          })}
        </>
      )}
    </p>
  );
}

/** The company's latest website read, or null for none. Polls while it runs. */
export function useLatestSiteRead(companyId: string) {
  return useQuery({
    queryKey: latestReadKey(companyId),
    queryFn: async () => {
      const { data, error, response } = await api.GET(
        "/companies/{id}/site-reads/latest",
        { params: { path: { id: companyId } } },
      );
      if (response.status === 204) {
        return null;
      }
      if (error) {
        throwProblem(error);
      }
      return data && isReport(data) ? data : null;
    },
    refetchInterval: (query) => {
      const status = query.state.data?.status;
      if (status === "queued" || status === "running") {
        return 3000;
      }
      return status === "deferred" ? 60_000 : false;
    },
  });
}

// A server of another version may answer in another shape: no read is known then.
function isReport(answer: Partial<SiteReadReport>): boolean {
  return (
    typeof answer.status === "string" &&
    typeof answer.created_at === "string" &&
    Array.isArray(answer.pages) &&
    Array.isArray(answer.proposal_ids)
  );
}

function latestReadKey(companyId: string) {
  return ["site-read-latest", companyId] as const;
}

function inFlight(report: SiteReadReport): boolean {
  return (
    report.status === "queued" ||
    report.status === "deferred" ||
    report.status === "running"
  );
}

/**
 * Reads the facts again once a read has ended, unless this visit asked for
 * them and its first answer about the read already said so.
 */
export function useFactsAfterSiteRead(
  companyId: string,
  report: SiteReadReport | null | undefined,
): void {
  const queryClient = useQueryClient();
  const opened = useMemo(() => {
    const facts = queryClient.getQueryState(factsKey(companyId));
    return {
      answers: facts?.dataUpdateCount ?? 0,
      asking: facts !== undefined && facts.fetchStatus !== "idle",
    };
  }, [companyId, queryClient]);
  const first = useRef<{ opened: typeof opened; ended?: string }>(null);
  const answered = report !== undefined;
  const ended = report && !inFlight(report) ? report.read_id : undefined;
  useEffect(() => {
    if (!answered) {
      return;
    }
    if (first.current?.opened !== opened) {
      first.current = { opened, ended };
    }
    if (!ended) {
      return;
    }
    const facts = queryClient.getQueryState(factsKey(companyId));
    const askedHere =
      !opened.asking &&
      facts !== undefined &&
      (facts.fetchStatus !== "idle" || facts.dataUpdateCount > opened.answers);
    if (first.current.ended !== ended || !askedHere) {
      queryClient.invalidateQueries({ queryKey: factsKey(companyId) });
    }
  }, [answered, ended, opened, companyId, queryClient]);
}

/** Which site the facts were read from, and how the last read ended. */
export function SiteReadAnswer({
  website,
  report,
}: Readonly<{
  website?: string | null;
  report: SiteReadReport | null;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const site = webUrl(report?.seed_url ?? website ?? "");
  if (!site) {
    return t("co.facts.noWebsite");
  }
  const date = report
    ? formatDateAbbrev(report.finished_at ?? report.created_at, locale, zone)
    : "";
  // `domain` stays in the sentence as its slot, so the link can take its place.
  const [before, after] = t(answerKey(report), { date }).split("{domain}");
  return (
    <>
      {before}
      <OffsiteLink href={site.href}>
        {site.host.replace(/^www\./, "")}
      </OffsiteLink>
      {after}
    </>
  );
}

function answerKey(report: SiteReadReport | null): MessageKey {
  switch (report?.status) {
    case undefined:
      return "co.facts.neverRead";
    case "queued":
    case "deferred":
      return "co.facts.readQueued";
    case "running":
      return "co.facts.reading";
    case "failed":
      return "co.facts.readFailed";
    case "cancelled":
      return "co.facts.readStopped";
    case "partial":
      return stopIsConfigured(report?.stopped_reason)
        ? "co.facts.readFrom"
        : "co.facts.readStopped";
    default:
      return "co.facts.readFrom";
  }
}

/** What the answer line leaves unsaid about a read. Often nothing. */
export function SiteReadNotice({
  report,
}: Readonly<{ report: SiteReadReport }>) {
  const plural = usePlural();
  const t = useT();
  const { locale } = useLocale();
  const proposals = inFlight(report) ? 0 : report.proposal_ids.length;
  if (!saysMore(report) && proposals === 0) {
    return null;
  }
  return (
    <div className="companydeepread-notice">
      {saysMore(report) && <ReadOutcome report={report} />}
      {proposals > 0 && (
        <p className="companydeepread-line">
          <AutonomyDot tier="confirm" />
          <span className="t-caption">
            {plural("deepread.proposals", proposals, {
              count: formatNumber(proposals, locale),
            })}
          </span>
          <Button
            variant="link"
            onClick={() => navigate({ screen: "worklist" })}
          >
            {t("enrich.toInbox")}
          </Button>
        </p>
      )}
    </div>
  );
}

function saysMore(report: SiteReadReport): boolean {
  return report.status !== "queued" && report.status !== "done";
}

function ReadOutcome({ report }: Readonly<{ report: SiteReadReport }>) {
  const plural = usePlural();
  const t = useT();
  const { locale } = useLocale();
  const pages = report.pages.length;
  if (report.status === "running") {
    return (
      <div className="companydeepread-line">
        <ScanSteps report={report} />
        {pages > 0 && (
          <span className="t-caption">
            {plural("deepread.pagesSoFar", pages, {
              count: formatNumber(pages, locale),
            })}
          </span>
        )}
      </div>
    );
  }
  if (report.status === "failed") {
    return <SiteReadFailure report={report} />;
  }
  // A ceiling the read was given is no fault, so it is no warning.
  const capped = stopIsConfigured(report.stopped_reason);
  const words =
    report.stopped_reason && !stopIsConfigured(report.stopped_reason)
      ? t("deepread.stoppedEarly", {
          reason: t(SITE_READ_STOP_LABELS[report.stopped_reason]),
        })
      : t(statusLabelOf(report));
  return (
    <div className="companydeepread-line">
      {capped ? (
        <span className="t-caption">{words}</span>
      ) : (
        <Badge job="status" tone="warning">
          {words}
        </Badge>
      )}
      <SiteReadDeferral report={report} />
    </div>
  );
}

/** Starts a read of the company's website, for a chapter's action or an empty state. */
export function SiteReadVerb({ companyId }: Readonly<{ companyId: string }>) {
  const t = useT();
  const gateId = useId();
  const latest = useLatestSiteRead(companyId);
  const aiGate = useConnectAiGate(gateId);
  const start = useStartSiteRead();
  return (
    <div className="companydeepread-verb">
      <Button
        variant="aiQuiet"
        pending={start.isPending}
        waiting={latest.data ? inFlight(latest.data) : false}
        busyLabel={t("deepread.starting")}
        reasonId={aiGate.reasonId}
        onClick={() => start.mutate({ companyId })}
      >
        {t(latest.data ? "deepread.ctaAgain" : "ob.gate.submit")}
      </Button>
      {aiGate.notice}
      <ModelWorkError error={start.error} />
    </div>
  );
}

function useStartSiteRead() {
  const t = useT();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({ companyId }: Readonly<{ companyId: string }>) => {
      const { data, error, response } = await api.POST(
        "/companies/{id}/deep-read",
        { params: { path: { id: companyId } } },
      );
      if (error) {
        // 501 means the server has no website reader, so the page's own words say so.
        throwProblem(
          response.status === 501
            ? { title: t("deepread.unavailable") }
            : error,
        );
      }
      return data;
    },
    onSuccess: async (_, { companyId }) => {
      // The occurrence reaches the rail through the outbox, after this answer.
      watchStartedAiRun(queryClient);
      await queryClient.invalidateQueries({
        queryKey: latestReadKey(companyId),
      });
    },
  });
}
