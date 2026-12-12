// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { ArchivedBadge } from "../../components/archivedbadge";
import {
  LIFECYCLE_LABELS,
  RELATIONSHIP_TYPE_LABELS,
  sizeBandRange,
} from "../../components/companylookups";
import { hiddenHoldersNotice } from "../../components/contactemployersummary";
import {
  createdColumn,
  signalColumn,
  tagsColumn,
} from "../../components/recordlist";
import { Avatar, Badge } from "../../design-system/atoms";
import {
  AbsentCell,
  CellStrip,
  type ListColumn,
} from "../../design-system/listtable";
import { industryWords } from "../../format/industry";
import type { Locale, useT } from "../../i18n";
import { labelFor } from "../../lib/labelfor";
import type { Company } from "./companies";
import { partnerMarkText } from "./companymarks";
import { companySignal } from "./companysignal";
import { companyTypeLabel } from "./companytypes";
import { displayHost } from "./companywebsite";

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
        <span className="avatar-row">
          <Avatar
            identity={company.id}
            kind="company"
            name={company.display_name}
            src={company.logo_url}
          />
          <strong title={company.display_name}>{company.display_name}</strong>
          {company.archived_at && <ArchivedBadge />}
        </span>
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
      // The range alone: the header names the unit, and "employees" on every
      // row cost the column the width the range needs.
      cell: (company) =>
        company.size_band ? (
          <span className="t-num">{sizeBandRange(company.size_band)}</span>
        ) : null,
    },
    {
      // How many contacts work here that this reader may see. The server
      // counts under the caller's row scope. Zero is a number: a reader
      // must tell "no contacts" from "not shown".
      key: "contacts",
      header: t("company.contactCount"),
      numeric: true,
      cell: (company) => {
        const notice = hiddenHoldersNotice(
          company.hidden_contact_holders,
          locale,
        );
        return notice ? (
          <>
            {company.contact_count ?? ""}
            <span className="t-sub"> {notice}</span>
          </>
        ) : (
          (company.contact_count ?? "")
        );
      },
      // A reader shown no count is ordered by none: such rows go last.
      sort: "contact_count",
    },
    {
      // Withheld (absent key), not zero, for a role without
      // computed_field:read. The company page's pipeline tile follows
      // the same withheld-state rule, so the two never disagree.
      key: "openDeals",
      header: t("company.openDealCount"),
      numeric: true,
      cell: (company) => company.open_deal_count ?? "",
      sort: "open_deal_count",
    },
    {
      // Days counted on the rung's own calendar, so "Quiet 60d" and the
      // Dormant filter never disagree near midnight.
      ...signalColumn<Company>(t, ladderZone, companySignal, {
        key: "lastActivity",
        sort: "last_activity_at",
      }),
      phone: "end",
    },
    ...owner,
    {
      key: "class",
      header: t("company.lifecycle"),
      sort: "status",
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
      cell: (company) => company.description ?? "",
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
