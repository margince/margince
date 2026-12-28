// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { ReactNode } from "react";
import {
  type ActivityGate,
  useActivityGate,
} from "../../components/activitygate";
import { AddToShortlistAction } from "../../components/addtoshortlist";
import { CopyRecordLink } from "../../components/copyrecordlink";
import { ExtensionEntries } from "../../components/extensionentries";
import { EmailVerb } from "../../components/recordemail";
import { ShareAction } from "../../components/share";
import { Button } from "../../design-system/atoms";
import { IconAction } from "../../design-system/iconaction";
import { MenuGroup, OverflowMenu } from "../../design-system/overflowmenu";
import { useT } from "../../i18n";
import { useCanWriteRecord } from "../../lib/capability";
import type { Transport, TransportSource } from "../../lib/contacttransports";
import {
  hasUnreadableChat,
  primaryTransportAction,
  useTransports,
} from "../../lib/contacttransports";
import { navigate } from "../../lib/router";
import { useShortcut } from "../../lib/shortcuts";
import { openContactTab } from "../../lib/worklist.return";
import { ImportActivitiesAction } from "./contactimportaction";
import { ContactRecordActions } from "./contactrecordactions";

// The header's verbs on the contact record page (contactpage.tsx): writing,
// meeting, logging, and the menu. A number dials from the contact's details.

// Why writing to the contact is refused, or undefined when it is not. Only
// reachability refuses it: with nowhere to write to, a send could only fail.
// Consent is the composer's to ask: it is decided per purpose, and the purpose
// belongs to the message. contactpage.test.tsx holds this ("opens the composer
// even where no purpose currently permits writing"). A chat the reader may not
// read is named, since "no thread" would be false.
function writeRefusal(
  view: TransportSource,
  transports: readonly Transport[],
  t: ReturnType<typeof useT>,
): string | undefined {
  if (transports.length > 0) return undefined;
  return t(
    hasUnreadableChat(view)
      ? "contact.action.noReadableChat"
      : "contact.action.noTransport",
  );
}

// The archive's sentence outranks a refusal to write. A refusal the page
// states elsewhere is pointed at; otherwise the verb's own tip states it.
function emailReasons(
  state: Readonly<{
    archived?: string;
    refusal?: string;
    writeRefusalId?: string;
  }>,
) {
  const { archived, refusal, writeRefusalId } = state;
  if (archived) return { reasonId: archived };
  if (!refusal) return {};
  if (writeRefusalId) return { reasonId: writeRefusalId, reasonTip: refusal };
  return { reason: refusal, reasonTip: refusal };
}

/** Why the Email verb may not be pressed, for the page's footnote. */
export function useWriteRefusal(view: TransportSource): string | undefined {
  const t = useT();
  return writeRefusal(view, useTransports(view), t);
}

