// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { AppLink } from "../design-system/applink";
import { Avatar, Badge } from "../design-system/atoms";
import { type PeekContent, usePeek } from "../design-system/peek";
import { LIFECYCLE_LABELS } from "../format/companylifecycle";
import { industryWords } from "../format/industry";
import { useT } from "../i18n";
import { labelFor } from "../lib/labelfor";
import { routeHash } from "../lib/router";
import { useEmployerSummary } from "./contactemployersummary";
import { EntityRef } from "./entityref";

/**
 * The company a record belongs to, as the link in the record's head. A pointer
 * resting on it or keyboard focus opens a card with its logo, its lifecycle and
 * what it does, so the details under the head need no company card.
 */
export function CompanyPeekLink({
  companyId,
}: Readonly<{ companyId: string }>) {
  const t = useT();
  const company = useEmployerSummary(companyId).data;
  const name = company?.display_name;
  const href = routeHash({ screen: "companies", id: companyId });
  const stage =
    company?.status && company.status !== "unknown"
      ? t(labelFor(LIFECYCLE_LABELS, company.status))
      : undefined;
  const facts = [
    company?.industry ? industryWords(t, company.industry) : undefined,
    company?.address?.city,
  ].filter((part): part is string => Boolean(part));
  const content: PeekContent | undefined = name
    ? {
        head: name,
        headHidden: true,
        items: [
          {
            key: companyId,
            lead: (
              <Avatar
                name={name}
                identity={companyId}
                kind="company"
                src={company?.logo_url}
              />
            ),
            title: name,
            href,
            sub: facts.length > 0 ? facts.join(" · ") : undefined,
            right: company?.archived_at ? (
              <Badge job="status" tone="warning">
                {t("record.archived")}
              </Badge>
            ) : (
              stage && (
                <Badge job="status" wrap>
                  {stage}
                </Badge>
              )
            ),
          },
        ],
      }
    : undefined;
  const peek = usePeek<HTMLSpanElement>({ content });
  if (!name) {
    return <EntityRef kind="company" id={companyId} />;
  }
  return (
    <span ref={peek.ref} {...peek.props}>
      <AppLink className="entity-link" href={href}>
        {name}
      </AppLink>
      {peek.panel}
    </span>
  );
}
