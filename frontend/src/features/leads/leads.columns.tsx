// The lead table's columns. The company has a column of its own rather than a
// caption behind the name: a queue of hundreds of leads is worked company by
// company, so the company has to be readable and sortable, and a long name in
// front of it can no longer push it off the row.

import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { ArchivedBadge } from "../../components/archivedbadge";
import type { CreateFieldOption } from "../../components/create.fields";
import { LeadDealReview } from "../../components/leaddealreview";
import { LeadArrival } from "../../components/leadinquiry";
import { LeadStatusBadge } from "../../components/leadstatusbadge";
import {
  createdColumn,
  lastActivityColumn,
  ownerColumn,
  tagsColumn,
} from "../../components/recordlist";
import { RowSignalView } from "../../components/rowsignal";
import { Badge } from "../../design-system/atoms";
import {
  AbsentCell,
  CellStrip,
  type ListColumn,
  ListName,
} from "../../design-system/listtable";
import { ReadOnlyValue } from "../../design-system/readonlyvalue";
import { StatusBadge } from "../../design-system/statusbadge";
import { leadStatusLabel } from "../../format/leadstatus";
import type { useLocale, useT } from "../../i18n";
import {
  leadAssessment,
  unconfirmedReplyScore,
} from "../../lib/leadassessment";
import { leadIdentityName } from "../../lib/leadname";
import { type LeadOrigin, originLabelFor } from "../../lib/leadorigins";
import { LeadCompanyName } from "./leadcompany";
import { LeadPartnerName } from "./leadpartner";
import { LeadScore, scoreFactorLabel } from "./leadpresentation";
import { leadSignal } from "./leadsignal";
import { archivedMark } from "./leadstanding";
import { isEngagementFactor, isFitFactor } from "./leadstandingparts";

type Lead = components["schemas"]["Lead"];
type Translate = ReturnType<typeof useT>;
type Locale = ReturnType<typeof useLocale>["locale"];

function scoreDimension(lead: Lead, t: Translate) {
  const factor = lead.score_reason;
  if (!factor || lead.score_override_reason) return undefined;
  if (isFitFactor(factor)) return t("lead.dims.fit");
  if (isEngagementFactor(factor)) return t("lead.dims.engagement");
  return undefined;
}

// A lead with no factor on record reads 0, as does one whose factors net to
// nothing. Only the second names a main factor, so only its 0 is a score.
function scoreUnfounded(lead: Lead): boolean {
  if (lead.score_override_reason) return false;
  return (
    Boolean(unconfirmedReplyScore(lead)) ||
    (lead.score === 0 && !lead.score_reason)
  );
}

// The score alone on its line; what it rests on is the tip on hover.
function leadScore(lead: Lead, t: Translate) {
  const reason =
    lead.score_override_reason ||
    (lead.score_reason
      ? scoreFactorLabel(lead.score_reason, t)
      : t("lead.scoreNoSignals"));
  const dimension = scoreDimension(lead, t);
  return (
    <ReadOnlyValue
      reason={dimension ? `${dimension} · ${reason}` : reason}
      tabStop={false}
    >
      <LeadScore score={lead.score} />
    </ReadOnlyValue>
  );
}

// A closed lead is no longer worked, so no assessment stands beside it.
function assessmentOf(lead: Lead, t: Translate) {
  return lead.archived_at ? undefined : leadAssessment(lead, t);
}

// The row's one fact. A bare last touch gives way to the reason the lead was
// assessed as it is, which says more about what to do next.
function signalFact(lead: Lead, t: Translate, zone: string): ReactNode {
  const now = Date.now();
  const signal = leadSignal(lead, now, zone);
  const assessment = assessmentOf(lead, t);
  const touchOnly =
    signal?.kind === "touched" && Boolean(lead.assessment_reason);
  if (assessment && (!signal || touchOnly)) {
    return (
      <span className="lt-signal-fact" title={assessment.driver}>
        {assessment.driver}
      </span>
    );
  }
  return signal ? (
    <RowSignalView signal={signal} now={now} zone={zone} />
  ) : null;
}

