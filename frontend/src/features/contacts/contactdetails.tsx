import type { ReactNode } from "react";
import type { components } from "../../api/schema";
import { AddressCountryMismatchBadge } from "../../components/addresscountrymismatch";
import { OwnerName, rosterOwnerName } from "../../components/entityref";
import { leadHeldNoticeFor } from "../../components/leadheldnotice";
import { LinkedInChip } from "../../components/linkedinchip";
import { RecordFields } from "../../components/recordfields";
import { useSectionEdit } from "../../components/sectionedit";
import { TagsPanel } from "../../components/tagspanel";
import { ContactLink } from "../../design-system/contactlink";
import { FieldRow } from "../../design-system/fieldgrid";
import { reachRow } from "../../design-system/reachcard";
import type {
  DetailRow,
  DetailSection,
} from "../../design-system/recorddetails";
import { postalLines } from "../../format/address";
import {
  EMAIL_TYPE_LABEL,
  PHONE_TYPE_LABEL,
} from "../../format/contactchannels";
import { primaryPhone } from "../../format/contacturi";
import { formatDateAbbrev } from "../../format/format";
import { linkedinUrl } from "../../format/weburl";
import { useLocale, useT } from "../../i18n";
import { ADDRESS_KEYS } from "../../lib/addresscolumns";
import { useCanWriteRecord } from "../../lib/capability";
import { salutationLabel } from "../../lib/contactsalutation";
import {
  currentEmployer,
  useEmploymentZone,
} from "../../lib/employmentcurrency";
import { labelFor } from "../../lib/labelfor";
import { useMemberName } from "../../lib/membernames";
import { useRecordCarriesTags } from "../../lib/tags.queries";
import { useViewerZone } from "../../lib/viewerzone";
import { BoughtMark, boughtFields } from "./boughtmarks";
import { BoughtAttributes } from "./contactboughtattributes";
import { channelIdentityRows } from "./contactdetails.channels";
import { useContactEdit } from "./contactedit";
import { ContactSource } from "./contactfacts";
import { ContactReach } from "./contacthandles";
import { useEmployerChange } from "./employerchange";
import { type ProfileField, proposedEmployer } from "./employerproposal";
import { ProposedEmployerRow } from "./employerproposalrow";

type Contact = components["schemas"]["Contact"];
type Contact360 = components["schemas"]["Contact360"];
type Employment = components["schemas"]["Contact360Employment"];

/**
 * The left column's tiers for a contact: an employer proposal to settle, the
 * ways to reach them, their owner, then the reference data under More details.
 * `emailMark` follows the primary address. Render `element` beside.
 */
export function useContactAboutSections(
  view: Contact360,
  emailMark?: ReactNode,
): Readonly<{ sections: DetailSection[]; element: ReactNode }> {
  const t = useT();
  const contact = view.contact;
  const bought = boughtFields(contact);
  const linkedin =
    typeof contact.social?.linkedin === "string" ? contact.social.linkedin : "";
  const employmentZone = useEmploymentZone();
  const employer = currentEmployer(view.employments?.data, employmentZone);
  const proposed = employer
    ? undefined
    : proposedEmployer(view, view.employments?.data ?? [], employmentZone);
  const edits = useSectionEdits(view, employer, proposed);
  const ownerRow = useOwnerRow(contact);
  const moreRows = useMoreRows(contact);
  const email = contact.primary_email;
  const phone = primaryPhone(contact.phones);
  const reachRows: DetailRow[] = [
    ...(email || phone
      ? [
          reachRow(
            t("record.reach.label"),
            <ContactReach
              contact={contact}
              bought={bought}
              emailMark={emailMark}
            />,
          ),
        ]
      : []),
    readingRow(
      "linkedin",
      t("contact.page.linkedin"),
      linkedin && <LinkedInChip href={linkedin} name={contact.full_name} />,
      { handle: Boolean(linkedinUrl(linkedin)) },
    ),
    ...channelIdentityRows(contact, t),
  ];
  const addReach = edits.reach?.onEdit;
  const quickAdd = addReach
    ? [
        ...(email
          ? []
          : [{ key: "email", label: t("field.addEmail"), onAdd: addReach }]),
        ...(phone
          ? []
          : [{ key: "phone", label: t("field.addPhone"), onAdd: addReach }]),
      ]
    : [];
  const sections: DetailSection[] = [
    {
      key: "about",
      label: t("record.details.about"),
      rows: proposed
        ? [
            {
              key: "employer",
              term: t("contact.rail.employer"),
              value: <ProposedEmployerRow view={view} fact={proposed} />,
              block: true,
            },
          ]
        : [],
    },
    {
      key: "reach",
      tier: "reach",
      label: t("record.reach.label"),
      edit: edits.reach,
      rows: reachRows,
      quickAdd,
    },
    {
      key: "people",
      tier: "people",
      label: t("record.details.people"),
      edit: edits.people,
      rows: [ownerRow],
    },
    {
      key: "more",
      tier: "more",
      label: t("record.details.more"),
      edit: edits.more,
      rows: moreRows,
    },
  ];
  return { sections, element: edits.element };
}

