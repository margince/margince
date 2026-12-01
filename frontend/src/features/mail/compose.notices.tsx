// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { EditAccessRequest } from "../../components/editaccessrequest";
import { Callout } from "../../design-system/callout";
import { useT } from "../../i18n";
import type { Meeting } from "./composemeeting";
import type { ComposeSend } from "./composesend";

// Two things the composer says about the draft in front of the reader, rather
// than about the message they are writing.
//
// Their own file because each is a claim with a reason behind it, and both
// reasons were three lines of comment sitting in the middle of a form seven
// hundred lines from the other. Neither takes a callback or reads a query:
// given the fact, each is the whole notice.

/**
 * The draft is not in the sender's voice.
 *
 * The one loss a sender cannot see in the text — their own register is what
 * nobody proofreads for — so it is said rather than left to be noticed. An
 * `outcome`: it answers the Draft they pressed, and a `warning` outcome is
 * mentioned rather than allowed to interrupt.
 */
export function VoiceDegradedNotice({
  degraded,
}: Readonly<{
  /** Absent is the provenance saying nothing, which is not a degraded voice. */
  degraded?: boolean;
}>) {
  const t = useT();
  if (!degraded) {
    return null;
  }
  return (
    <Callout
      tone="warning"
      kind="outcome"
      title={t("compose.voiceDegradedTitle")}
    >
      {t("compose.voiceDegraded")}
    </Callout>
  );
}

/**
 * The conversation the caller named cannot be answered any more.
 *
 * Said rather than silently fallen back from: the reader asked to answer one
 * thread and the composer is open on another, which they will otherwise learn
 * from the recipient. An `event` — it arrived from elsewhere, so it is
 * mentioned quietly.
 */
export function StaleThreadNotice({ stale }: Readonly<{ stale: boolean }>) {
  const t = useT();
  if (!stale) {
    return null;
  }
  return (
    <Callout tone="warning" kind="event" title={t("compose.threadGoneTitle")}>
      {t("compose.threadGone")}
    </Callout>
  );
}

export function ChannelDraftNotice({
  requested,
  channel,
}: Readonly<{ requested?: boolean; channel: boolean }>) {
  const t = useT();
  if (!requested || !channel) return null;
  return (
    <Callout
      tone="warning"
      kind="outcome"
      title={t("compose.channelDraftUnavailable")}
    />
  );
}

const READ_ONLY_WORDS = {
  contact: "compose.readOnly.contact",
  lead: "compose.readOnly.lead",
} as const;

const REFUSED_WORDS = {
  contact: "compose.refused.contact",
  lead: "compose.refused.lead",
} as const;

/**
 * The member may not change the contact or lead the window is about. It says
 * so, with the ask for edit access beside it. `refused` is the server's 403 on
 * a save or a send, which says the same in the past tense and never "try again".
 */
export function ReadOnlyRecordNotice({
  meeting,
  send,
}: Readonly<{ meeting: Meeting; send: ComposeSend }>) {
  const t = useT();
  const { access } = meeting;
  const refused = meeting.denied || send.sendDenied;
  const { kind, record } = access;
  if (kind === null || (!access.readOnly && !refused)) return null;
  const words = access.readOnly ? READ_ONLY_WORDS[kind] : REFUSED_WORDS[kind];
  return (
    <Callout
      tone="warning"
      kind="outcome"
      title={t(words)}
      actions={record && <EditAccessRequest kind={kind} record={record} />}
    />
  );
}
