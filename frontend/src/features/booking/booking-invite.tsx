import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { useActivityGate } from "../../components/activitygate";
import { Breadcrumb } from "../../design-system/breadcrumb";
import { ChoiceList } from "../../design-system/choicelist";
import { ErrorLine } from "../../design-system/errorline";
import { Heading } from "../../design-system/heading";
import { IconAction } from "../../design-system/iconaction";
import { X } from "../../design-system/icons";
import { useT } from "../../i18n";
import { contactQuery } from "../../lib/contact.queries";
import { closeOnto } from "../../lib/navigatefrom";
import { unwrap } from "../../lib/problem";
import { useSchedulingProfile } from "../../lib/scheduling-profile-query";
import { useUrlParams } from "../../lib/urlstate";
import { useViewerZone } from "../../lib/viewerzone";
import { useBookingCalendar } from "./booking-calendar-state";
import {
  BookingBlocked,
  type BookingMode,
  BookingPicker,
  type BookingSlot,
  overlapsAPick,
} from "./booking-picker";
import { type BookingEdit, BookingReview } from "./booking-review";
import { useWorkingHours } from "./working-hours";

type Contact = components["schemas"]["Contact"];

type Edits = Readonly<{
  contact?: { id: string; name: string };
  attendee?: string;
  subject?: string;
  location?: string;
  description?: string;
  video?: boolean;
  duration?: number;
}>;

export function BookingInviteScreen({
  contactId,
}: Readonly<{ contactId?: string }>) {
  const t = useT();
  // A signed-in host starts from their own zone.
  const readerZone = useViewerZone();
  const [zone, setZone] = useState(readerZone);
  const [mode, setMode] = useState<BookingMode>("propose");
  const [picks, setPicks] = useState<BookingSlot[]>([]);
  const [edits, setEdits] = useState<Edits>({});
  const [from, setFrom] = useState(() => new Date().toISOString());
  const [searchAhead, setSearchAhead] = useState(false);
  const hours = useWorkingHours(true);
  const profile = useSchedulingProfile({ refreshOnReturn: true });
  const selectedId = edits.contact?.id ?? contactId ?? "";
  const contact = useQuery({
    ...contactQuery(selectedId || undefined),
    enabled: !!selectedId,
  });
  const activity = useActivityGate(
    "contact",
    contact.isError ? null : (contact.data ?? null),
  );
  const saved = profile.data;
  const provider = saved?.provider ?? "";
  const { ready, connections } = useBookingCalendar(provider, false);
  const settled = !profile.isPending && !connections.isPending;
  const name = contact.data?.full_name;
  const [params] = useUrlParams();
  const draft = {
    ...bookingDraft(edits, contact.data, saved, selectedId, t),
    dealId:
      selectedId === contactId ? (params.get("deal") ?? undefined) : undefined,
    replyToActivityId: params.get("activity") ?? undefined,
  };
  const edit = (change: BookingEdit) =>
    setEdits((current) => ({
      ...current,
      ...change,
      ...(change.contact ? { attendee: undefined } : {}),
    }));
  const pick = (slot: BookingSlot) =>
    setPicks((current) => togglePick(current, slot, mode));
  const back = () =>
    closeOnto(
      contactId
        ? { screen: "contacts", id: contactId, id2: "meetings" }
        : { screen: "home" },
    );
  return (
    <div className="book-page">
      <BookingHead
        contactId={selectedId || undefined}
        name={name}
        onClose={back}
      />
      <ErrorLine error={profile.error} />
      <ErrorLine error={contact.error} />
      <ChoiceList
        legend={t("scheduling.method")}
        hideLegend
        layout="cards"
        value={mode}
        onChange={(next) => {
          setMode(next);
          if (next === "invite") setPicks((current) => current.slice(0, 1));
        }}
        choices={[
          {
            value: "propose",
            label: t("scheduling.propose"),
            description: t("scheduling.proposeHelp"),
          },
          {
            value: "invite",
            label: t("scheduling.invite"),
            description: t("scheduling.inviteHelp"),
          },
          {
            value: "link",
            label: t("scheduling.sharePersonal"),
            description: t("scheduling.linkHelp"),
          },
        ]}
      />
      <div className="book-compose">
        {/* Every mode keeps the week on screen, a personal link as the times
            the guest will choose from, so changing mode never reflows the page. */}
        {settled && !ready ? (
          <BookingBlocked />
        ) : (
          <BookingPicker
            mode={mode}
            configured={settled && ready}
            profile={saved}
            hours={hours}
            zone={zone}
            onZone={setZone}
            duration={draft.duration}
            onDuration={(duration) => {
              setEdits((current) => ({ ...current, duration }));
              setPicks([]);
            }}
            from={from}
            onFrom={setFrom}
            searchAhead={searchAhead}
            onSearchAhead={setSearchAhead}
            picks={picks}
            onPick={pick}
          />
        )}
        <BookingReview
          contactPending={activity.pending}
          contactRefusal={
            activity.refusalKey ? t(activity.refusalKey) : undefined
          }
          mode={mode}
          draft={draft}
          onEdit={edit}
          picks={picks}
          onRemovePick={(slot) =>
            setPicks((current) => current.filter((p) => p.start !== slot.start))
          }
          configured={settled && ready}
          zone={zone}
          searchContacts={searchBookingContacts}
        />
      </div>
    </div>
  );
}