// An owner the roster no longer names is still the owner, and the warning ink
// says the record needs a new one.
function useOwnerRow(contact: Contact): DetailRow {
  const t = useT();
  const ownerName = useMemberName(contact.owner_id);
  const gone =
    rosterOwnerName(contact.owner_id, ownerName, t, "") ===
    t("ref.notInRoster");
  return {
    key: "owner",
    term: t("contact.page.owner"),
    empty: !contact.owner_id,
    value: gone ? (
      <span className="pe-detail-warn">{t("contact.aside.ownerGone")}</span>
    ) : (
      <OwnerName ownerId={contact.owner_id} unowned="" face />
    ),
  };
}

function useMoreRows(contact: Contact): DetailRow[] {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const tagsRows = useTagsRows(contact);
  return [
    readingRow(
      "salutation",
      t("create.salutation"),
      salutationLabel(contact.salutation, t),
    ),
    readingRow(
      "address",
      t("co.address.summary"),
      postalLines(contact.address),
      {
        beside: contact.address_country_mismatch && (
          <>
            {" "}
            <AddressCountryMismatchBadge
              mismatch={contact.address_country_mismatch}
            />
          </>
        ),
      },
    ),
    ...tagsRows,
    {
      key: "created",
      term: t("list.created"),
      value: formatDateAbbrev(contact.created_at, locale, zone),
    },
    {
      key: "entered_by",
      term: t("trust.enteredBy"),
      value: <ContactSource contact={contact} />,
    },
  ];
}

// An archived contact is closed to the reads its tags hang off.
function useTagsRows(contact: Contact): DetailRow[] {
  const t = useT();
  const tagged = useRecordCarriesTags("contact", contact.id, contact.tags);
  if (contact.archived_at) return [];
  return [
    {
      key: "tags",
      term: t("tags.panelTitle"),
      block: true,
      empty: !tagged,
      value: <ContactTagsSection contact={contact} />,
    },
  ];
}

// Each tier's Edit over the contact's one edit. The head's title and the name
// parts have no row of their own, so More details offers them. A proposed
// employer is settled by its own row's verbs, so no dialog offers one then.
function useSectionEdits(
  view: Contact360,
  employer: Employment | undefined,
  proposed: ProfileField | undefined,
) {
  const t = useT();
  const edit = useContactEdit(view.contact);
  const employerChange = useEmployerChange(view, employer);
  const changeEmployer = proposed ? undefined : employerChange.open;
  const reach = useSectionEdit(edit, {
    label: t("record.reach.label"),
    keys: ["emails", "phones", "social.linkedin"],
  });
  const more = useSectionEdit(edit, {
    label: t("record.details.more"),
    keys: [
      "employer",
      "title",
      "salutation",
      "first_name",
      "last_name",
      ...ADDRESS_KEYS,
    ],
    flows: changeEmployer && {
      employer: {
        label: t("contact.rail.employer"),
        reading: employer?.company_name ?? t("field.unset"),
        open: changeEmployer,
      },
    },
  });
  const people = useSectionEdit(edit, {
    label: t("record.details.people"),
    keys: ["owner_id"],
  });
  return {
    reach: reach.edit,
    more: more.edit,
    people: people.edit,
    element: (
      <>
        {employerChange.element}
        {reach.element}
        {more.element}
        {people.element}
      </>
    ),
  };
}

// A handle (an address or number with its marks and glyphs) lays them out.
type RowShape = Readonly<{ handle?: boolean; beside?: ReactNode }>;

