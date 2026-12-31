// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { AddedBy } from "../../components/addedby";
import { AddressCountryMismatchBadge } from "../../components/addresscountrymismatch";
import { OwnerName } from "../../components/entityref";
import type { RailEdit } from "../../components/railfield";
import { useSectionEdit } from "../../components/sectionedit";
import { useTagsFlow, useTagsRow } from "../../components/tagsflow";
import { RecordedDate } from "../../design-system/readonlyvalue";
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
import { useViewerZone } from "../../lib/viewerzone";
import { useCompanyOwnerFlow } from "./companyheader";
import type { Edit } from "./companyrail";
import { SidecarMarks, useSidecarFieldFlow } from "./companyraildetails";
import { useCompanyProfileFields } from "./evidenceverdict";

type Company = components["schemas"]["Company"];

type DetailsSection = Readonly<{ section: DetailSection; element: ReactNode }>;

/** Who holds the account; an unowned one says so, with the picker for a reader who may claim it. */
export function useTeamSection(
  company: Company,
  edit: RailEdit,
): DetailsSection {
  const t = useT();
  const label = t("record.details.team");
  const term = t("co.pulse.owner");
  const owner = useCompanyOwnerFlow(company);
  const named = useMemberName(company.owner_id).data;
  const unowned = t("co.pulse.unowned");
  const team = useSectionEdit(edit, {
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
      key: "team",
      tier: "team",
      label,
      rows,
      edit: team.edit,
      empty: t("record.team.empty"),
    },
    element: (
      <>
        {team.element}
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
    fieldsLoaded: profile.data !== undefined,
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
      term: t("trust.addedBy"),
      value: <AddedBy record={company} />,
    },
    {
      key: "created",
      term: t("list.created"),
      value: (
        <RecordedDate>
          {formatDateAbbrev(company.created_at, locale, zone)}
        </RecordedDate>
      ),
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
