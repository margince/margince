// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { createContext, type ReactNode, useContext } from "react";
import type { components } from "../api/schema";
import type { CommunicationContext } from "./compose-context";
import type { Transport } from "./contacttransports";
import type { RelinkKind } from "./recordtargets";

/**
 * What a surface outside mail hands the composer's Reply on a message. The
 * shell hosts the Reply (`app/channelreplyhost.tsx`), so such a surface
 * offers it without importing the composer. Mail's own Reply takes this type.
 */
export type ChannelReplyProps = Readonly<{
  activityId: string;
  kind: components["schemas"]["Activity"]["kind"];
  /** Where a new email about this row goes (`email_target`). */
  emailTarget?: components["schemas"]["ActivityEmailTarget"];
  channelProvider?: string;
  entityType: RelinkKind;
  entityId: string;
  contactId?: string;
  /** The contact whose page draws the row: the reply files under it. */
  contact?: { readonly attachable?: boolean };
  // Told when the message actually went, for a caller whose own view the send
  // changes, such as the worklist's waiting lane. The composer refreshes only
  // the record timelines it knows about.
  onSent?: () => void;
  // The row's content is not this reader's to see. The verb still works, but
  // it is not a REPLY: calling it one claims access to the message answered.
  contentWithheld?: boolean;
  /**
   * This reply is the move a rule PREPARED. The button carries the ✦ because
   * the press has the model write: the composer drafts on open from `intent`.
   * `label` is the caller's, since the word belongs to the ranking surface.
   * `filled` where the draft is the panel's one main step.
   * The timelines leave it out: nothing proposed their replies.
   */
  prepared?: {
    label: string;
    intent: string;
    guard?: components["schemas"]["FollowUpGuard"];
    filled?: boolean;
  };
  /**
   * The row is a calendar invitation the reader can still answer
   * (`email_summary.calendar_invitation`). It asks for an RSVP, so the answers
   * stand where the reply would, and `onSent` hears an answer.
   */
  invitation?: components["schemas"]["EmailCalendarInvitation"];
  /**
   * The row answers a linked business account's chat (`business_reply`). The
   * reply goes to its `anchor_id` as the account, and a refusal draws Reply
   * disabled with its reason rather than hiding it.
   */
  businessReply?: components["schemas"]["ActivityBusinessReply"];
}>;

/** What the composer's dialog that files a message elsewhere is handed. */
export type RelinkProps = Readonly<{
  activityId: string;
  // Sent as If-Match, so a relink cannot overwrite a change nobody saw. The
  // thread door takes none: one version cannot condition a move of many rows.
  activityVersion?: number | null;
  threadKey?: string | null;
  entityType: RelinkKind;
  entityId: string;
  open: boolean;
  onClose: () => void;
}>;

/** What a page hands the composer it opens on a record: a new email or a reply. */
export type HostedComposeProps = Readonly<{
  entityType: RelinkKind;
  entityId: string;
  contactId?: string;
  /** The message this one answers; absent starts a conversation. */
  activityId?: string;
  /** Draws the composer in the caller's own panel, with these words on it. */
  pane?: Readonly<{ title: string; send: string }>;
  /** Further recipients, and the meeting the message follows up. */
  followUp?: Readonly<{ alsoTo: readonly string[]; aboutActivityId?: string }>;
  /** The record's own address, for a first message to it. */
  recordAddress?: string;
  /** Words the message opens with, and what the send claims to be about. */
  initialMessage?: Readonly<{ subject: string; body: string }>;
  initialDealId?: string;
  initialReason?: CommunicationContext;
  /** The ways a contact can be written to, and the one to open on. */
  transports?: readonly Transport[];
  initialTransportId?: string;
  /** The named message cannot be answered any more. */
  staleThread?: boolean;
  /** Holds Send while the named message is not confirmed to be this record's. */
  sourceBlocked?: boolean;
  intent?: string;
  draftOnOpen?: boolean;
  open: boolean;
  onClose: () => void;
  onSent?: (how: "sent" | "scheduled") => void;
}>;

export type ChannelReply = (props: ChannelReplyProps) => ReactNode;

/** The composer's verbs the shell draws for a surface outside mail. */
export type HostedComposer = Readonly<{
  reply: ChannelReply;
  relink: (props: RelinkProps) => ReactNode;
  compose: (props: HostedComposeProps) => ReactNode;
}>;

const HostedComposerContext = createContext<HostedComposer | null>(null);

/** The hosted Reply, or null where no shell hosts one. */
export function useChannelReply(): ChannelReply | null {
  return useContext(HostedComposerContext)?.reply ?? null;
}

/** The hosted relink dialog, or null where no shell hosts one. */
export function useHostedRelink(): HostedComposer["relink"] | null {
  return useContext(HostedComposerContext)?.relink ?? null;
}

/** The hosted composer, or null where no shell hosts one. */
export function useHostedCompose(): HostedComposer["compose"] | null {
  return useContext(HostedComposerContext)?.compose ?? null;
}

/** The composer, for a page that opens one. Nothing where no shell hosts it. */
export function HostedCompose(props: HostedComposeProps) {
  return useHostedCompose()?.(props) ?? null;
}

export function ChannelReplyProvider({
  composer,
  children,
}: Readonly<{ composer: HostedComposer; children: ReactNode }>) {
  return (
    <HostedComposerContext.Provider value={composer}>
      {children}
    </HostedComposerContext.Provider>
  );
}

export function guardedReply(
  move?: components["schemas"]["WorklistMove"] | null,
) {
  if (
    !move?.task_id ||
    !move.task_version ||
    !move.basis?.source_version ||
    move.action !== "draft_reply" ||
    !move.activity_id ||
    move.activity_id !== move.basis.source_activity_id ||
    move.blocker
  )
    return undefined;
  return {
    activityId: move.activity_id,
    guard: {
      task_id: move.task_id,
      task_version: move.task_version,
      source_version: move.basis.source_version,
    },
  };
}
