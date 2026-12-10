// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { EntityRef } from "../../components/entityref";
import { AppLink } from "../../design-system/applink";
import { formatNumber } from "../../format/format";
import { industryWords } from "../../format/industry";
import { useLocale, usePlural, useT } from "../../i18n";
import { routeHash } from "../../lib/router";
import "./companyheaderfacts.css";

// The lines under the account's name.

type Company360 = components["schemas"]["Company360"];
type Company = components["schemas"]["Company"];

// What the account is and where, as the parts of the head's one line under
// the name. A company with neither draws no line.
export function CompanyHeadFacts({
  company,
}: Readonly<{ company: Company }>): ReactNode {
  const t = useT();
  const city = company.address?.city?.trim();
  return (
    <>
      {company.industry && <span>{industryWords(t, company.industry)}</span>}
      {city && <span>{city}</span>}
    </>
  );
}

// The quiet line under the account's pills: the best way in. Without one
// nothing is drawn, so the head never holds an empty line.
export function CompanyHeadLines({
  view,
  loading,
}: Readonly<{
  // The 360 the page already holds; its strength names the way in.
  view?: Company360;
  loading?: boolean;
}>): ReactNode {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const wayIn = loading ? undefined : view?.strength;
  // The 360 already carries the way-in contact's name, so the line reads it
  // from there; the reference only resolves a contact the page did not list.
  const named = view?.contacts?.data.find(
    (row) => row.contact_id === wayIn?.contributor_contact_id,
  );
  return (
    <>
      {wayIn?.contributor_contact_id && (
        <span className="co-headline-way">
          {t("co.pulse.strongestLead")}{" "}
          {/* No space before the tail: it opens with its own comma. */}
          {named ? (
            <AppLink
              className="entity-link"
              href={routeHash({ screen: "contacts", id: named.contact_id })}
            >
              {named.full_name}
            </AppLink>
          ) : (
            <EntityRef kind="contact" id={wayIn.contributor_contact_id} />
          )}
          {plural("co.pulse.strengthTail", wayIn.contact_count, {
            count: formatNumber(wayIn.contact_count, locale),
          })}
        </span>
      )}
    </>
  );
}
