// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What the selected row is ABOUT, beside the queue.
//
// A row says why it is on the page. It cannot say what else is true of the
// contact or deal behind it — whether they have other open work, when anybody
// last spoke to them, what the account is worth — and a rep deciding how to
// answer needs that. Today the only way to see it is to leave the queue, which
// costs the reader their place in it.
//
// So the record's own 360 read is drawn beside the list. It is the SAME read
// the record page makes, not a second assembly of the same facts: a pane that
// composed its own view of a contact would be a second answer to "what do we
// know about them", and the two would drift.

import { DealSummary } from "../../components/dealsummary";
import { EntityRef } from "../../components/entityref";
import { WorkDetailFacts } from "../../components/workdetail";
import { Avatar } from "../../design-system/atoms";
import { type Fact, FactList } from "../../design-system/factlist";
import { Panel, PanelBody } from "../../design-system/panel";
import { SurfaceState } from "../../design-system/surfacestate";
import { useLocale, useT } from "../../i18n";
import { useViewerZone } from "../../lib/viewerzone";
import { useContact360 } from "../contacts/contact360";
import { NoticeDuty } from "../privacy/noticeduty";
import { lastTouch } from "./worklist.lasttouch";
import { ConversationPanel } from "./worklist.pane.conversation";
import { DealPanel } from "./worklist.pane.deal";
import type { WorklistItem } from "./worklist.queries";
import { WorklistWhy } from "./worklist.why";

// The pane, for whichever record the selected row is about.
//
// Why the row is here comes first, for every row. Then what a reader needs to
// act without leaving: the messages behind it, who it is with, and the deal.
// Each is the record's own read, never a second assembly of the same facts.
export function WorklistPane({
  item,
  answer = false,
}: Readonly<{ item: WorklistItem; answer?: boolean }>) {
  const subject = item.subject;
  const contactId = paneContactId(item);
  const dealId = subject?.type === "deal" ? subject.id : undefined;
  const messageId = item.email_summary?.activity_id;
  return (
    <>
      {/* A privacy-notice duty draws what it is and how to discharge it. The
          row alone says a deadline and nothing a reader can act on. */}
      {item.source === "notice_case" && contactId ? (
        <NoticeDuty item={item} contactId={contactId} />
      ) : (
        <WorklistWhy item={item} answer={answer} />
      )}
      {messageId && <ConversationPanel activityId={messageId} />}
      {contactId && (
        <ContactContext
          id={contactId}
          label={
            subject?.type === "contact" ? subject.label : item.contact?.label
          }
        />
      )}
      {dealId && <DealPanel id={dealId} label={subject?.label} />}
    </>
  );
}

/** What a reader needs to answer the row, for a pane that already names its record. */
export function PaneFacts({ item }: Readonly<{ item: WorklistItem }>) {
  const contactId = paneContactId(item);
  const dealId = item.subject?.type === "deal" ? item.subject.id : undefined;
  if (!contactId && !dealId) return null;
  return (
    <WorkDetailFacts>
      {contactId && <ContactRead id={contactId} headed />}
      {dealId && (
        <DealSummary id={dealId} pane={{ amountShown: false, more: [] }} />
      )}
    </WorkDetailFacts>
  );
}

// The contact a row is with: its subject, or the party a deal row names.
function paneContactId(item: WorklistItem): string | undefined {
  return item.subject?.type === "contact" ? item.subject.id : item.contact?.id;
}

