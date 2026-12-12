import type { components } from "../../api/schema";
import { usePageName } from "../../app/pagemeta";
import { ArchivedBadge } from "../../components/archivedbadge";
import { useBulkSelection } from "../../components/bulkverbs";
import { EntityRef } from "../../components/entityref";
import { ListTable, useListQuery } from "../../components/listquery";
import { NewContactAction } from "../../components/newcontact";
import { QuickCaptureAction } from "../../components/quickcapture";
import {
  createdColumn,
  EmptyCreateLink,
  mineEmptyLine,
  ownerColumnUnlessOneOwner,
  sharedEmptyLine,
  sharedWithMeView,
  signalColumn,
  standardViews,
  tagsColumn,
  useOwnerTagChips,
} from "../../components/recordlist";
import { VCardImportDrawer } from "../../components/vcardimport";
import {
  useVCardImportRefusal,
  VCARD_COMPANY_DIAL,
  VCardImportAction,
} from "../../components/vcardimportlink";
import { Avatar } from "../../design-system/avatar";
import { CallAction } from "../../design-system/callaction";
import { ContactLink, CopyEmail } from "../../design-system/contactlink";
import {
  type ListRefusal,
  useListRefusal,
} from "../../design-system/listtable";
import { primaryPhone } from "../../format/contacturi";
import { useLocale, useT } from "../../i18n";
import { salutationFilter } from "../../lib/contactsalutation";
import { CONTACTS_INITIAL_SORT } from "../../lib/listopenings";
import { leaveReservedPage } from "../../lib/listreturn";
import { useViewerId } from "../../lib/session";
import { useAddressWriters, useUrlParams } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import { useActionRefusal } from "../../lib/writerefusal";
import {
  SavedViewsFailure,
  SaveViewAction,
  useSavedViewTabs,
} from "../lists/savedviews";
import { CONTACTS_LIST_KEY, fetchContactsPage } from "./contacts.queries";
import { contactSignal } from "./contactsignal";

// Contacts list + contact 360 (B-EP09.10a/b). Every row carries its
// provenance chip (captured_by is server truth); the 360 renders the
// per-purpose consent card and evidence-or-omit fields — absent data is
// omitted, never guessed. Search/filter/sort/pagination (P-14), the rich
// create modal (P-15), the If-Match edit form (P-1), and the dedupe
// view-existing link (P-16) are the four shared blocks wired in here.

type Contact = components["schemas"]["Contact"];

function ContactName({
  contact,
  title,
}: Readonly<{ contact: Contact; title?: string | null }>) {
  return (
    <span className="avatar-row">
      <Avatar identity={contact.id} name={contact.full_name} />
      <span>
        <strong title={contact.full_name}>{contact.full_name}</strong>
        {title && <span className="t-caption"> · {title}</span>}
      </span>
      {contact.archived_at && <ArchivedBadge />}
    </span>
  );
}

// `#/contacts/new` and `#/contacts/import` are this list with its create form
// or its import drawer open over it (app/reservedpages.ts).
export function ContactsScreen({
  importing = false,
  startCreating = false,
}: Readonly<{ importing?: boolean; startCreating?: boolean }>) {
  return <ContactsList startCreating={startCreating} importing={importing} />;
}

// The ways a contact comes to exist. The vCard import is last: a reader
// reaches for it with a stack of cards in hand. A seat refused them reads why
// once, under the list's head, and each refused verb points at that sentence.
function useContactListRefusal(): {
  refusal: ListRefusal | undefined;
  importRefused: boolean;
  createRefused: boolean;
} {
  const createRefusal = useActionRefusal({
    object: "contact",
    action: "create",
  });
  const importRefusal = useVCardImportRefusal();
  return {
    refusal: useListRefusal(createRefusal ?? importRefusal),
    importRefused: importRefusal !== undefined,
    createRefused: createRefusal !== undefined,
  };
}