// A proposal offers up to three times and an invite one. A pick toggles
// within the mode's bound rather than silently growing past it. A time that
// shares minutes with a pick offers that pick twice, so it is refused.
export function togglePick(
  current: readonly BookingSlot[],
  slot: BookingSlot,
  mode: BookingMode,
): BookingSlot[] {
  if (current.some((option) => option.start === slot.start))
    return current.filter((option) => option.start !== slot.start);
  if (mode === "invite") return [slot];
  if (overlapsAPick(current, slot)) return [...current];
  return current.length < 3 ? [...current, slot] : [...current];
}

function bookingDraft(
  edits: Edits,
  contact: Contact | undefined,
  saved: components["schemas"]["SchedulingProfile"] | undefined,
  contactId: string,
  t: ReturnType<typeof useT>,
) {
  return {
    contactId,
    contactName: edits.contact?.name ?? contact?.full_name,
    attendee: edits.attendee ?? bookingRecipient(contact),
    subject: edits.subject ?? saved?.title ?? t("scheduling.defaultSubject"),
    location: edits.location ?? saved?.location ?? "",
    description: edits.description ?? "",
    duration: edits.duration ?? saved?.duration_minutes ?? 30,
    video: edits.video ?? saved?.video_call ?? true,
    provider: saved?.provider ?? "",
  };
}

function BookingHead({
  contactId,
  name,
  onClose,
}: Readonly<{ contactId?: string; name?: string; onClose: () => void }>) {
  const t = useT();
  return (
    <header className="book-heading">
      <div className="book-form">
        {contactId && name && (
          <Breadcrumb
            label={t("scheduling.new")}
            items={[
              { label: t("nav.contacts"), href: "#/contacts" },
              { label: name, href: `#/contacts/${contactId}/meetings` },
              { label: t("scheduling.new") },
            ]}
          />
        )}
        <Heading as="h1" size="large">
          {name ? t("scheduling.bookWith", { name }) : t("scheduling.new")}
        </Heading>
      </div>
      <IconAction
        label={t("common.close")}
        icon={<X aria-hidden />}
        onClick={onClose}
      />
    </header>
  );
}

// The address the server chose, and no rule of our own.
//
// It is null when every address is archived, so a fallback that read the only
// entry in `emails` would invite an address somebody retired. The server's rule
// skips those, and it is the rule the contact page shows.
function bookingRecipient(contact?: Contact) {
  return contact?.primary_email ?? "";
}

async function searchBookingContacts(q: string) {
  const data = unwrap(
    await api.GET("/search", {
      params: { query: { q, limit: 10 } },
    }),
  );
  return data.data
    .filter((hit) => hit.type === "contact")
    .map((hit) => ({ id: hit.id, name: hit.title ?? hit.id }));
}