function readingRow(
  key: string,
  term: string,
  reading: ReactNode,
  { handle, beside }: RowShape = {},
): DetailRow {
  return {
    key,
    term,
    value: (
      <>
        {handle && reading ? (
          <span className="fieldgrid-handle">{reading}</span>
        ) : (
          reading
        )}
        {beside}
      </>
    ),
    empty: !reading,
  };
}

/**
 * Every field of the contact, each editing from its value, with its tags, when it
 * was created and who wrote it. The Research tab draws it; the left column edits
 * its own rows the same way.
 */
export function ContactDetails({
  contact,
  profiles,
}: Readonly<{
  contact: Contact;
  profiles?: readonly Profile[];
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const edit = useContactEdit(contact);
  const bought = boughtFields(contact);
  const linkedin =
    typeof contact.social?.linkedin === "string" ? contact.social.linkedin : "";
  return (
    <RecordFields
      title={t("contact.rail.detailsTitle")}
      kind="contact"
      renderValues={{
        // Handle kinds distinguish a work number from a personal one.
        emails: contact.emails?.length
          ? contact.emails.map((email) => (
              <span key={email.email} className="fieldgrid-handle">
                <ContactLink
                  kind="email"
                  value={email.email}
                  record={{ entityType: "contact", entityId: contact.id }}
                  readOnly={Boolean(contact.archived_at)}
                />
                <span className="t-caption">
                  {t(labelFor(EMAIL_TYPE_LABEL, email.email_type ?? "work"))}
                </span>
                <BoughtMark
                  bought={bought.get(`email:${email.id}`)}
                  subject={email.email}
                />
              </span>
            ))
          : undefined,
        phones: contact.phones?.length
          ? contact.phones.map((phone) => (
              <span key={phone.phone} className="fieldgrid-handle">
                <ContactLink
                  kind="phone"
                  value={phone.phone}
                  record={{ entityType: "contact", entityId: contact.id }}
                />
                <span className="t-caption">
                  {t(labelFor(PHONE_TYPE_LABEL, phone.phone_type ?? "work"))}
                </span>
                <BoughtMark
                  bought={bought.get(`phone:${phone.id}`)}
                  subject={phone.phone}
                />
              </span>
            ))
          : undefined,
      }}
      // The label claims the destination is LinkedIn, and a crawl or a
      // connector writes this value, so another host gets no link.
      links={
        linkedinUrl(linkedin)
          ? {
              "social.linkedin": {
                href: linkedin,
                label: t("record.openProfile"),
              },
            }
          : undefined
      }
      marks={{
        title: (
          <BoughtMark
            bought={bought.get("title")}
            subject={contact.title ?? ""}
          />
        ),
        "social.linkedin": (
          <BoughtMark bought={bought.get("linkedin")} subject={linkedin} />
        ),
      }}
      canEdit={edit.canEdit}
      extraRows={
        <>
          {/* What a provider sold that no field holds: shown as bought facts
                beside the record, never copied into the address. */}
          <BoughtAttributes profiles={profiles} runs={contact.bought_fields} />
          <FieldRow label={t("list.created")}>
            {formatDateAbbrev(contact.created_at, locale, zone)}
          </FieldRow>
          <FieldRow label={t("trust.enteredBy")} align="middle">
            <ContactSource contact={contact} />
          </FieldRow>
        </>
      }
      fields={[...edit.fields]}
      groups={[
        {
          label: t("co.address.summary"),
          keys: [...ADDRESS_KEYS],
        },
      ]}
      record={edit.record}
      resolveExisting={edit.resolveExisting}
      refusalNotice={leadHeldNoticeFor}
      save={edit.save}
    />
  );
}

type Profile = components["schemas"]["ContactProviderProfile"];

/**
 * The contact's tags in the shared panel. The verb asks what the server asks
 * before it writes: grant, seat, the row's `writable`, and not archived.
 * Exported so its test drives this mount, not a literal `canEdit`.
 */
export function ContactTagsSection({
  contact,
}: Readonly<{ contact: Contact }>) {
  const canEdit = useCanWriteRecord("contact", contact) && !contact.archived_at;
  return (
    <TagsPanel
      entityType="contact"
      entityID={contact.id}
      canEdit={canEdit}
      employer={contact.employer}
      bare
    />
  );
}