// The header's verbs. None of them is filled: the move worth doing is the one
// the call names, and that one carries the colour.
export function ContactActions({
  view,
  contactId,
  onWrite,
  onResearch,
  onLogActivity,
  onAddTask,
  activity,
  writeRefusalId,
  refusedReasonId,
}: Readonly<{
  view: TransportSource;
  contactId: string;
  onWrite: () => void;
  onResearch: () => void;
  onLogActivity: () => void;
  onAddTask: () => void;
  // The page's gate. A host that passes none (the archived page, whose own
  // sentence refuses every verb) gets its own.
  activity?: ActivityGate;
  // Where the page states why Email is refused, when it does. Absent, the
  // verb's tip alone states it.
  writeRefusalId?: string;
  // The page's one sentence about why this contact takes no changes, while
  // it does not. The verbs that write the RECORD — edit, merge, archive and
  // the grant Share asserts — are the ones refused by it; logging and mail
  // are activity writes with gates of their own.
  refusedReasonId?: string;
}>): ReactNode {
  const t = useT();
  const ownGate = useActivityGate("contact", view.contact);
  const gate = activity ?? ownGate;
  // An archived contact keeps its verbs, refused by the page's one sentence
  // about the archive. A verb this reader may not use is left out.
  const archived = view.contact.archived_at ? refusedReasonId : undefined;
  const logOffered = Boolean(archived) || !gate.refusalKey;
  // Booking names no deal to file on, so it needs the attach right Log may do without.
  const meetOffered = Boolean(archived) || !ownGate.refusalKey;
  const recordOffered =
    useCanWriteRecord("contact", view.contact) || Boolean(archived);
  const logPending = !archived && gate.pending;
  // Read here so the button NAMES what pressing it does, from the same
  // reachability the composer resolves.
  const transports = useTransports(view);
  const write = primaryTransportAction(transports, t);
  const refusal = writeRefusal(view, transports, t);
  const logOpen = logOffered && !logPending && !archived;
  const logKeys = useShortcut("record.logActivity", onLogActivity, logOpen);
  const taskKeys = useShortcut("record.addTask", onAddTask, logOpen);
  const writeKeys = useShortcut(
    "record.writeEmail",
    onWrite,
    logOpen && !refusal,
  );
  return (
    <>
      {logOffered && (
        <EmailVerb
          label={write.label}
          action={write.action}
          disabled={logPending}
          {...emailReasons({ archived, refusal, writeRefusalId })}
          onClick={onWrite}
          word={write.word}
          keyShortcuts={writeKeys}
        />
      )}
      {/* A CRM a rep cannot write a meeting into is a CRM that only reads.
          Meet books, as on every record; Log is the standing way to record
          one that happened. */}
      {meetOffered && (
        <IconAction
          label={t("scheduling.bookContact")}
          word={t("record.verb.meet")}
          action="bookMeeting"
          disabled={logPending}
          reasonId={archived}
          onClick={() =>
            navigate({ screen: "book", id: `contact-${contactId}` })
          }
        />
      )}
      {logOffered && (
        <IconAction
          label={t("log.title")}
          word={t("record.verb.log")}
          action="logActivity"
          disabled={logPending}
          reasonId={archived}
          keyShortcuts={logKeys}
          onClick={onLogActivity}
        />
      )}
      <ExtensionEntries
        slot="record_header.contact"
        record={{ type: "contact", id: contactId }}
      />
      <ExtensionEntries slot="record_mark.contact" />
      {/* Every secondary verb, behind one control. A header that put edit,
          merge and archive beside the daily verbs made the destructive one as
          easy to reach as the routine one, and read as a toolbar rather than
          as a record with something to do.

          Research is here because a magnifier reads as "search" and this verb
          is not search, and the timeline gets the honest name the product
          already uses for it everywhere else. */}
      <OverflowMenu
        label={t("record.moreActions")}
        word={t("record.verb.more")}
        glyphs="action"
      >
        <MenuGroup>
          {/* First in the menu: the most frequent verb here. Files the task
              against THIS record, in the same form Log activity opens. */}
          {logOffered && (
            <Button
              action="addTask"
              disabled={logPending}
              reasonId={archived}
              onClick={onAddTask}
              aria-keyshortcuts={taskKeys}
            >
              {t("log.addTask")}
            </Button>
          )}
          {logOffered && (
            <ImportActivitiesAction contactId={contactId} reasonId={archived} />
          )}
        </MenuGroup>
        <MenuGroup>
          {recordOffered && (
            <ShareAction
              recordType="contact"
              recordId={contactId}
              disabledReasonId={refusedReasonId}
            />
          )}
          <CopyRecordLink route={{ screen: "contacts", id: contactId }} />
          <AddToShortlistAction
            entityType="contact"
            entityId={contactId}
            reasonId={archived}
          />
        </MenuGroup>
        <MenuGroup>
          <Button
            action="fullHistory"
            onClick={() => openContactTab(contactId, "timeline")}
          >
            {t("record.fullHistory")}
          </Button>
          <Button action="research" reasonId={archived} onClick={onResearch}>
            {t("contact.action.research")}
          </Button>
        </MenuGroup>
        {recordOffered && (
          <ContactRecordActions
            contact={view.contact}
            disabledReasonId={refusedReasonId}
          />
        )}
      </OverflowMenu>
    </>
  );
}