export function leadColumns(
  t: Translate,
  locale: Locale,
  recordZone: string,
  origins: readonly LeadOrigin[] | undefined,
  partners?: readonly CreateFieldOption[],
  owner: readonly ListColumn<Lead>[] = [ownerColumn<Lead>(t)],
): ListColumn<Lead>[] {
  return [
    {
      key: "name",
      header: t("contacts.name"),
      cell: (lead: Lead) => {
        const mark = archivedMark(lead);
        return (
          <span className="lead-list-identity">
            <ListName
              kind="lead"
              identity={lead.id}
              name={leadIdentityName(lead)}
              unnamed={t("lead.unnamed")}
            >
              {mark && <ArchivedBadge label={t(mark)} />}
            </ListName>
            <LeadArrival lead={lead} />
          </span>
        );
      },
      // `full_name` is in the server's lead sort vocabulary, so the header is
      // live and the attribute joins the sort menu — which is the only place an
      // alphabetical order is offered now that no view tab spells one.
      sort: "full_name",
      fixed: true,
    },
    {
      key: "company",
      header: t("create.companyName"),
      // The full name on hover: the table ellipsizes every cell alike. A linked
      // company's link names itself, so the typed name could only contradict it.
      cell: (lead: Lead) =>
        lead.company_id || lead.company_name?.trim() ? (
          <span
            title={
              lead.company_id ? undefined : (lead.company_name ?? undefined)
            }
          >
            <LeadCompanyName lead={lead} markWithheld />
          </span>
        ) : (
          // The wire drops a linked company the reader cannot open, so "Not
          // set" could deny a company that is there.
          <AbsentCell label={t("lead.company.noneVisible")} />
        ),
      sort: "company_name",
      // A linked company orders by its name, else by the typed one.
      sortValue: (lead: Lead) => lead.company_id ?? lead.company_name,
      holds: "company",
      phone: "caption",
      folded: (lead: Lead) => <LeadCompanyName lead={lead} asText />,
    },
    {
      key: "score",
      header: t("lead.potential"),
      cell: (lead: Lead) => (scoreUnfounded(lead) ? null : leadScore(lead, t)),
      sort: "score",
      // An unfounded score shows no figure, yet the server still orders by it.
      sortValue: (lead: Lead) => lead.score,
      numeric: true,
      holds: "score",
      phone: "end",
    },
    {
      key: "status",
      header: t("lead.status"),
      sort: "status",
      phone: "caption",
      cell: (lead: Lead) => (
        <LeadStatusBadge
          status={lead.status}
          archived={Boolean(lead.archived_at)}
          colleagueTest={Boolean(lead.colleague_test_at)}
        />
      ),
      // A badge would break the caption's line; a word reads like the facts beside it.
      folded: (lead: Lead) =>
        lead.colleague_test_at
          ? `${t(leadStatusLabel(lead.status))} · ${t("lead.colleagueTest")}`
          : t(leadStatusLabel(lead.status)),
    },
    {
      key: "assessment",
      header: t("lead.assessmentColumn"),
      phone: "caption",
      // Gives way first, before Created: Status beside it still says where the
      // lead stands, and the queue's other columns keep their place.
      narrowHidden: 0,
      cell: (lead: Lead) => {
        const assessment = assessmentOf(lead, t);
        return assessment ? (
          <StatusBadge
            kind={assessment.tone === "danger" ? "failure" : "neutral"}
            label={assessment.word}
          />
        ) : null;
      },
      folded: (lead: Lead) => assessmentOf(lead, t)?.word ?? null,
    },
    {
      key: "nextTask",
      header: t("list.signal"),
      holds: "signal",
      phone: "caption",
      sort: "next_task_due_at",
      sortLabel: t("lead.signalSort"),
      sortValue: (lead: Lead) => lead.next_task_due_at,
      cell: (lead: Lead) => {
        const fact = signalFact(lead, t, recordZone);
        const review = assessmentOf(lead, t) && lead.suggest_deal;
        return fact && review ? (
          <CellStrip>
            {fact}
            <LeadDealReview lead={lead} />
          </CellStrip>
        ) : (
          fact
        );
      },
      // A link inside a phone row's caption would be a second target in the row.
      folded: (lead: Lead) => signalFact(lead, t, recordZone),
    },
    // The shared column, now that this header can offer a sort.
    {
      ...lastActivityColumn<Lead>(t, locale, recordZone),
      initiallyHidden: true,
    },
    {
      key: "origin",
      header: t("lead.origin"),
      initiallyHidden: true,
      sort: "origin", // the catalog's label, which is what the cell prints
      sortValue: (lead: Lead) => lead.origin,
      cell: (lead: Lead) => (
        <span>{originLabelFor(lead, origins) ?? t("lead.originUnset")}</span>
      ),
    },
    ...partnerColumns(t, partners),
    ...owner,
    { ...tagsColumn<Lead>(t), initiallyHidden: true },
    createdColumn<Lead>(t, locale, recordZone),
  ];
}

// The referring partner, once the installation has one. A referral still
// waiting for a partner manager says so, because that is the queue they work.
function partnerColumns(
  t: Translate,
  partners: readonly CreateFieldOption[] | undefined,
): ListColumn<Lead>[] {
  if (!partners?.length) return [];
  return [
    {
      key: "partner",
      header: t("lead.partner"),
      initiallyHidden: true,
      cell: (lead: Lead) =>
        lead.partner_company_id ? (
          <CellStrip>
            <LeadPartnerName partners={partners} id={lead.partner_company_id} />
            {!lead.partner_accepted_at && (
              <Badge tone="warning">{t("lead.partnerAwaiting")}</Badge>
            )}
          </CellStrip>
        ) : (
          <span>{t("lead.partnerNone")}</span>
        ),
    },
  ];
}
