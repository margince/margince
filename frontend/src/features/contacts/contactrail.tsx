import type { components } from "../../api/schema";
import { ConversationSuggestionsCard } from "../../components/conversationsuggestions";
import { CounterpartyHoldRow } from "../../components/counterparty-hold";
import { RecordCustomFields } from "../../components/recordcustomfields";
import { Badge } from "../../design-system/atoms";
import { Panel, PanelBody } from "../../design-system/panel";
import {
  type DetailSection,
  RecordDetails,
} from "../../design-system/recorddetails";
import { omitted, type SectionState } from "../../design-system/surfacestate";
import { useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { labelFor } from "../../lib/labelfor";
import { useListsAvailable, useRecordLists } from "../../lib/lists.queries";
import { navigate } from "../../lib/router";
import { useWriteRefusal } from "./contactactions";
import { ConsentMark, type ConsentRead } from "./contactconsentpanel";
import { ENTERED_BY, useContactAboutSections } from "./contactdetails";
import { ContactSourceReview } from "./contactsourcereview";
import "./contact360.css";

export type Contact360 = components["schemas"]["Contact360"];
type Contact = components["schemas"]["Contact"];
type RelationshipDirection = components["schemas"]["RelationshipDirection"];

// --- what this reader was allowed to read ----------------------------------

// A negative verdict must first prove it was allowed to look.
//
// The 360 answers a section the reader has no grant for by leaving it out and
// naming it in `sections_omitted`, so an absent field carries two opposite
// meanings — nothing was captured, or nothing was shown — and only the list
// tells them apart. This rail is the worst place in the product to get that
// wrong: its words are short verdicts ("One-sided", "Never", "Thin") that read
// as measured facts rather than as summaries, so a reader without an activity
// grant is told the contact has never written to them.
//
// So the list is read ONCE, into the sections this rail derives its words
// from, rather than as a check each verdict is trusted to remember — seven
// separate checks is the shape that left every one of them unwritten.
type Withheld = Readonly<{
  lastTouch: boolean;
  activities: boolean;
  commercial: boolean;
  nextMeeting: boolean;
  network: boolean;
  employments: boolean;
}>;

export function withheldSections(view: Contact360): Withheld {
  return {
    lastTouch: omitted(view, "last_touch"),
    activities: omitted(view, "activities"),
    commercial: omitted(view, "commercial"),
    nextMeeting: omitted(view, "next_meeting"),
    network: omitted(view, "network"),
    employments: omitted(view, "employments"),
  };
}

// The body state of a section whose sentence is a claim about the record.
// `empty` is the only state allowed to say there is none of something, so a
// withheld section keeps its place in the rail and says it is withheld instead
// of drawing as an account with nothing on it.
export function bodyState(withheld: boolean, count: number): SectionState {
  if (withheld) {
    return "withheld";
  }
  return count === 0 ? "empty" : "ready";
}

/** The left column: the contact's details tiers, each with its own Edit, then
 *  the lists the contact is on. */
export function ContactRail({
  view,
  consent,
  writeRefusalId,
  onMessage,
}: Readonly<{
  view: Contact360;
  consent: ConsentRead;
  writeRefusalId: string;
  onMessage?: (activityId: string) => void;
}>) {
  // Spoken only, under the id the Email verb points at.
  const writeRefusal = useWriteRefusal(view);
  const about = useContactAboutSections(
    view,
    <ConsentMark consent={consent} />,
    onMessage,
  );
  const listsOn = useListsAvailable();
  const reviews = view.privacy_source_reviews ?? [];
  const confirmedSource = view.privacy_confirmed_source;
  // Whether the source is settled qualifies who added the contact, so it is
  // that row's note.
  const sourceReview = (reviews.length > 0 || confirmedSource) && (
    <ContactSourceReview reviews={reviews} confirmed={confirmedSource} />
  );
  const sections = about.sections.map((section) =>
    section.key === "more" && sourceReview
      ? {
          ...section,
          rows: section.rows?.map((row) =>
            row.key === ENTERED_BY ? { ...row, note: sourceReview } : row,
          ),
        }
      : section,
  );
  // The lists read answers 404 while lists are switched off, so it is asked
  // only where they are on.
  return (
    <>
      {!view.contact.archived_at && (
        <ConversationSuggestionsCard
          key={view.contact.id}
          record={{ type: "contact", id: view.contact.id }}
        />
      )}
      {listsOn && !view.contact.archived_at ? (
        <ContactRailWithLists contactId={view.contact.id} sections={sections} />
      ) : (
        <RecordDetails sections={sections} />
      )}
      {writeRefusal && (
        <span id={writeRefusalId} className="sr-only">
          {writeRefusal}
        </span>
      )}
      <RecordCustomFields kind="contact" record={view.contact} />
      {about.element}
    </>
  );
}

function ContactRailWithLists({
  contactId,
  sections,
}: Readonly<{
  contactId: string;
  sections: readonly DetailSection[];
}>) {
  const lists = useRecordLists("contact", contactId).data?.data ?? [];
  const chips = lists.length > 0 && (
    <div className="pe-list-chips">
      {lists.map((list) => (
        <button
          key={list.id}
          type="button"
          className="link-button"
          onClick={() => navigate({ screen: "lists", id: list.id })}
        >
          <Badge>{list.name}</Badge>
        </button>
      ))}
    </div>
  );
  return <RecordDetails sections={sections} lists={chips || undefined} />;
}

// --- Keeping this correspondence private -------------------------------

// The hold control, in the rail's own section shape, drawn on Data & tools.
// Drawn for every contact with an address, held or not: a control that
// appeared only once a hold existed would leave a reader with no way to place
// the first one.
export function ContactHoldSection({ view }: Readonly<{ view: Contact360 }>) {
  const t = useT();
  const email = view.contact?.primary_email;
  if (!email) {
    return null;
  }
  return (
    <Panel title={t("hold.sectionTitle")}>
      <PanelBody>
        <CounterpartyHoldRow scope={{ address: email }} />
      </PanelBody>
    </Panel>
  );
}

// --- Details -----------------------------------------------------------

export function useContactReadOnlyReason(contact: Contact): string | undefined {
  const t = useT();
  if (contact.archived_at) {
    return t("contact.rail.archivedReadOnly");
  }
  return undefined;
}

// --- Relationship standing --------------------------------------------

// Which way the relationship runs, as a sentence. The server decides it by the
// rule the company roll-up and the colleague graph also use; the page only
// words it. A server that sent no reading words it as "none".
const DIRECTION_SENTENCE: Record<RelationshipDirection, MessageKey> = {
  two_way: "contact.standing.direction.twoWay",
  inbound_only: "contact.standing.direction.inboundOnly",
  outbound_only: "contact.standing.direction.outboundOnly",
  none: "contact.standing.direction.none",
};

export function directionSentence(
  view: Contact360,
  t: ReturnType<typeof useT>,
): string {
  return t(labelFor(DIRECTION_SENTENCE, view.relationship_direction ?? "none"));
}