// A seat that may not add a contact sees New contact refused with its reason
// once, not every way of adding one locked behind ⋯. A seat that may add but
// not update keeps quick capture, and the import points at the sentence.
function ContactListMore({
  importRefusalId,
}: Readonly<{ importRefusalId: string | undefined }>) {
  return (
    <>
      <QuickCaptureAction />
      <VCardImportAction refusalId={importRefusalId} />
    </>
  );
}

// Not in the head's action slot: a narrow viewport moves that slot into a
// menu, which would remount the drawer and lose its report.
function ContactImportDrawer({ open }: Readonly<{ open: boolean }>) {
  const writers = useAddressWriters();
  const [dials] = useUrlParams();
  const companyId = dials.get(VCARD_COMPANY_DIAL);
  // A `company` dial on this address closes the drawer to that company's
  // Contacts tab.
  const close = () =>
    companyId === undefined
      ? leaveReservedPage("contacts", writers)
      : writers.navigateReplacing({
          screen: "companies",
          id: companyId,
          id2: "contacts",
        });
  return (
    <VCardImportDrawer open={open} onClose={close} companyId={companyId} />
  );
}

// The import drawer's company names where new contacts go; the list must not
// send it to the server as a filter.
const CONTACTS_SCREEN_DIALS: readonly string[] = [VCARD_COMPANY_DIAL];

