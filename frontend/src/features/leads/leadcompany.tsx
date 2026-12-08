// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The company a lead names, drawn one way on the lead page, the lead table and
// the board. A linked company is a link. On the lead page alone, a domain or
// name the server matched to a company carries an offer to link it.

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { type ReactNode, useId, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { formatSizeBand } from "../../components/companylookups";
import { EntityRef, useEntityName } from "../../components/entityref";
import { Button } from "../../design-system/atoms";
import { ConfirmModal } from "../../design-system/confirmmodal";
import type {
  DetailRow,
  DetailSection,
} from "../../design-system/recorddetails";
import { foldForMatch } from "../../format/collate";
import { industryWords } from "../../format/industry";
import { jurisdictionName } from "../../format/jurisdiction";
import { useLocale, useT } from "../../i18n";
import { useCan, useCanWrite } from "../../lib/capability";
import { leadWriteKeys } from "../../lib/leadkeys";
import { problemMessageOf, unwrap } from "../../lib/problem";
import { leadIndustry } from "./leadindustry";

type Lead = components["schemas"]["Lead"];

// The offer to link the company the lead's domain or name matched, with the rule
// that matched it. Its dialog says what the link does, and that the contact
// waits for qualifying.
function LinkCompanyOffer({
  lead,
  match,
}: Readonly<{
  lead: Lead;
  match: components["schemas"]["LeadCompanyMatch"];
}>): ReactNode {
  const t = useT();
  const queryClient = useQueryClient();
  const [open, setOpen] = useState(false);
  const reasonId = useId();
  const link = useMutation({
    mutationKey: ["lead-link-company", lead.id],
    mutationFn: async (companyId: string) =>
      unwrap(
        await api.POST("/leads/{id}/link-company", {
          params: { path: { id: lead.id } },
          body: { company_id: companyId },
        }),
        t,
      ),
    onSuccess: () => {
      for (const key of leadWriteKeys(lead.id)) {
        queryClient.invalidateQueries({ queryKey: key });
      }
      setOpen(false);
    },
  });
  const close = () => {
    setOpen(false);
    link.reset();
  };
  // The typed name is drawn just above, so a match that IS that name is not
  // named a second time.
  const sameName =
    foldForMatch(match.name) === foldForMatch(lead.company_name?.trim() ?? "");
  return (
    <>
      <span className="lead-company-offer-line">
        <Button
          variant="link"
          align="start"
          className="btn-valuelabel lead-company-offer"
          aria-describedby={reasonId}
          onClick={() => setOpen(true)}
        >
          {sameName
            ? t("lead.company.linkConfirm")
            : t("lead.company.linkOffer", { name: match.name })}
        </Button>
        <span aria-hidden="true"> · </span>
        <span id={reasonId}>
          {match.matched_by === "domain"
            ? t("lead.company.matchedByDomain")
            : t("lead.company.matchedByName")}
        </span>
      </span>
      <ConfirmModal
        open={open}
        onClose={close}
        title={t("lead.company.linkTitle", { name: match.name })}
        confirmLabel={t("lead.company.linkConfirm")}
        onConfirm={() => link.mutate(match.id)}
        pending={link.isPending}
        error={link.isError ? problemMessageOf(link.error, t) : undefined}
      >
        <p className="t-body">
          {match.matched_by === "domain"
            ? t("lead.company.linkWhyDomain", { name: match.name })
            : t("lead.company.linkWhyName", { name: match.name })}{" "}
          {t("lead.company.linkOpens", { name: match.name })}
        </p>
        <p className="t-body">
          {t("lead.company.linkOnQualify", { name: match.name })}
        </p>
      </ConfirmModal>
    </>
  );
}

// The company a lead names, without the offer: what a list row or a board card
// draws. The link reads the company's own name, which a rename there may have
// moved away from what the lead typed. A company the reader may not see reads
// as if the lead were not linked, which is what the Company sort orders by.
// Without company read the name is not even asked for.
export function LeadCompanyName({
  lead,
  asText = false,
}: Readonly<{ lead: Lead; asText?: boolean }>): ReactNode {
  const companyId = useCan("company", "read") ? lead.company_id : null;
  const linked = useEntityName("company", companyId);
  if (companyId && !linked.absent) {
    return <EntityRef kind="company" id={companyId} asText={asText} />;
  }
  const name = lead.company_name?.trim();
  return name ? <span>{name}</span> : null;
}

// The name a figure prints for the lead's company. A linked company's own name
// comes from the cache entry its link reads, and the typed name stands in until then.
export function useLeadCompanyName(lead: Lead): string | null {
  return useLeadCompanyNameReading(lead).name;
}

// The same name, and whether it may still change. `settling` holds while a
// linked company's own name is still being read, including a refetch behind a
// cached "no name". A place that SAVES the name waits on it, because the typed
// name standing in may be the stale one. A read that failed has settled: the
// typed name is then the best there will be. A paused read has not: it resumes
// when the connection does, and nothing can be saved without one anyway.
export function useLeadCompanyNameReading(lead: Lead): {
  name: string | null;
  settling: boolean;
} {
  const linked = useEntityName("company", lead.company_id);
  return {
    name: linked.name ?? (lead.company_name?.trim() || null),
    settling:
      Boolean(lead.company_id) &&
      linked.name === null &&
      (linked.reading === "pending" || linked.fetching),
  };
}

// The match a reader may link: one who may not change the lead gets no offer.
function linkableMatch(lead: Lead, mayLink: boolean) {
  return !lead.company_id &&
    lead.company_match &&
    lead.writable &&
    !lead.archived_at &&
    mayLink
    ? lead.company_match
    : undefined;
}

// The offer alone, for the page head, which names the company on its own line.
export function LeadCompanyOffer({
  lead,
}: Readonly<{ lead: Lead }>): ReactNode {
  const match = linkableMatch(lead, useCanWrite("lead", "update"));
  return match ? <LinkCompanyOffer lead={lead} match={match} /> : null;
}

// The company a lead names. `nameShown` is for a place that draws the typed
// name itself, such as an editable field. It then adds only the offer.
export function LeadCompany({
  lead,
  nameShown = false,
}: Readonly<{ lead: Lead; nameShown?: boolean }>): ReactNode {
  const mayLink = useCanWrite("lead", "update");
  if (lead.company_id) {
    return nameShown ? null : <LeadCompanyName lead={lead} />;
  }
  const match = linkableMatch(lead, mayLink);
  const typed = Boolean(lead.company_name?.trim());
  const qualifiable =
    lead.writable &&
    !lead.archived_at &&
    mayLink &&
    lead.status !== "promoted" &&
    lead.status !== "disqualified";
  // A typed company with no record yet is by design: the qualify dialog can add
  // it. The details say so beside the typed name while the lead can still be
  // qualified; the compact header does not.
  const pending =
    typed && !lead.company_match && qualifiable ? <NoCompanyRecordYet /> : null;
  if (nameShown || !typed) {
    return match ? <LinkCompanyOffer lead={lead} match={match} /> : pending;
  }
  return (
    <>
      <LeadCompanyName lead={lead} />
      {match && <LinkCompanyOffer lead={lead} match={match} />}
    </>
  );
}

function NoCompanyRecordYet(): ReactNode {
  const t = useT();
  return (
    <span className="lead-company-guidance t-caption">
      {t("lead.company.addedOnQualify")}
    </span>
  );
}

// The facts are the company record's and never written through the lead, so
// the group is named for the company.
export function useLeadCompanyFactsSection(
  lead: Lead,
): DetailSection | undefined {
  const t = useT();
  const { locale } = useLocale();
  const name = useLeadCompanyName(lead);
  const facts = lead.company_facts;
  const rows: DetailRow[] = [];
  const industry = leadIndustry(lead);
  if (industry?.from === "company") {
    rows.push({
      key: "company_industry",
      term: t("create.industry"),
      value: industryWords(t, industry.code),
    });
  }
  if (facts?.country) {
    rows.push({
      key: "company_country",
      term: t("lead.details.companyCountry"),
      value: jurisdictionName(facts.country, locale),
    });
  }
  if (facts?.size_band) {
    rows.push({
      key: "company_size",
      term: t("lead.companySize"),
      value: formatSizeBand(t, facts.size_band),
    });
  }
  if (rows.length === 0) {
    return undefined;
  }
  return {
    key: "company",
    label: name
      ? t("lead.details.fromCompany", { name })
      : t("lead.details.fromCompanyRecord"),
    rows,
  };
}
