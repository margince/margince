// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArchivedBadge } from "../../components/archivedbadge";
import {
  LIFECYCLE_LABELS,
  RELATIONSHIP_TYPE_LABELS,
} from "../../components/companylookups";
import { hiddenHoldersNotice } from "../../components/contactemployersummary";
import {
  createdColumn,
  signalColumn,
  tagsColumn,
} from "../../components/recordlist";
import { Badge } from "../../design-system/atoms";
import { AvatarStack } from "../../design-system/avatarstack";
import { EyeOff } from "../../design-system/icons";
import {
  AbsentCell,
  CellAside,
  CellStrip,
  type ListColumn,
  ListName,
  WithheldCell,
} from "../../design-system/listtable";
import { Popover } from "../../design-system/popover";
import { formatNumber } from "../../format/format";
import { industryWords } from "../../format/industry";
import { sizeBandRange } from "../../format/sizeband";
import { type Locale, translatePlural, type useT } from "../../i18n";
import { labelFor } from "../../lib/labelfor";
import type { Company } from "./companies";
import { partnerMarkText } from "./companymarks";
import { companySignal } from "./companysignal";
import { companyTypeLabel } from "./companytypes";
import { displayHost } from "./companywebsite";
import "./companies.columns.css";

type Translate = ReturnType<typeof useT>;

/**
 * The companies list's columns. The defaults are what an account manager
 * scans for: what the company does and how big it is. Then who and what is
 * open there, and whether it has gone quiet. The rest is offered, not drawn.
 */
