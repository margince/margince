import type { ReactNode } from "react";
import { useMemo, useState } from "react";
import { api } from "../../../api/client";
import type { components, paths } from "../../../api/schema";
import {
  type ListPage,
  type ListQuery,
  type ListReach,
  ListTable,
  listFetchLimit,
  useListQuery,
} from "../../../components/listquery";
import { NewContactAction } from "../../../components/newcontact";
import {
  CompanyVCardImportAction,
  VCardImportDrawer,
} from "../../../components/vcardimport";
import { Badge } from "../../../design-system/atoms";
import {
  type HiddenRecords,
  HiddenRecordsFoot,
} from "../../../design-system/surfacestate";
import {
  type ActivityMoment,
  activityAnswers,
  activityDay,
} from "../../../format/activitywhen";
import { useLocale, useT } from "../../../i18n";
import { bucketLabel } from "../../../lib/bucketlabel";
import { companyContactsListKey } from "../../../lib/companycontacts.keys";
import { labelFor } from "../../../lib/labelfor";
import { throwProblem } from "../../../lib/problem";
import { useViewerZone } from "../../../lib/viewerzone";
import { CoverageExplorer } from "../../contacts/coverageexplorer";
import { DomainContactsCallout } from "./domaincontacts";

// The company's contacts, as a list a rep works from rather than a roster they
// read.
//
// The 360's contacts section answers "who works here" in twenty-five rows. This
// answers the question a rep actually opens the tab with — who do I write to
// next — over the whole account, which is why it is a list surface with the
// account's own filters rather than a longer card.

type CompanyContact = components["schemas"]["CompanyContact"];
type Engagement = components["schemas"]["ContactEngagement"];
type ContactStatus = Engagement | undefined;
type ContactSort =
  | NonNullable<
      NonNullable<
        paths["/companies/{id}/contacts"]["get"]["parameters"]["query"]
      >["sort"]
    >
  | undefined;

/**
 * ENGAGEMENT_TONES gives each state its own weight, because the four are not
 * degrees of one thing.
 *
 * Waiting is the row that owes an action — their mail sits unanswered — so it
 * carries the warning tone rather than success: showing an unanswered inbound
 * as a win is exactly what this state exists to stop. (The accent tone is
 * green here and would read as success at a glance.) Answered means we
 * replied to their latest message and reads as success. No-reply also warns,
 * because acting on it needs a reason; the two amber states are opposite
 * directions of the same fact and the label says which. Untried is neutral on
 * purpose: nobody has done anything wrong, and colouring it like a problem is
 * what makes a rep skip the easiest opening on a stalled account.
 */
export const ENGAGEMENT_TONES: Record<
  Engagement,
  "success" | "warning" | undefined
> = {
  waiting: "warning",
  answered: "success",
  no_reply: "warning",
  lapsed: undefined,
  untried: undefined,
};

/**
 * One vocabulary for the state, shared with the committee seats and the way-in
 * card: a contact must wear the same word in the list, on the board and in the
 * band, or the page argues with itself about who is owed what.
 */
export const ENGAGEMENT_LABELS: Record<
  Engagement,
  | "co.reach.waiting"
  | "co.reach.answered"
  | "co.reach.silent"
  | "co.reach.lapsed"
  | "co.reach.untried"
> = {
  waiting: "co.reach.waiting",
  answered: "co.reach.answered",
  no_reply: "co.reach.silent",
  lapsed: "co.reach.lapsed",
  untried: "co.reach.untried",
};

