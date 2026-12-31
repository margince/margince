// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation } from "@tanstack/react-query";
import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { mapCompanyUpdate } from "../../components/companyform";
import type { RailEdit } from "../../components/railfield";
import { useSectionEdit } from "../../components/sectionedit";
import { Button } from "../../design-system/atoms";
import { ContactLink } from "../../design-system/contactlink";
import { ErrorLine } from "../../design-system/errorline";
import { Globe, Mail, Phone } from "../../design-system/icons";
import { OffsiteLink } from "../../design-system/offsitelink";
import { ReachEmail } from "../../design-system/reachemail";
import type {
  DetailQuickAdd,
  DetailRow,
  DetailSection,
} from "../../design-system/recorddetails";
import { useT } from "../../i18n";
import { bestFact } from "../../lib/bestfact";
import { useCompanyFacts } from "./companyfacts.query";
import { useCompanyFieldSave } from "./companyrailedit";
import { companyWebsite, displayHost } from "./companywebsite";
import "./companyrailreach.css";

type Company = components["schemas"]["Company"];
type CompanyFact = components["schemas"]["CompanyFact"];
type SiteOffer = Readonly<{ key: "phone" | "email"; fact: CompanyFact }>;

const REACH_KEYS = ["phone", "email", "domains"];

/**
 * The account's own number, address and site, one line each: the number
 * dials, the address writes and copies, the site opens. An editor gets a
 * quick add for each one missing, and the value read for it where one is held.
 */
export function useReachSection(
  company: Company,
  edit: RailEdit,
): Readonly<{ section: DetailSection; element: ReactNode }> {
  const t = useT();
  const label = t("record.reach.label");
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
        <ReachEmail
          address={email}
          record={record}
          readOnly={Boolean(company.archived_at)}
        />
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
  const offers = useSiteOffers(company, edit.canEdit);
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
      children: offers.length > 0 && (
        <SiteOffers key={company.id} company={company} offers={offers} />
      ),
      empty: t("record.reach.empty"),
    },
    element: change.element,
  };
}

// What the account's facts hold for a field the company row leaves empty.
function useSiteOffers(company: Company, canEdit: boolean): SiteOffer[] {
  const wanted = (
    [
      ["phone", "phone", company.phone],
      ["email", "contact_email", company.email],
    ] as const
  ).filter(([, , held]) => !held?.trim());
  const open = canEdit && !company.archived_at && wanted.length > 0;
  const facts = useCompanyFacts(company.id, { enabled: open });
  if (!open) {
    return [];
  }
  return wanted.flatMap(([key, field]) => {
    const fact = bestFact(facts.data ?? [], field);
    return fact ? [{ key, fact }] : [];
  });
}

type Press<Write> = Readonly<{
  write: Write;
  key: SiteOffer["key"];
  value: string;
  section: HTMLElement | null;
}>;

// The pressed button is gone once the value is written. A reader who has moved
// on keeps their place.
function keepFocus(section: HTMLElement | null) {
  const at = document.activeElement;
  if (at === document.body || section?.contains(at)) {
    section?.querySelector<HTMLElement>(".recorddetails-edit")?.focus();
  }
}

function SiteOffers({
  company,
  offers,
}: Readonly<{ company: Company; offers: readonly SiteOffer[] }>) {
  const t = useT();
  const save = useCompanyFieldSave(company);
  const use = useMutation({
    // `write` travels with the press, so it is pinned to the row on screen.
    mutationFn: ({ write, key, value }: Press<typeof save>) =>
      write(mapCompanyUpdate({ [key]: value }, {})),
    // Not on `mutate`: that callback is dropped once the used offers unmount.
    onSuccess: (_, { section }) => keepFocus(section),
  });
  return (
    <div className="co-reachoffers">
      {offers.every(({ fact }) => fact.source === "site_read") && (
        <span className="co-reachoffers-source t-caption">
          {t("co.reach.fromSite")}
        </span>
      )}
      {offers.map(({ key, fact }) => (
        <Button
          key={key}
          variant="link"
          align="start"
          className="btn-valuelabel"
          pending={use.isPending && use.variables.key === key}
          busyLabel={t("evidence.saving")}
          waiting={use.isPending}
          onClick={(event) =>
            use.mutate({
              write: save,
              key,
              value: fact.value.trim(),
              section: event.currentTarget.closest("section"),
            })
          }
        >
          {t("co.reach.useValue", { value: fact.value.trim() })}
        </Button>
      ))}
      <ErrorLine error={use.error} />
    </div>
  );
}
