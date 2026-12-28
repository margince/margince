// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useCallback, useId, useMemo, useState } from "react";
import type { components } from "../../api/schema";
import type { ActivityGate } from "../../components/activitygate";
import { ExtensionEntries } from "../../components/extensionentries";
import { LogActivityAction } from "../../components/logactivity.action";
import { searchBookableContacts } from "../../components/meetingattendees";
import { RecordMessenger } from "../../components/messenger/recordmessenger";
import { EmailVerb } from "../../components/recordemail";
import { ActionGlyph } from "../../design-system/actionicons";
import { IconAction, VerbWord } from "../../design-system/iconaction";
import {
  ListPopover,
  type ListPopoverOption,
} from "../../design-system/listpopover";
import { useTooltip } from "../../design-system/tooltip";
import { useT } from "../../i18n";
import { HostedCompose } from "../../lib/channelreply";
import { navigate } from "../../lib/router";
import { useShortcut } from "../../lib/shortcuts";

// The account header's verbs, in the design's order. First the two that reach
// the account (write, meet), then Log, then the overflow menu
// (CompanyActionBadges), which holds Add task.
// No Call verb: the account's own number dials from its details.
//
// An archived account's verbs stay, refused, and point at the page's sentence
// about the archive. A verb this reader may not use is left out.
//
// Named apart from companyactions.tsx, which is the account's own verbs (a
// new deal, a new project born on it) rather than the header's.

type Company = components["schemas"]["Company"];
type Company360 = components["schemas"]["Company360"];

// Which of LogActivityAction's two forms the drawer opens on: log what
// happened, or set what happens next. The page owns it, not two separate
// LogActivityAction mounts. ContactActivityDrawer in contactpage.drawers.tsx
// keeps the same one-drawer-two-doors shape for the same pair. It is exported
// because the daily brief's leading card opens the same drawer. So a rep who
// logs from the card and one who logs from the header meet one drawer.
export type ActivityDrawer = "log" | "task" | null;

export function CompanyHeaderActions({
  company,
  composerOpen,
  onComposerOpen,
  drawer,
  onDrawer,
  archivedReasonId,
  activity,
  view,
}: Readonly<{
  company: Company;
  // The 360 the page already holds: its ranked roster is what Book a meeting
  // opens on, so the reader picks a contact without recalling a name.
  view?: Company360;
  // The composer's open state belongs to the PAGE, not to this strip: the
  // drawer opens into the right rail's column, so the rail has to know it is
  // open in order to stand down.
  composerOpen: boolean;
  onComposerOpen: (open: boolean) => void;
  // The log/task drawer's own open state, on the same rule as the composer's:
  // the daily brief's leading card opens it too, off this strip, so the page
  // holds it rather than this component holding a copy the brief cannot reach.
  drawer: ActivityDrawer;
  onDrawer: (next: ActivityDrawer) => void;
  // The sentence the caller states once for the whole action strip. Both
  // groups in it refuse for the same reason on an archived record, so the
  // reason is the page's to say, not this component's to mint a second copy of.
  archivedReasonId?: string;
  // The page's activity gate, which the overflow menu's Add task reads too.
  activity: ActivityGate;
}>) {
  const t = useT();
  const ownReasonId = useId();
  const reasonId = archivedReasonId ?? ownReasonId;
  const archived = company.archived_at ? reasonId : undefined;
  // The page states the archive itself; a strip drawn without it says it here.
  const ownArchived =
    archived && !archivedReasonId ? t("record.archivedReadOnly") : undefined;
  const logOffered = archived !== undefined || !activity.refusalKey;
  const logPending = !archived && activity.pending;
  const logOpen = logOffered && !logPending && !archived;
  const logKeys = useShortcut(
    "record.logActivity",
    () => onDrawer("log"),
    logOpen,
  );
  const writeKeys = useShortcut(
    "record.writeEmail",
    () => onComposerOpen(true),
    logOpen,
  );
  return (
    <>
      {ownArchived && (
        <p className="t-caption" id={ownReasonId}>
          {ownArchived}
        </p>
      )}
      {logOffered && (
        <CompanyWriteEmail
          company={company}
          open={composerOpen}
          onOpen={onComposerOpen}
          disabledReasonId={archived}
          reasonTip={ownArchived}
          disabled={logPending}
          keyShortcuts={writeKeys}
        />
      )}
      <RecordMessenger
        recordType="company"
        recordId={company.id}
        name={company.display_name}
        disabled={Boolean(company.archived_at)}
        reasonId={archived}
      />
      {logOffered && (
        <>
          <CompanyBookMeeting
            companyId={company.id}
            view={view}
            allowed={!logPending && !archived}
            pending={logPending}
            reasonId={archived}
            reasonTip={ownArchived}
          />
          <IconAction
            label={t("log.title")}
            word={t("record.verb.log")}
            action="logActivity"
            disabled={logPending}
            reasonId={archived}
            reasonTip={ownArchived}
            keyShortcuts={logKeys}
            onClick={() => onDrawer("log")}
          />
        </>
      )}
      <ExtensionEntries
        slot="record_header.company"
        record={{ type: "company", id: company.id }}
      />
      <ExtensionEntries slot="record_mark.company" />
      {drawer && (
        <LogActivityAction
          entityType="company"
          entityId={company.id}
          askedKind={drawer === "task" ? "task" : undefined}
          openOnMount
          onClose={() => onDrawer(null)}
        />
      )}
    </>
  );
}

