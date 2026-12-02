// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { AddressCountryMismatchBadge } from "../../components/addresscountrymismatch";
import { OwnerName } from "../../components/entityref";
import type { RailEdit } from "../../components/railfield";
import { useSectionEdit } from "../../components/sectionedit";
import { useTagsFlow, useTagsRow } from "../../components/tagsflow";
import { Popover } from "../../design-system/popover";
import { provenanceLabel } from "../../design-system/provenance";
import { provenanceOf, withCreator } from "../../design-system/provenanceof";
import type {
  DetailRow,
  DetailSection,
} from "../../design-system/recorddetails";
import { countryBeyondCity, postalLines } from "../../format/address";
import { formatDateAbbrev } from "../../format/format";
import { displayNames } from "../../format/formatters";
import { type Locale, useLocale, useT } from "../../i18n";
import { ADDRESS_KEYS } from "../../lib/addresscolumns";
import { useMemberName } from "../../lib/membernames";
import { useViewerId } from "../../lib/session";
import { useViewerZone } from "../../lib/viewerzone";
import { useCompanyOwnerFlow } from "./companyheader";
import type { Edit } from "./companyrail";
import { SidecarMarks, useSidecarFieldFlow } from "./companyraildetails";
import { useCompanyProfileFields } from "./evidenceverdict";

type Company = components["schemas"]["Company"];

type DetailsSection = Readonly<{ section: DetailSection; element: ReactNode }>;

/** Who holds the account. An unowned one shows only to a reader who may claim it. */
export function usePeopleSection(
  company: Company,
  edit: RailEdit,
): DetailsSection {
  const t = useT();
  const label = t("record.details.people");
  const term = t("co.pulse.owner");
  const owner = useCompanyOwnerFlow(company);
  const named = useMemberName(company.owner_id).data;
  const unowned = t("co.pulse.unowned");
  const people = useSectionEdit(edit, {
    label,
    keys: ["owner"],
    flows: owner.open && {
      owner: { label: term, reading: owner.reading, open: owner.open },
    },
  });
  const rows: DetailRow[] = [
    {
      key: "owner",
      term,
      empty: !company.owner_id && !owner.open,
      // The face waits for a name; until then, or for an owner the roster
      // lacks, the reading says which.
      value: named ? (
        <OwnerName ownerId={company.owner_id} unowned={unowned} face />
      ) : (
        (company.owner_id && owner.reading) || unowned
      ),
    },
  ];
  return {
    section: {
      key: "people",
      tier: "people",
      label,
      rows,
      edit: people.edit,
    },
    element: (
      <>
        {people.element}
        {owner.element}
      </>
    ),
  };
}

// The account's reference data: how it reached Margince, its VAT number,
// where it sits and its tags. VAT and tags each have a flow of their own.
export function useMoreSection(
  company: Company,
  edit: RailEdit,
  gate: Edit,
): DetailsSection {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const label = t("record.details.more");
  const vatTerm = t("co.aside.vatId");
  const profile = useCompanyProfileFields(company.id);
  const vat = useSidecarFieldFlow({
    companyId: company.id,
    anchor: company.is_anchor === true,
    fields: profile.data ?? [],
    fieldsLoaded: profile.isSuccess,
    field: "register_vat",
    label: vatTerm,
    canEdit: gate.canEdit,
  });
  const tags = useTagsFlow("company", company);
  const tagRows = useTagsRow("company", company);
  const stated = vat.current?.value;
  const more = useSectionEdit(edit, {
    label,
    keys: ["vat", ...ADDRESS_KEYS, ...(tagRows.length > 0 ? ["tags"] : [])],
    flows: {
      ...(vat.open && {
        vat: { label: vatTerm, reading: stated, open: vat.open },
      }),
      ...(tags.flow && { tags: tags.flow }),
    },
  });
  const rows: DetailRow[] = [
    {
      key: "source",
      term: t("trust.enteredBy"),
      value: <CompanySource company={company} />,
    },
    {
      key: "created",
      term: t("list.created"),
      value: formatDateAbbrev(company.created_at, locale, zone),
    },
    {
      key: "vat",
      term: vatTerm,
      empty: !stated,
      value: (
        <>
          {stated}
          <SidecarMarks
            companyId={company.id}
            field="register_vat"
            current={vat.current}
            canAsk={gate.canEdit}
          />
        </>
      ),
    },
    addressRow(company, t("co.address.summary"), locale),
    ...tagRows,
  ];
  return {
    section: { key: "more", tier: "more", label, rows, edit: more.edit },
    element: (
      <>
        {more.element}
        {vat.element}
        {tags.element}
      </>
    ),
  };
}

// The town and country on one line; the whole address is its tip.
function addressRow(company: Company, term: string, locale: Locale): DetailRow {
  const address = company.address;
  const city = address?.city?.trim();
  const country = countryBeyondCity(city, address?.country);
  const place = [city, country && countryName(country, locale)]
    .filter(Boolean)
    .join(", ");
  return {
    key: "address",
    term,
    empty: !place && !company.address_country_mismatch,
    value: (
      <>
        <span title={postalLines(address) || undefined}>{place}</span>
        {company.address_country_mismatch && (
          <>
            {" "}
            <AddressCountryMismatchBadge
              mismatch={company.address_country_mismatch}
            />
          </>
        )}
      </>
    ),
  };
}

// A stored code reads as the country's name; a stored name reads as itself.
function countryName(country: string, locale: Locale): string {
  if (!/^[A-Za-z]{2}$/.test(country)) {
    return country;
  }
  return (
    displayNames(locale, { type: "region" }).of(country.toUpperCase()) ??
    country
  );
}

// The kind of source as plain words, the way the design reads the row; which
// one, behind it.
function CompanySource({ company }: Readonly<{ company: Company }>) {
  const t = useT();
  const viewerId = useViewerId();
  const provenance = withCreator(
    provenanceOf(
      company.captured_by,
      viewerId,
      company.author,
      company.source,
      company.imported_from,
    ),
    company.created_by,
  );
  const authorName = useMemberName(
    provenance.kind === "human" ? provenance.userId : undefined,
  );
  return (
    <Popover
      label={provenanceLabel(provenance, t, () => authorName.data ?? undefined)}
    >
      <p className="t-body">{company.source || t("trust.sourceUnknown")}</p>
      {/* The connector or writer behind the channel. An import is named by the tag. */}
      {company.source_system && company.imported_from == null ? (
        <p className="t-body">{company.source_system}</p>
      ) : null}
    </Popover>
  );
}
