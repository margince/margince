import type { ReactNode } from "react";
import { ContactCaseEntry } from "../../components/contactcase.entry";
import { RecordAccess, RecordAudience } from "../../components/recordaccess";
import { ContactRestrictedMark } from "../../components/stops";
import { useViewOnlyShown, ViewOnly } from "../../components/viewonly";
import { Badge } from "../../design-system/atoms";
import { useT } from "../../i18n";
import { dealRoleLabel } from "../../lib/recordlabels";
import type { Contact360 } from "./contactpage";

// Role and record access do not infer an obligation from exchange order.
export function ContactMarks({
  view,
}: Readonly<{ view: Contact360 }>): ReactNode {
  const t = useT();
  const role = dealRoleLabel(view.commercial?.role ?? "", t);
  const viewOnly = useViewOnlyShown("contact", view.contact);
  return (
    <>
      {role && <Badge job="category">{role}</Badge>}
      {!viewOnly && (
        <RecordAccess
          key={view.contact.id}
          kind="contact"
          record={view.contact}
        />
      )}
      <ContactRestrictedMark
        key={`restricted-${view.contact.id}`}
        contactId={view.contact.id}
      />
      <ContactCaseEntry
        key={`case-${view.contact.id}`}
        contactId={view.contact.id}
        followSurvivor
      />
    </>
  );
}

// The head's pills, then View only with the sentence its refused verbs
// point at.
export function ContactPulse({
  view,
  reasonId,
}: Readonly<{
  view: Contact360;
  reasonId: string;
}>) {
  return (
    <>
      <ContactMarks view={view} />
      <ViewOnly
        kind="contact"
        record={view.contact}
        name={view.contact.full_name}
        reasonId={reasonId}
        visibility={<RecordAudience kind="contact" record={view.contact} />}
      />
    </>
  );
}
