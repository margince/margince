// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { RecordAccess, RecordAudience } from "../../components/recordaccess";
import { useViewOnlyShown, ViewOnly } from "../../components/viewonly";
import { Badge } from "../../design-system/atoms";
import { type Translator, useT } from "../../i18n";
import {
  partnerKindsLabel,
  partnerStageLabel,
} from "../../lib/partnerstages.queries";
import { CompanyDuplicatesEntry } from "./companyduplicates";

type Company = components["schemas"]["Company"];

/**
 * The pills under an account's name: whether it is archived, what it is to
 * the business and who may read it. The lifecycle is edited in the side rail. Archived
 * leads because it outranks the rest: among the verbs it read as one more
 * control, and a reader scanning the name missed it.
 */
export function CompanyMarks({ company }: Readonly<{ company: Company }>) {
  const t = useT();
  const viewOnly = useViewOnlyShown("company", company);
  return (
    <>
      {company.archived_at && (
        <Badge tone="warning">{t("record.archived")}</Badge>
      )}
      <CompanyRoleMarks company={company} />
      {!viewOnly && (
        <RecordAccess key={company.id} kind="company" record={company} />
      )}
      <CompanyDuplicatesEntry
        key={`pairs-${company.id}`}
        companyId={company.id}
      />
    </>
  );
}

// The head's pills, then View only with the sentence its refused verbs
// point at.
export function CompanyPulse({
  company,
  reasonId,
}: Readonly<{ company: Company; reasonId: string }>) {
  return (
    <>
      <CompanyMarks company={company} />
      <ViewOnly
        kind="company"
        record={company}
        name={company.display_name}
        reasonId={reasonId}
        visibility={<RecordAudience kind="company" record={company} />}
      />
    </>
  );
}

/**
 * The company list's partner mark: its kinds and stage when the reader may
 * read the programme, and the bare word when the list sent none.
 */
export function partnerMarkText(company: Company, t: Translator): string {
  const partner = company.partner;
  if (!partner) {
    return t("company.relType.partner");
  }
  return [
    t("company.relType.partner"),
    partnerKindsLabel(partner.partner_kinds, t),
    partnerStageLabel(partner, t),
  ]
    .filter((part) => part !== "")
    .join(" · ");
}

/**
 * What the company is to the business: a customer, a partner, or both on one
 * record. Customer reads the relationship type, not the lifecycle. A partner
 * that also buys from us stays a customer whatever stage it is in. A former
 * customer gets no Customer mark, so the head does not say the opposite of the
 * lifecycle the side rail shows. The partner's kinds and stage are the
 * details' key facts, so the mark is the bare word.
 */
export function CompanyRoleMarks({ company }: Readonly<{ company: Company }>) {
  const t = useT();
  const types = company.relationship_types ?? [];
  const isPartner = types.includes("partner") || company.partner !== undefined;
  const formerCustomer = company.status === "former_customer";
  return (
    <>
      {types.includes("customer") && !formerCustomer && (
        <Badge tone="success">{t("company.relType.customer")}</Badge>
      )}
      {isPartner && <Badge tone="accent">{t("company.relType.partner")}</Badge>}
    </>
  );
}