export function CompanyContactsList({
  companyId,
  bandSlot,
  hidden,
  newContact,
}: Readonly<{
  companyId: string;
  /** The current employees the reader's scope withheld, from the company 360. */
  hidden?: HiddenRecords;
  /** Present when the reader may write the company, and so file a new contact under it. */
  newContact?: Readonly<{ companyName: string }>;
  /**
   * Drawn above the table, inside this component, so the band's doors can
   * narrow the list without the two sharing state through the screen. It
   * receives the narrowing function rather than the state: a door sets a
   * filter, and nothing else about the list is any of the band's business.
   */
  bandSlot?: (narrow: (status: string) => void) => ReactNode;
}>) {
  const t = useT();

  // Bound to the account, so switching company starts its own list rather than
  // carrying the previous one's page and filters.
  const fetchPage = useMemo(
    () =>
      async (
        query: ListQuery,
        cursor: string | null,
        signal?: AbortSignal,
        reach?: ListReach,
      ): Promise<ListPage<CompanyContact>> => {
        // The declared filters, named one by one rather than spread. `filters`
        // carries whatever the address holds, and the address is the reader's
        // to edit: a spread after the paging keys lets `?cursor=` or `?limit=`
        // from a pasted URL overwrite the ones this function just computed,
        // which breaks paging with a 422 the reader cannot explain.
        const { data, error } = await api.GET("/companies/{id}/contacts", {
          signal,
          params: {
            path: { id: companyId },
            query: {
              q: query.q || undefined,
              sort: (query.sort || undefined) as ContactSort,
              status: query.filters.status as ContactStatus,
              cursor: cursor || undefined,
              limit: listFetchLimit(query.perPage, reach),
            },
          },
        });
        // `throwProblem` returns never, so returning it is what tells the
        // compiler `data` is present below — an `if (error) { … }` block leaves
        // the pair unnarrowed and invites the non-null assertions this file
        // must not carry.
        if (error || !data) {
          return throwProblem(error);
        }
        return {
          data: data.data,
          page: {
            next_cursor: data.page.next_cursor ?? null,
            has_more: data.page.has_more,
          },
        };
      },
    [companyId],
  );

  const state = useListQuery<CompanyContact>({
    key: companyContactsListKey(companyId),
    // The server's own order, which is the recommendation. Naming a sort here
    // would make the page open on an alphabet and bury the contact who answered.
    initialSort: "",
    fetchPage,
  });

  // Which company's import is open: the tab is reused across companies, and a
  // drawer opened for one must not file contacts under the next.
  const [importingFor, setImportingFor] = useState<string>();

  const narrow = (status: string) => {
    state.setQuery((prev) => ({ ...prev, q: "", filters: { status } }));
  };

  return (
    <>
      <DomainContactsCallout companyId={companyId} />
      {bandSlot?.(narrow)}
      <ListTable
        customFieldsKind="contact"
        state={state}
        unit="unit.contacts"
        // The contacts screen keeps its own layout under the same unit.
        layoutKey="company-contacts"
        searchable
        showArchivedToggle={false}
        primaryAction={
          newContact ? (
            // Keyed by the company: the page is reused across companies, and
            // an open form must not file its contact under the last one.
            <NewContactAction
              key={companyId}
              company={{
                id: companyId,
                name: newContact.companyName,
                listKey: companyContactsListKey(companyId),
              }}
              primary
            />
          ) : undefined
        }
        action={
          newContact ? (
            <CompanyVCardImportAction
              onOpen={() => setImportingFor(companyId)}
            />
          ) : undefined
        }
        // The colleague-by-contact comparison, kept as the diagnostic it is
        // rather than a headline: it answers "where are we thin across the
        // team", which a reader asks after choosing somebody, not before.
        tools={<CoverageExplorer companyId={companyId} />}
        chips={[
          {
            key: "status",
            label: "co.contacts.filter.status",
            allLabel: "co.contacts.filter.statusAll",
            options: [
              { value: "waiting", label: "co.reach.waiting" },
              { value: "answered", label: "co.reach.answered" },
              { value: "no_reply", label: "co.reach.silent" },
              { value: "lapsed", label: "co.reach.lapsed" },
              { value: "untried", label: "co.reach.untried" },
            ],
          },
        ]}
        columns={[
          {
            key: "name",
            header: t("contacts.name"),
            cell: (contact: CompanyContact) => (
              <span>
                <strong>{contact.full_name}</strong>
                {contact.title && (
                  <span className="t-caption"> · {contact.title}</span>
                )}
              </span>
            ),
            sort: "name",
            fixed: true,
          },
          {
            key: "engagement",
            header: t("co.contacts.engagement"),
            cell: (contact: CompanyContact) => (
              <Badge tone={ENGAGEMENT_TONES[contact.engagement]}>
                {t(labelFor(ENGAGEMENT_LABELS, contact.engagement))}
              </Badge>
            ),
          },
          {
            key: "last_interaction",
            header: t("co.contacts.lastInteraction"),
            cell: (contact: CompanyContact) => <LastTouch contact={contact} />,
            sort: "last_interaction",
            numeric: true,
          },
          {
            key: "strength",
            header: t("co.contacts.strength"),
            cell: (contact: CompanyContact) => (
              <span>{bucketLabel(contact.strength.bucket, t)}</span>
            ),
            sort: "strength",
            numeric: true,
          },
        ]}
        rowKey={(contact: CompanyContact) => contact.contact_id}
        rowRoute={(contact: CompanyContact) => ({
          screen: "contacts",
          id: contact.contact_id,
        })}
      />
      {/* The count is of the whole roster, so it is true only under the
          whole roster: a search or a status narrows the rows above it. */}
      {isWholeRoster(state.query) && <HiddenRecordsFoot hidden={hidden} />}
      {/* Not in the head's action slot: a narrow viewport moves that slot into
          a menu, which would remount the drawer and lose its report. */}
      <VCardImportDrawer
        key={companyId}
        open={importingFor === companyId}
        onClose={() => setImportingFor(undefined)}
        companyId={companyId}
      />
    </>
  );
}

/**
 * LastTouch prints which way the conversation is owed, not just when it moved.
 *
 * A date alone cannot say that: "12 March" is the same string whether they
 * wrote or we did, and those are opposite next moves. The direction is the
 * fact worth the column.
 */
function LastTouch({ contact }: { readonly contact: CompanyContact }) {
  const t = useT();
  const { locale } = useLocale();
  const readerZone = useViewerZone();
  const last = lastWritten(contact);
  if (!last) {
    return <span>{t("co.contacts.neverInTouch")}</span>;
  }
  return (
    <span>
      {last.theyWrote ? t("co.contacts.theyWrote") : t("co.contacts.weWrote")}
      {` · ${activityDay(last.at, last.precision, locale, readerZone)}`}
    </span>
  );
}

/**
 * The newer of the two direction clocks, read by its own precision. Ours is
 * newer when it answers theirs, as contacts.EngagementOf reads it.
 */
function lastWritten(
  contact: CompanyContact,
): (ActivityMoment & { theyWrote: boolean }) | undefined {
  const inbound: ActivityMoment | undefined = contact.last_inbound_at
    ? {
        at: contact.last_inbound_at,
        precision: contact.last_inbound_precision ?? "instant",
      }
    : undefined;
  const outbound: ActivityMoment | undefined = contact.last_outbound_at
    ? {
        at: contact.last_outbound_at,
        precision: contact.last_outbound_precision ?? "instant",
      }
    : undefined;
  if (inbound && (!outbound || !activityAnswers(outbound, inbound))) {
    return { theyWrote: true, ...inbound };
  }
  return outbound && { theyWrote: false, ...outbound };
}

// isWholeRoster is whether the list shows every current employee the reader
// may see, with no search and no status narrowing it.
function isWholeRoster(query: ListQuery): boolean {
  return query.q === "" && !Object.values(query.filters).some(Boolean);
}