export function companyColumns({
  t,
  locale,
  recordZone,
  ladderZone,
  extensionTypes,
  owner,
}: Readonly<{
  t: Translate;
  locale: Locale;
  recordZone: string;
  /** The installation's zone, the one the server cuts the dormancy rung in. */
  ladderZone: string;
  extensionTypes: readonly { value: string; label: string }[];
  /** The Owner column, or none where the list holds only the reader's own. */
  owner: readonly ListColumn<Company>[];
}>): ListColumn<Company>[] {
  return [
    {
      key: "name",
      header: t("company.name"),
      cell: (company) => (
        <ListName
          kind="company"
          identity={company.id}
          name={company.display_name}
          logo={company.logo_url}
        >
          {company.archived_at && <ArchivedBadge />}
        </ListName>
      ),
      sort: "display_name",
      fixed: true,
    },
    {
      // Unsorted, as the server orders neither: a code's alphabet is not
      // the reader's, and a size band's text is not its size.
      key: "industry",
      header: t("company.industry"),
      cell: (company) =>
        company.industry ? industryWords(t, company.industry) : null,
      // On a phone, where the account is when what it does is not on file.
      phone: "caption",
      folded: (company) =>
        company.industry
          ? industryWords(t, company.industry)
          : (company.address?.city ?? null),
    },
    {
      key: "employees",
      header: t("company.employees"),
      numeric: true,
      // The range alone: the header names the unit, and "employees" on every
      // row cost the column the width the range needs.
      cell: (company) =>
        company.size_band ? (
          <span className="t-num">
            {sizeBandRange(company.size_band, locale)}
          </span>
        ) : null,
    },
    {
      // How many contacts work here that this reader may see. The server
      // counts under the caller's row scope and sends no count to a role
      // that may not read contacts. Zero is a number, never the dash.
      key: "contacts",
      header: t("company.contactCount"),
      numeric: true,
      cell: (company) =>
        company.contact_count === undefined ? (
          <WithheldCell />
        ) : (
          <ContactCount
            count={company.contact_count}
            holders={company.hidden_contact_holders}
            locale={locale}
          />
        ),
      // A reader shown no count is ordered by none: such rows go last.
      sort: "contact_count",
      sortValue: (company) => company.contact_count,
    },
    {
      // Withheld (absent key), not zero, for a role without
      // computed_field:read. The company page's pipeline tile follows
      // the same withheld-state rule, so the two never disagree.
      key: "openDeals",
      header: t("company.openDealCount"),
      numeric: true,
      cell: (company) =>
        company.open_deal_count === undefined ? (
          <WithheldCell />
        ) : (
          formatNumber(company.open_deal_count, locale)
        ),
      sort: "open_deal_count",
      sortValue: (company) => company.open_deal_count,
    },
    {
      // Days counted on the rung's own calendar, so "Quiet 60 days" and the
      // Dormant filter never disagree near midnight.
      ...signalColumn<Company>(t, ladderZone, companySignal, {
        key: "lastActivity",
      }),
      phone: "end",
    },
    ...owner,
    {
      key: "class",
      header: t("company.lifecycle"),
      sort: "status",
      sortValue: (company) => company.status,
      initiallyHidden: true,
      // Reads status, because nothing writes classification. A column
      // on classification would show stale values forever.
      cell: (company) =>
        company.status && company.status !== "unknown" ? (
          <Badge job="status">
            {t(labelFor(LIFECYCLE_LABELS, company.status))}
          </Badge>
        ) : (
          <AbsentCell />
        ),
    },
    {
      key: "relationship",
      header: t("company.relationshipTypes"),
      initiallyHidden: true,
      // No `sort`: an account can be a partner and a customer. Ordering
      // by the first member of a set would read as an answer without
      // being one, so the filter above narrows instead.
      //
      // The column lets a reader see why a row matched that filter. It
      // is multi-valued (ADR-0079), because showing only the first type
      // would make the second look untrue.
      cell: (company) =>
        company.relationship_types?.length ||
        company.extension_relationship_types?.length ? (
          <CellStrip>
            {(company.relationship_types ?? []).map((type) => (
              <Badge key={type} job="category">
                {type === "partner"
                  ? partnerMarkText(company, t)
                  : t(labelFor(RELATIONSHIP_TYPE_LABELS, type))}
              </Badge>
            ))}
            {(company.extension_relationship_types ?? []).map((type) => (
              <Badge key={type} job="category">
                {companyTypeLabel(type, extensionTypes)}
              </Badge>
            ))}
          </CellStrip>
        ) : (
          <AbsentCell />
        ),
    },
    {
      // What the company does, in its own words from its own site.
      key: "description",
      header: t("company.description"),
      cell: (company) => company.description,
      sort: "description",
      initiallyHidden: true,
    },
    { ...tagsColumn<Company>(t), initiallyHidden: true },
    {
      key: "website",
      initiallyHidden: true,
      header: t("company.website"),
      // Sorted by the host the cell prints; the scheme is a constant.
      sort: "website_url",
      cell: (company) =>
        company.website_url ? (
          <a
            href={company.website_url}
            target="_blank"
            rel="noreferrer noopener"
            onClick={(e) => e.stopPropagation()}
          >
            {displayHost(company.website_url)}
          </a>
        ) : null,
    },
    { ...createdColumn<Company>(t, locale, recordZone), initiallyHidden: true },
  ];
}

/**
 * The count, led by the colleagues who hold contacts here that this reader
 * cannot see. A press on their faces opens the sentence naming whom to ask.
 */
function ContactCount({
  count,
  holders,
  locale,
}: Readonly<{
  count: number;
  holders: Company["hidden_contact_holders"];
  locale: Locale;
}>) {
  const figure = formatNumber(count, locale);
  const notice = hiddenHoldersNotice(holders, locale);
  if (!holders || !notice) {
    return figure;
  }
  return (
    <CellAside figure={figure}>
      <Popover
        className="company-holders"
        label={
          <>
            <EyeOff aria-hidden />
            <span aria-hidden="true">
              <AvatarStack
                contacts={holders.map((holder) => ({
                  name: holder.display_name,
                  identity: holder.user_id,
                }))}
                max={3}
              />
            </span>
            <span className="sr-only">
              {translatePlural(
                locale,
                "company.hiddenContactHolders",
                holders.length,
                { count: formatNumber(holders.length, locale) },
              )}
            </span>
          </>
        }
      >
        <p>{notice}</p>
      </Popover>
    </CellAside>
  );
}
