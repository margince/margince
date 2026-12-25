// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// What a reader needs to answer the row, as the pane's facts: the last contact
// each way and the role of who it is with, and the deal's own figures.
//
// Each comes from the record's own read, never a second assembly of the same
// facts, which would be a second answer to "what do we know about them".

import { DealSummary } from "../../components/dealsummary";
import { useItemNames } from "../../components/itemhead";
import { WorkDetailFacts } from "../../components/workdetail";
import { type Fact, FactList } from "../../design-system/factlist";
import { SurfaceState } from "../../design-system/surfacestate";
import { useLocale, useT } from "../../i18n";
import { useViewerZone } from "../../lib/viewerzone";
import { useContact360 } from "../contacts/contact360";
import { NoticeDuty } from "../privacy/noticeduty";
import { type HeldTouch, lastTouch } from "./worklist.lasttouch";
import type { WorklistItem } from "./worklist.queries";

/** The facts, each once. `quiet` leaves out the silence the line above counts. */
export function PaneFacts({
  item,
  quiet = false,
}: Readonly<{ item: WorklistItem; quiet?: boolean }>) {
  const contactId = paneContactId(item);
  const headed = useItemNames(item).dealId !== undefined;
  const dealId = item.subject?.type === "deal" ? item.subject.id : undefined;
  const company = contactId ? undefined : item.company?.touch;
  if (!contactId && !dealId && !company) return null;
  return (
    <WorkDetailFacts>
      {contactId && <ContactRead id={contactId} item={item} />}
      {company && (
        <TouchFacts touch={{ holder: "company", moments: company }} />
      )}
      {dealId && (
        <DealSummary
          id={dealId}
          pane={{
            shown: [
              ...(headed ? (["value"] as const) : []),
              ...(quiet ? (["last"] as const) : []),
            ],
            named: !item.subject?.label,
            more: [],
          }}
        />
      )}
    </WorkDetailFacts>
  );
}

/** A privacy duty: what it is, how to discharge it, what it rests on, then its contact. */
export function DutyPane({
  item,
  contactId,
}: Readonly<{ item: WorklistItem; contactId: string }>) {
  return (
    <NoticeDuty
      item={item}
      contactId={contactId}
      facts={<ContactRead id={contactId} item={item} />}
    />
  );
}

/** The contact a row is with: its subject, or the party a deal row names. */
export function paneContactId(item: WorklistItem): string | undefined {
  return item.subject?.type === "contact" ? item.subject.id : item.contact?.id;
}

/** The contact's facts. What the row already carries stands before the read and without it. */
function ContactRead({
  id,
  item,
}: Readonly<{ id: string; item: WorklistItem }>) {
  const t = useT();
  const view = useContact360(id);
  const served = item.contact?.id === id ? item.contact.touch : undefined;
  const state = view.isPending
    ? "loading"
    : view.isError
      ? "failed"
      : ("ready" as const);
  return (
    <>
      {!view.data && served && (
        <TouchFacts touch={{ holder: "contact", moments: served }} />
      )}
      {!(view.isPending && served) && (
        <SurfaceState
          state={state}
          emptyLabel={t("worklist.pane.nothing")}
          loadingLabel={t("worklist.pane.loading")}
          detail={{ onRetry: () => void view.refetch() }}
        >
          {view.data && <ContactFacts view={view.data} />}
        </SurfaceState>
      )}
    </>
  );
}

function useTouchFacts(touch: HeldTouch): Fact[] {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  return lastTouch(touch, t, locale, zone).map(({ term, value }) => ({
    key: term,
    term,
    value,
  }));
}

function TouchFacts({ touch }: Readonly<{ touch: HeldTouch }>) {
  return <FactList grid facts={useTouchFacts(touch)} />;
}

// The role is dropped when absent rather than drawn blank: an absent one is
// also the answer for a reader whose grant does not reach it.
function ContactFacts({
  view,
}: Readonly<{ view: NonNullable<ReturnType<typeof useContact360>["data"]> }>) {
  const t = useT();
  // Required on the wire; an answer without it is version skew, read as a
  // record with nothing withheld rather than as one with nothing to say.
  const withheld = (view.sections_omitted ?? []).includes("last_touch");
  const touch = useTouchFacts({
    holder: "contact",
    moments: withheld ? undefined : view,
  });
  const role = view.contact?.title;
  const facts: Fact[] = role
    ? [...touch, { key: "role", term: t("worklist.pane.role"), value: role }]
    : touch;
  return <FactList grid facts={facts} />;
}
