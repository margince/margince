// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { EntityRef } from "../../components/entityref";
import { AppLink } from "../../design-system/applink";
import { RecordDetails } from "../../design-system/recorddetails";
import { useT } from "../../i18n";
import { leadIdentityName } from "../../lib/leadname";
import { routeHash } from "../../lib/router";

type Company360 = components["schemas"]["Company360"];

/** The leads linked to the account, drawn only once there is one. */
export function CompanyLeads({
  companyId,
  view,
  loading,
}: Readonly<{ companyId: string; view?: Company360; loading: boolean }>) {
  const t = useT();
  const leads = view?.leads;
  if (loading || !leads || leads.data.length === 0) {
    return null;
  }
  const href = `${routeHash({ screen: "leads" })}?${new URLSearchParams({ company_id: companyId }).toString()}`;
  const children = (
    <>
      <ul>
        {leads.data.map((lead) => (
          <li key={lead.id}>
            <EntityRef
              kind="lead"
              id={lead.id}
              name={leadIdentityName(lead)}
              archived={Boolean(lead.archived_at)}
            />
          </li>
        ))}
      </ul>
      <AppLink href={href}>
        {t(leads.page.has_more ? "co.leads.more" : "co.leads.list")}
      </AppLink>
    </>
  );
  return (
    <RecordDetails
      sections={[{ key: "leads", label: t("co.leads.title"), children }]}
    />
  );
}