function ContactsList({
  startCreating,
  importing,
}: Readonly<{ startCreating: boolean; importing: boolean }>) {
  const t = useT();
  const pageName = usePageName("contacts");
  const { locale } = useLocale();
  const readerZone = useViewerZone();
  // Offered only once /me has answered: a chip whose value is still "" reads
  // as "clear this filter", so a half-built owner dial narrows nothing.
  const viewerId = useViewerId();
  const ownerChips = useOwnerTagChips();
  const savedViews = useSavedViewTabs("contacts");
  const state = useListQuery<Contact>({
    key: CONTACTS_LIST_KEY,
    initialSort: CONTACTS_INITIAL_SORT,
    screenDials: CONTACTS_SCREEN_DIALS,
    fetchPage: fetchContactsPage,
    readsAtOffset: { rowKey: (contact) => contact.id },
  });
  const selection = useBulkSelection({
    rows: state.held,
    recordType: "contact",
    labelOf: (contact) => contact.full_name,
  });
  const { refusal, importRefused, createRefused } = useContactListRefusal();

  return (
    <div className="wrap">
      <ListTable
        customFieldsKind="contact"
        title={pageName}
        state={state}
        unit="unit.contacts"
        emptyLine={
          mineEmptyLine({ t, state, viewerId, unit: "unit.contacts" }) ??
          sharedEmptyLine({ t, state, unit: "unit.contacts" })
        }
        emptyAction={
          <EmptyCreateLink
            screen="contacts"
            requires={{ object: "contact", action: "create" }}
            label={t("create.contact")}
          />
        }
        refusal={refusal}
        action={
          <NewContactAction
            listCreate={{ open: startCreating }}
            refusalId={refusal?.id}
          />
        }
        more={
          !createRefused && (
            <ContactListMore
              importRefusalId={importRefused ? refusal?.id : undefined}
            />
          )
        }
        searchHint="contacts.searchHint"
        columns={[
          {
            key: "name",
            header: t("contacts.name"),
            cell: (contact: Contact) => (
              <ContactName contact={contact} title={contact.title} />
            ),
            // On a phone the title is a caption fact of its own.
            folded: (contact: Contact) => <ContactName contact={contact} />,
            sort: "full_name",
            fixed: true,
          },
          {
            key: "email",
            header: t("contacts.email"),
            // The SERVER's pick, not a rule re-made here. Which of a
            // contact's addresses they are reachable at is one question, and
            // answering it in the browser meant the list could not be ordered
            // by it and each surface that needed the address answered again.
            //
            // An address is words a reader reads, so it takes the body face
            // like every other value in the row — somebody a reader could
            // write to, not an identifier.
            cell: (contact: Contact) =>
              contact.primary_email ? (
                <span className="contactlink-copyable">
                  <ContactLink
                    kind="email"
                    value={contact.primary_email}
                    record={{ entityType: "contact", entityId: contact.id }}
                    readOnly={Boolean(contact.archived_at)}
                  />
                  <CopyEmail address={contact.primary_email} />
                </span>
              ) : null,
            sort: "primary_email",
            holds: "email",
          },
          {
            key: "phone",
            header: t("create.phone"),
            holds: "phone",
            cell: (contact: Contact) => {
              const phone = primaryPhone(contact.phones)?.phone;
              return phone ? (
                <CallAction
                  appearance="value"
                  number={phone}
                  record={{ entityType: "contact", entityId: contact.id }}
                  chats={false}
                />
              ) : null;
            },
          },
          {
            key: "title",
            header: t("create.contactTitle"),
            cell: (contact: Contact) => contact.title || null,
            phone: "caption",
            phoneOnly: true,
          },
          {
            // Who they work for TODAY, from the row itself: the wire carries
            // the current primary employment resolved to its account, so the
            // column costs no lookup and shows no company the reader has no
            // grant for.
            //
            // Empty is not "works nowhere" — the field is also absent when the
            // caller may not read edges or that account — so the cell states
            // nothing rather than drawing a dash a reader would take for an
            // answer.
            key: "company",
            header: t("create.relatedCompany"),
            // By the company's NAME, walking the same edge the row walked. A
            // reader who may see no employer at all is ordered by none.
            sort: "employer",
            phone: "caption",
            folded: (contact: Contact) =>
              contact.employer?.company_name ?? null,
            cell: (contact: Contact) =>
              contact.employer ? (
                // A real link to the COMPANY, in a cell that is not the row's
                // identity cell — so it nests inside no other anchor and the
                // markup stays valid. It used to be text, on the reasoning that
                // the row already links somewhere; but the row links to the
                // CONTACT, and a reader looking at a list of contacts who works
                // for whom had no way to reach the company without opening a
                // contact first. The name comes with the row, so this resolves
                // nothing.
                <span className="avatar-row">
                  <Avatar
                    identity={contact.employer.company_id}
                    kind="company"
                    name={contact.employer.company_name}
                    src={contact.employer.logo_url}
                  />
                  <EntityRef
                    kind="company"
                    id={contact.employer.company_id}
                    name={contact.employer.company_name}
                  />
                </span>
              ) : null,
          },
          {
            ...signalColumn<Contact>(t, readerZone, contactSignal, {
              key: "lastActivity",
              sort: "last_activity_at",
            }),
            phone: "end",
          },
          ...ownerColumnUnlessOneOwner<Contact>(t, state, viewerId),
          { ...tagsColumn<Contact>(t), initiallyHidden: true },
          {
            ...createdColumn<Contact>(t, locale, readerZone),
            initiallyHidden: true,
          },
        ]}
        chips={[salutationFilter()]}
        saveView={<SaveViewAction resource="contacts" state={state} />}
        notice={<SavedViewsFailure resource="contacts" />}
        rowKey={(contact) => contact.id}
        rowRoute={(contact) => ({ screen: "contacts", id: contact.id })}
        selection={selection}
        dataChips={ownerChips}
        dataViews={savedViews}
        // Shared with me is the contacts list's alone: a merge that kept a
        // former owner's access leaves the remaining contact there.
        views={[
          ...standardViews(viewerId),
          ...(viewerId ? [sharedWithMeView()] : []),
        ]}
      />
      {/* Its address is a link anyone can follow, so a reader refused the
          import gets the list and its sentence, not a form. */}
      <ContactImportDrawer open={importing && !importRefused} />
    </div>
  );
}
