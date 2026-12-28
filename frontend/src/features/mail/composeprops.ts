// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import type { CommunicationContext } from "../../lib/compose-context";
import type { Transport } from "../../lib/contacttransports";
import type { RelinkKind } from "./composerelink";
import type { useVoiceDraft } from "./composevoicedraft";
import type { EditSeed } from "./schedulededit";

type Activity = components["schemas"]["Activity"];

/** The words of a composer drawn in its opener's panel. */
export type ComposePane = Readonly<{ title: string; send: string }>;

export type SentHow = "sent" | "scheduled";

/** What a surface hands the composer: where it writes from, and what to. */
export type ComposeProps = Readonly<{
  // Absent means an ACCOUNT-STARTED send: a new conversation (ADR-0087).
  // Drafting, consent, refusal and provenance are shared with a reply. A
  // reply keeps threading and inherits its links. A new message files itself
  // under the record it started from.
  initialMessage?: Readonly<{ subject: string; body: string }>;
  /** The message a forward carries. Its draft is kept apart from the reply's
   *  and the record's own. */
  forwarding?: string;
  initialReason?: CommunicationContext;
  initialDealId?: string;
  activityId?: string;
  followUpGuard?: components["schemas"]["FollowUpGuard"];
  sourceBlocked?: boolean;
  entityType: RelinkKind;
  entityId: string;
  contactId?: string;
  /** A meeting follow-up: further recipients and the meeting it follows up. */
  followUp?: Parameters<typeof useVoiceDraft>[0]["followUp"];
  /**
   * The record's own email address, for a first message to it. That is a lead
   * or a contact nobody has written to yet, with no thread to resolve a
   * counterparty from.
   *
   * The caller's, because the record is already on screen behind this drawer
   * and its address came with it. A lookup here would ask the server for a
   * field the page is holding. It is offered only when nothing is being
   * answered. It goes the way a thread's address does: into an empty field,
   * once, and never over what the reader typed.
   */
  recordAddress?: string;
  // Undefined (or any non-channel kind) keeps the mail behaviour this modal
  // had before a channel existed. Every mail test renders this component
  // without naming a kind.
  kind?: Activity["kind"];
  /**
   * The ways this record can be written to, when there is more than one.
   *
   * The caller's, because reachability is a fact about a contact. The record
   * page already holds the payload it is read from. Asking again here would
   * let the drawer and the verb that opened it disagree about what pressing it
   * does. A company, a deal and a lead pass none and get the mail composer.
   * Only a contact reachable on a chat channel has a choice to offer.
   */
  transports?: readonly Transport[];
  /** Which of them to open on: the transport the conversation a caller named
   *  is on, rather than the record's own lead. The reader may still change it. */
  initialTransportId?: string;
  /** The named conversation cannot be answered any more. The composer opens
   *  on the default AND says so, rather than fall back silently. */
  staleThread?: boolean;
  /** What the caller wants the draft to be about. A moment action knows why it
   *  fired ("their reply is overdue", "the meeting needs an agenda"). That
   *  reason shaped nothing until it reached the steer field. */
  intent?: string;
  /** An AI verb ("Draft reply") opened the composer, so it drafts on open
   *  rather than offering that verb again. Mail only. */
  draftOnOpen?: boolean;
  /** A scheduled message written again. Read when the composer mounts, so the
   *  caller keys the modal on the message. It keeps no saved draft: the
   *  words are the scheduled message's, not a draft's. */
  edit?: EditSeed;
  open: boolean;
  onClose: () => void;
  /**
   * Draws the composer in the opener's own panel instead of the dock, with the
   * opener's words on it. Only the Send button sends there: Cmd/Ctrl+Enter does
   * not. A send nobody answered is asked after until its result is known.
   */
  pane?: ComposePane;
  // A message left this composer, sent now or scheduled. Called before the
  // close, and only then. A caller whose reading of the record depends on what
  // was sent re-asks on this, not on a cancel that changed nothing.
  onSent?: (how: SentHow) => void;
  /** The control the reader pressed, which gets focus back on close. */
  openedFrom?: HTMLElement;
}>;
