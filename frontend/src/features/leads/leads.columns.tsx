// The lead table's columns. The company has a column of its own rather than a
// caption behind the name: a queue of hundreds of leads is worked company by
// company, so the company has to be readable and sortable, and a long name in
// front of it can no longer push it off the row.
import type { components } from "../../api/schema";
import { ArchivedBadge } from "../../components/archivedbadge";
import type { CreateFieldOption } from "../../components/create.fields";
import { LeadDealReview } from "../../components/leaddealreview";
import { LeadStatusBadge } from "../../components/leadstatusbadge";
import {
  createdColumn,
  lastActivityColumn,
  ownerColumn,
  tagsColumn,
} from "../../components/recordlist";
import { RowSignalView } from "../../components/rowsignal";
import { Avatar, Badge } from "../../design-system/atoms";
import { CellStack } from "../../design-system/cellstack";
import {
  AbsentCell,
  CellGloss,
  CellStrip,
  type ListColumn,
} from "../../design-system/listtable";
import { ReadOnlyValue } from "../../design-system/readonlyvalue";
import { StatusBadge } from "../../design-system/statusbadge";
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
        const shown = leadIdentityName(lead);
        return (
          <span className="avatar-row">
            {/* Not the fallback words: they would draw letters for a lead with no name. */}
            <Avatar identity={lead.id} name={shown} kind="lead" />
            <strong>{shown || t("lead.unnamed")}</strong>
            {mark && <ArchivedBadge label={t(mark)} />}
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
      holds: "company",
      phone: "caption",
      folded: (lead: Lead) => <LeadCompanyName lead={lead} asText />,
    },
    {
      key: "score",
      header: t("lead.score"),
      cell: (lead: Lead) => {
        const dimension = scoreDimension(lead, t);
        return unconfirmedReplyScore(lead) && !lead.score_override_reason ? (
          <AbsentCell />
        ) : (
          <CellStack>
            <ReadOnlyValue
              reason={
                lead.score_override_reason ||
                (lead.score_reason
                  ? scoreFactorLabel(lead.score_reason, t)
                  : t("lead.scoreNoSignals"))
              }
              tabStop={false}
            >
              <LeadScore score={lead.score} />
            </ReadOnlyValue>
            {dimension && <CellGloss title={dimension}>{dimension}</CellGloss>}
          </CellStack>
        );
      },
      sort: "score",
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
        />
      ),
    },
    {
      key: "nextTask",
      header: t("list.signal"),
      holds: "signal",
      phone: "caption",
      sort: "next_task_due_at",
      sortLabel: t("lead.signalSort"),
      cell: (lead: Lead) => {
        const now = Date.now();
        const signal = leadSignal(lead, now, recordZone);
        const fact = signal && (
          <RowSignalView signal={signal} now={now} zone={recordZone} />
        );
        const assessment = !lead.archived_at && leadAssessment(lead, t);
        if (!assessment) return fact ?? <AbsentCell />;
        return (
          <CellStack>
            <StatusBadge
              kind={assessment.tone === "danger" ? "failure" : "neutral"}
              label={assessment.word}
            />
            {fact && (signal?.kind !== "touched" || !lead.assessment_reason) ? (
              fact
            ) : (
              <CellGloss title={assessment.driver}>
                {assessment.driver}
              </CellGloss>
            )}
            {lead.suggest_deal && <LeadDealReview lead={lead} />}
          </CellStack>
        );
      },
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
