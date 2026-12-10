// The lead table's columns. The company has a column of its own rather than a
// caption behind the name: a queue of hundreds of leads is worked company by
// company, so the company has to be readable and sortable, and a long name in
// front of it can no longer push it off the row.
import type { components } from "../../api/schema";
import type { CreateFieldOption } from "../../components/create.fields";
import { LeadStatusBadge } from "../../components/leadstatusbadge";
import {
  createdColumn,
  lastActivityColumn,
  ownerColumn,
  tagsColumn,
} from "../../components/recordlist";
import { Avatar, Badge } from "../../design-system/atoms";
import { CellStrip, type ListColumn } from "../../design-system/listtable";
import { ReadOnlyValue } from "../../design-system/readonlyvalue";
import { StatusBadge } from "../../design-system/statusbadge";
import { taskDueOnDay } from "../../format/calendarday";
import { formatDateAbbrev, formatNumber } from "../../format/format";
import type { useLocale, useT } from "../../i18n";
import { leadIdentityName } from "../../lib/leadname";
import { type LeadOrigin, originLabelFor } from "../../lib/leadorigins";
import { LeadCompanyName } from "./leadcompany";
import { openTaskCountLabel } from "./leadopentasks";
import { LeadPartnerName } from "./leadpartner";
import { SlaBadge, scoreFactorLabel, scoreTone } from "./leadpresentation";
import { archivedMark } from "./leadstanding";

type Lead = components["schemas"]["Lead"];
type Translate = ReturnType<typeof useT>;
type Locale = ReturnType<typeof useLocale>["locale"];

export function leadColumns(
  t: Translate,
  locale: Locale,
  recordZone: string,
  origins: readonly LeadOrigin[] | undefined,
  partners?: readonly CreateFieldOption[],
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
            {mark && <StatusBadge kind="neutral" label={t(mark)} />}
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
      cell: (lead: Lead) => (
        <span
          title={lead.company_id ? undefined : (lead.company_name ?? undefined)}
        >
          <LeadCompanyName lead={lead} />
        </span>
      ),
      sort: "company_name",
      phone: "caption",
      folded: (lead: Lead) => <LeadCompanyName lead={lead} asText />,
    },
    {
      key: "score",
      header: t("lead.score"),
      cell: (lead: Lead) => (
        <ReadOnlyValue
          reason={
            lead.score_reason
              ? scoreFactorLabel(lead.score_reason, t)
              : t("lead.scoreNoSignals")
          }
          tabStop={false}
        >
          <Badge tone={scoreTone(lead.score)}>
            {formatNumber(lead.score, locale)}
          </Badge>
        </ReadOnlyValue>
      ),
      sort: "score",
      numeric: true,
      holds: "score",
    },
    {
      key: "status",
      header: t("lead.status"),
      sort: "status",
      phone: "end",
      cell: (lead: Lead) => (
        <span className="lead-status-cell">
          <LeadStatusBadge
            status={lead.status}
            archived={Boolean(lead.archived_at)}
          />
          <SlaBadge state={lead.sla_state} />
        </span>
      ),
    },
    {
      key: "nextTask",
      header: t("lead.nextTask"),
      sort: "next_task_due_at", // the deadline, not the title

      cell: (lead: Lead) => (
        <span>
          {lead.next_task_subject ?? t("lead.noNextTask")}
          {lead.open_task_count
            ? ` · ${openTaskCountLabel(locale, lead.open_task_count)}`
            : ""}
          {lead.next_task_due_at
            ? ` · ${formatDateAbbrev(nextTaskDueOn(lead, recordZone), locale, recordZone)}`
            : ""}
        </span>
      ),
      phone: "caption",
      folded: (lead: Lead) => lead.next_task_subject ?? null,
    },
    {
      key: "nextTaskDue",
      header: t("log.dueAt"),
      cell: (lead: Lead) =>
        lead.next_task_subject && lead.next_task_due_at
          ? formatDateAbbrev(
              nextTaskDueOn(lead, recordZone),
              locale,
              recordZone,
            )
          : null,
      phone: "caption",
      phoneOnly: true,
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
    { ...tagsColumn<Lead>(t), initiallyHidden: true },
    ownerColumn<Lead>(t),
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

/** The instant that reads as the lead's next task's due day in the record's zone. */
function nextTaskDueOn(lead: Lead, zone: string): string {
  return taskDueOnDay(
    lead.next_task_due_at ?? "",
    lead.next_task_due_has_time,
    lead.next_task_due_intent,
    zone,
  );
}
