// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { AddedBy } from "../../components/addedby";
import { AddressCountryMismatchBadge } from "../../components/addresscountrymismatch";
import { rosterOwnerName } from "../../components/entityref";
import { LinkedInChip } from "../../components/linkedinchip";
import { ContactLink } from "../../design-system/contactlink";
import { Fact, RecordFacts } from "../../design-system/recordfacts";
import { primaryPhone } from "../../format/contacturi";
import { formatDateAbbrev } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import { useMemberName } from "../../lib/membernames";
import { dealRoleLabel } from "../../lib/recordlabels";
import { useViewerZone } from "../../lib/viewerzone";

type Contact = components["schemas"]["Contact"];

// The buying role is what the relationship edge records, never read off a
// title. A contact with a title can still have none, and then the cell is gone.
export function ContactFacts({
  contact,
  buyingRole,
}: Readonly<{ contact: Contact; buyingRole?: string | null }>): ReactNode {
  const t = useT();
  const role = dealRoleLabel(buyingRole ?? "", t);
  const { locale } = useLocale();
  const zone = useViewerZone();
  const ownerName = useMemberName(contact.owner_id);
  const email = contact.primary_email;
  const phone = primaryPhone(contact.phones)?.phone;
  return (
    <RecordFacts>
      {email && (
        <Fact label={t("history.field.email")}>
          <ContactLink
            kind="email"
            value={email}
            record={{ entityType: "contact", entityId: contact.id }}
            readOnly={Boolean(contact.archived_at)}
            className="pe-meta-link"
          >
            {email}
          </ContactLink>
        </Fact>
      )}
      {phone && (
        <Fact label={t("create.phone")}>
          <ContactLink
            kind="phone"
            value={phone}
            record={{ entityType: "contact", entityId: contact.id }}
            className="pe-meta-link"
          >
            {phone}
          </ContactLink>
        </Fact>
      )}
      {contact.address?.city && (
        <Fact label={t("create.city")}>
          {contact.address.city}
          {contact.address_country_mismatch && (
            <>
              {" "}
              <AddressCountryMismatchBadge
                mismatch={contact.address_country_mismatch}
              />
            </>
          )}
        </Fact>
      )}
      {typeof contact.social?.linkedin === "string" && (
        <Fact label={t("contact.page.linkedin")}>
          <LinkedInChip
            href={contact.social.linkedin}
            name={contact.full_name}
          />
        </Fact>
      )}
      <Fact label={t("contact.page.owner")}>
        {rosterOwnerName(
          contact.owner_id,
          ownerName,
          t,
          t("contact.page.ownerUnassigned"),
        )}
      </Fact>
      {role && <Fact label={t("contact.page.buyingRole")}>{role}</Fact>}
      <Fact label={t("list.created")}>
        {formatDateAbbrev(contact.created_at, locale, zone)}
      </Fact>
      <Fact label={t("trust.addedBy")}>
        <AddedBy record={contact} />
      </Fact>
    </RecordFacts>
  );
}