// One contact's context: who they are, and what else is open with them.
//
// The TITLE is the contact, and it is a link to their record — a pane naming
// somebody a rep is about to write to had their name as dead text, so the one
// obvious way to the whole relationship was to go back to the row and find its
// own link. `EntityRef` is handed the name the row already carried, so the
// link costs no lookup; the avatar rides beside it because a face is how a rep
// recognises whose day they are in before they read a word.
function ContactContext({
  id,
  label,
}: Readonly<{ id: string; label?: string }>) {
  const t = useT();
  const view = useContact360(id);
  // The row's own label first, the record's full name once it lands: the pane
  // draws its head before the read answers, and a title that changed from a
  // generic word to a name would move the reader's eye for nothing. A contact
  // with neither is unnameable rather than unlinkable, so the generic title
  // stands and no link is drawn round it.
  //
  // `contact` is required on the wire, so an answer without it is version skew
  // rather than a state the server means — and the honest fallback for a NAME
  // is the generic title, not a page that stops drawing. The board beside this
  // reads a missing count the same way and for the same reason.
  const name = label ?? view.data?.contact?.full_name;
  return (
    <Panel
      title={
        name ? (
          <span className="worklist-pane-head">
            <Avatar name={name} identity={id} />
            <EntityRef kind="contact" id={id} name={name} />
          </span>
        ) : (
          t("worklist.pane.title")
        )
      }
    >
      <PanelBody>
        <ContactRead id={id} />
      </PanelBody>
    </Panel>
  );
}

function ContactRead({
  id,
  headed = false,
}: Readonly<{ id: string; headed?: boolean }>) {
  const t = useT();
  const view = useContact360(id);
  const state = view.isPending
    ? "loading"
    : view.isError
      ? "failed"
      : ("ready" as const);
  return (
    <SurfaceState
      state={state}
      emptyLabel={t("worklist.pane.nothing")}
      loadingLabel={t("worklist.pane.loading")}
      detail={{ onRetry: () => void view.refetch() }}
    >
      {view.data && <ContactFacts view={view.data} headed={headed} />}
    </SurfaceState>
  );
}

// The facts a rep answering this row would otherwise open a second page for.
//
// Deliberately few, and chosen for the question the queue leaves open: a row
// says a customer is waiting, and what it cannot say is how long the silence
// has run in BOTH directions. A rep who last wrote yesterday answers
// differently from one who has not written since March.
//
// Who they work for and what they do are the other two, and they are here
// because the READ already carries them — `contact.employer` and
// `contact.title` come with the 360 the pane is drawing anyway, so naming them
// costs no request. Both are DROPPED when absent rather than drawn blank: an
// absent employer is not "works nowhere", it is also the answer for a reader
// with no grant on relationship edges, and a row saying nothing claims we know
// it and it is empty.
//
// A pane that reproduced the record page would be the record page in a
// narrower column, and the reader who wanted that has the title's own link.
function ContactFacts({
  view,
  headed,
}: Readonly<{
  view: NonNullable<ReturnType<typeof useContact360>["data"]>;
  /** The pane's head names the company already, and the facts are its grid. */
  headed: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  // Both come off `contact`, which is required on the wire — so an answer
  // without it is version skew, and the two facts it carries are simply
  // absent. Absent is already this list's ordinary case: a row is dropped
  // rather than drawn blank.
  const employer = view.contact?.employer;
  const role = view.contact?.title;
  // Required on the wire; an answer without it is version skew, read as a
  // record with nothing withheld rather than as one with nothing to say.
  const withheld = (view.sections_omitted ?? []).includes("last_touch");
  const facts: Fact[] = [
    ...lastTouch(
      { holder: "contact", moments: withheld ? undefined : view },
      t,
      locale,
      zone,
    ).map((fact) => ({
      key: fact.term,
      term: fact.term,
      value: fact.value,
    })),
    // The company is a LINK, for the reason the contact's name is: a rep
    // deciding how to answer often needs the account rather than the contact,
    // and the name is already resolved on this read.
    ...(employer && !headed
      ? [
          {
            key: "company",
            term: t("worklist.pane.company"),
            value: (
              <EntityRef
                kind="company"
                id={employer.company_id}
                name={employer.company_name}
              />
            ),
          },
        ]
      : []),
    ...(role
      ? [
          {
            key: "role",
            term: t("worklist.pane.role"),
            value: role,
          },
        ]
      : []),
  ];
  return <FactList grid={headed} facts={facts} />;
}