// How many contacts the booking picker opens on. Past these, typing searches
// every contact the company has.
const OPENING_CONTACTS = 5;

// The contacts the picker opens on: those this reader may book with, the best
// route in first, then by the 360's ranking. Undefined while the 360 is unread.
// Undefined too when none on its page is bookable, so the search reads further.
export function openingContacts(
  view: Company360 | undefined,
): readonly ListPopoverOption[] | undefined {
  const roster = view?.contacts?.data;
  if (!roster) {
    return undefined;
  }
  const wayIn = view?.strength?.contributor_contact_id;
  const isWayIn = (row: (typeof roster)[number]) =>
    Number(row.contact_id === wayIn);
  const bookable = roster.filter((row) => row.attachable === true);
  if (bookable.length === 0) {
    return undefined;
  }
  return bookable
    .sort((a, b) => isWayIn(b) - isWayIn(a))
    .slice(0, OPENING_CONTACTS)
    .map((row) => ({
      id: row.contact_id,
      name: row.full_name,
      hint: row.title ?? row.provider_title ?? undefined,
    }));
}

// CompanyBookMeeting books with a contact, so the account first asks which
// one, then hands over to that contact's own booking screen. The picker is
// drawn only once `/me` allows it, so a refusal that lands late also closes it.
function CompanyBookMeeting({
  companyId,
  view,
  allowed,
  pending,
  reasonId,
  reasonTip,
}: Readonly<{
  companyId: string;
  view?: Company360;
  allowed: boolean;
  pending: boolean;
  reasonId?: string;
  /** The sentence `reasonId` names, for the verb's tooltip. */
  reasonTip?: string;
}>) {
  const t = useT();
  const opening = useMemo(() => openingContacts(view), [view]);
  // An empty box answers from the roster in hand; before the 360 lands it
  // asks the server for the company's contacts instead.
  const search = useCallback(
    (term: string) =>
      term === "" && opening
        ? Promise.resolve(opening)
        : searchBookableContacts(companyId, term),
    [companyId, opening],
  );
  const name = t("scheduling.bookContact");
  const { ref, trigger, tip } = useTooltip<HTMLSpanElement>(name);
  if (!allowed) {
    return (
      <IconAction
        label={name}
        word={t("record.verb.meet")}
        action="bookMeeting"
        disabled={pending}
        reasonId={reasonId}
        reasonTip={reasonTip}
      />
    );
  }
  // The picker's face is a bare glyph, so its anchor shows the verb's name.
  return (
    <span ref={ref} {...trigger}>
      <ListPopover
        label={
          <>
            <ActionGlyph action="bookMeeting" />
            <VerbWord word={t("record.verb.meet")} label={name} />
          </>
        }
        title={name}
        searchLabel={t("scheduling.bookPickContact")}
        search={search}
        listOnOpen
        none={t("scheduling.bookNobody")}
        empty={t("scheduling.bookNoMatch")}
        onPick={(contact, done) => {
          done();
          navigate({ screen: "book", id: `contact-${contact.id}` });
        }}
      />
      {tip}
    </span>
  );
}

// CompanyWriteEmail opens the composer with no anchor. The modal owns the
// send, the consent gate and the refusal vocabulary; this owns only whether
// the surface is offered and the open/close state, so the account-started
// and reply surfaces stay one component.
function CompanyWriteEmail({
  company,
  open,
  onOpen,
  disabledReasonId,
  reasonTip,
  disabled,
  keyShortcuts,
}: Readonly<{
  company: Company;
  open: boolean;
  onOpen: (open: boolean) => void;
  disabledReasonId?: string;
  reasonTip?: string;
  disabled?: boolean;
  keyShortcuts?: string;
}>) {
  // Whether the verb has ever been pressed. `open` belongs to the page, so
  // this is the composer's own memory of having been asked for.
  const [everOpened, setEverOpened] = useState(open);
  if (open && !everOpened) {
    setEverOpened(true);
  }
  return (
    <>
      {/* The shared Email verb: icon-only with its name on hover, the same
          control every record header draws, found by its place and its word. */}
      <EmailVerb
        disabled={disabled}
        reasonId={disabledReasonId}
        reasonTip={reasonTip}
        keyShortcuts={keyShortcuts}
        onClick={() => onOpen(true)}
      />
      {/* Not drawn until the verb has been pressed once, and mounted from
          then on. A composer mounted with the record would read on every
          render of a page nobody is writing from; one unmounted the moment it
          closes has no frame left to animate out on. */}
      {everOpened && (
        // Keyed by the record, so navigating to another company while the
        // composer is open remounts it rather than re-pointing it. Without
        // the key the form keeps the text written for the previous account
        // while the links payload follows the new one.
        <HostedCompose
          key={company.id}
          entityType="company"
          entityId={company.id}
          open={open}
          onClose={() => onOpen(false)}
        />
      )}
    </>
  );
}
