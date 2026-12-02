import type { ReactNode } from "react";
import { CompanyPeekLink } from "../../components/companypeek";
import { useT } from "../../i18n";
import {
  currentEmployer,
  useEmploymentZone,
} from "../../lib/employmentcurrency";
import { BoughtMark, BoughtText, boughtFields } from "./boughtmarks";
import type { Contact360 } from "./contact360";

// The lines under the name, one fact each: "{title} at" over the employer,
// a link to a record of its own that previews the company on hover or focus.
// A title a purchase filled is underlined as bought; its mark sits beside it.
export function ContactSubtitle({
  view,
}: Readonly<{ view: Contact360 }>): ReactNode {
  const t = useT();
  const contact = view.contact;
  const bought = boughtFields(contact);
  const employment = currentEmployer(
    view.employments?.data,
    useEmploymentZone(),
  );
  const company = employment?.company_name;
  return (
    <>
      {contact.title && (
        <span>
          <BoughtText value={contact.title} bought={bought.get("title")} />
          {company && ` ${t("contact.subtitle.at")}`}
        </span>
      )}
      {employment && company && (
        <span>
          <CompanyPeekLink companyId={employment.company_id} />
          <BoughtMark
            bought={bought.get(`employment:${employment.relationship_id}`)}
            subject={company}
          />
        </span>
      )}
    </>
  );
}
