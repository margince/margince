// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Globe, Mail, Phone } from "lucide-react";
import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import type { RailEdit } from "../../components/railfield";
import { useSectionEdit } from "../../components/sectionedit";
import {
  ContactLink,
  CopyEmail,
  EmailFace,
} from "../../design-system/contactlink";
import { OffsiteLink } from "../../design-system/offsitelink";
import type {
  DetailQuickAdd,
  DetailRow,
  DetailSection,
} from "../../design-system/recorddetails";
import { useT } from "../../i18n";
import { companyWebsite, displayHost } from "./companyheader";

type Company = components["schemas"]["Company"];

const REACH_KEYS = ["phone", "email", "domains"];

/**
 * The account's own number, address and site, one line each: the number
 * dials, the address writes and copies, the site opens. An editor gets a
 * quick add for each one missing.
 */
export function useReachSection(
  company: Company,
  edit: RailEdit,
): Readonly<{ section: DetailSection; element: ReactNode }> {
  const t = useT();
  const label = t("co.aside.reach");
  const change = useSectionEdit(edit, { label, keys: REACH_KEYS });
  const record = { entityType: "company", entityId: company.id } as const;
  const phone = company.phone?.trim();
  const email = company.email?.trim();
  const website = companyWebsite(company);
  const rows: DetailRow[] = [
    {
      key: "phone",
      term: t("create.phone"),
      icon: <Phone />,
      empty: !phone,
      value: phone && (
        <ContactLink kind="phone" value={phone} record={record} />
      ),
    },
    {
      key: "email",
      term: t("create.email"),
      icon: <Mail />,
      empty: !email,
      value: email && (
        <span className="contactlink-copyable">
          <ContactLink
            kind="email"
            value={email}
            record={record}
            readOnly={Boolean(company.archived_at)}
          >
            <EmailFace address={email} />
          </ContactLink>
          <CopyEmail address={email} />
        </span>
      ),
    },
    {
      key: "website",
      term: t("company.website"),
      icon: <Globe />,
      empty: !website,
      value: website && (
        <OffsiteLink href={website}>{displayHost(website)}</OffsiteLink>
      ),
    },
  ];
  const add = change.edit?.onEdit;
  const missing: readonly [boolean, string, string][] = [
    [!phone, "phone", t("field.addPhone")],
    [!email, "email", t("field.addEmail")],
    [!website, "website", t("field.addDomain")],
  ];
  const quickAdd: DetailQuickAdd[] = add
    ? missing
        .filter(([absent]) => absent)
        .map(([, key, addLabel]) => ({ key, label: addLabel, onAdd: add }))
    : [];
  return {
    section: {
      key: "reach",
      tier: "reach",
      label,
      rows,
      edit: change.edit,
      quickAdd,
    },
    element: change.element,
  };
}
