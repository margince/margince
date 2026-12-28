// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId } from "react";
import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { IconAction } from "../../design-system/iconaction";
import { Trash2 } from "../../design-system/icons";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useViewerZone } from "../../lib/viewerzone";
import { EditDraft } from "./composepane";
import type { useSavedDraft } from "./composesaveddraft";
import { SavedDraftFailure } from "./composesaveddraftnotices";
import { ScheduleMenu, scheduledSendLabel } from "./composeschedule";
import type { ComposeSend } from "./composesend";

export function ComposeFoot({
  scheduling,
  editing,
  send,
  isChannelReply,
  held,
  onPickMoment,
  sendAt,
  timezone,
  savedDraft,
  busy,
  addressRefused,
  marksRef,
  pane,
  checking,
}: Readonly<{
  /** A moment is chosen, so the press schedules rather than sends. */
  scheduling: boolean;
  /** A scheduled message is being edited: the press is Send now or Reschedule. */
  editing: boolean;
  send: ComposeSend;
  /** A channel reply goes now, and has no engine answer to mark. */
  isChannelReply: boolean;
  /** A write about these words is in flight, so the send waits for it. */
  held: boolean;
  onPickMoment: () => void;
  sendAt: string;
  timezone?: string;
  savedDraft: ReturnType<typeof useSavedDraft>;
  /** A send or a rejection is in flight. */
  busy: boolean;
  /** A recipient line holds text that is not an address. */
  addressRefused: boolean;
  /** The place the body's formatting marks draw, beside Send. */
  marksRef: (node: HTMLDivElement | null) => void;
  /** A send from this record got no answer yet, and is asked after. */
  checking: boolean;
  /** In the opener's panel: its word on Send. */
  pane?: Readonly<{ send: string; bodyId: string }>;
}>) {
  const readerZone = useViewerZone();
  const t = useT();
  const { locale } = useLocale();
  const zone = timezone ?? readerZone;
  const scheduled = scheduledSendLabel(sendAt, locale, zone);
  const holdId = useId();
  // The address sentence has its own place under the button; the hold line
  // speaks only when no address is in the way.
  const { hold } = send;
  const holdLine =
    !addressRefused && hold.blocks && hold.line ? hold.line : undefined;
  return (
    <div className="compose-foot">
      {send.sendError && <ErrorLine>{send.sendError}</ErrorLine>}
      <SavedDraftFailure draft={savedDraft} />
      <div className="compose-foot-row">
        <SendButtons
          scheduling={scheduling}
          editing={editing && !isChannelReply}
          send={send}
          held={held}
          showMenu={!isChannelReply && !pane}
          word={pane?.send}
          onPickMoment={onPickMoment}
          holdId={holdId}
          addressRefused={addressRefused}
        />
        {pane && <EditDraft bodyId={pane.bodyId} disabled={held || busy} />}
        <div className="compose-foot-marks" ref={marksRef} />
        <span className="t-caption compose-foot-status" role="status">
          {checking
            ? t("compose.checkingSent")
            : footStatus(scheduled, editing, savedDraft, t)}
        </span>
        {savedDraft.enabled && (
          <IconAction
            label={t("compose.discardMessage")}
            icon={<Trash2 aria-hidden="true" />}
            onClick={savedDraft.discard}
            disabled={busy}
            pending={savedDraft.removing}
          />
        )}
      </div>
      {holdLine && (
        <p id={holdId} className="t-caption">
          {t(holdLine)}
        </p>
      )}
    </div>
  );
}

// The press: Send or Schedule send for a new message, Send now and Reschedule
// for the edit of a scheduled one.
function SendButtons({
  scheduling,
  editing,
  send,
  held,
  showMenu,
  onPickMoment,
  holdId,
  addressRefused,
  word,
}: Readonly<{
  scheduling: boolean;
  editing: boolean;
  send: ComposeSend;
  held: boolean;
  showMenu: boolean;
  onPickMoment: () => void;
  holdId: string;
  addressRefused: boolean;
  /** The opener's own word for a plain Send. */
  word?: string;
}>) {
  const t = useT();
  const { hold } = send;
  const holdLine =
    !addressRefused && hold.blocks && hold.line ? hold.line : undefined;
  const heldBy = holdLine && hold.blocks ? holdId : undefined;
  const addressReason = addressRefused
    ? t("compose.sendWaitsForAddress")
    : undefined;
  if (editing) {
    return (
      <span className="compose-edit-actions">
        <Button
          variant="primary"
          onClick={send.confirmNow}
          pending={send.send.isPending}
          disabled={held || hold.blocks}
          reason={addressReason}
          reasonId={heldBy}
        >
          {t("compose.sendNow")}
        </Button>
        <Button
          variant="ghost"
          onClick={onPickMoment}
          disabled={held || hold.blocks || send.send.isPending}
          reason={addressReason}
          reasonId={heldBy}
        >
          {t("compose.reschedule")}
        </Button>
      </span>
    );
  }
  return (
    <span className="actions-split">
      <Button
        variant="primary"
        onClick={send.confirm}
        pending={send.send.isPending}
        disabled={held || hold.blocks}
        reason={addressReason}
        reasonId={heldBy}
        aria-describedby={holdLine && !hold.blocks ? holdId : undefined}
      >
        {word && !scheduling && !hold.withReason
          ? word
          : t(confirmKey(scheduling, hold.withReason))}
      </Button>
      {showMenu && <ScheduleMenu onOpen={onPickMoment} reasonId={heldBy} />}
    </span>
  );
}

// The press says what it does: a refusal a reason may lift asks for one.
function confirmKey(scheduling: boolean, withReason: boolean): MessageKey {
  if (scheduling) {
    return withReason ? "compose.scheduleWithReason" : "compose.schedule";
  }
  return withReason ? "compose.sendWithReason" : "compose.send";
}

// When a chosen moment sends the message, else how its draft is kept.
function footStatus(
  scheduled: ReturnType<typeof scheduledSendLabel>,
  editing: boolean,
  savedDraft: ReturnType<typeof useSavedDraft>,
  t: ReturnType<typeof useT>,
): string {
  if (!scheduled) return savedDraftStatus(savedDraft, t);
  return t(editing ? "compose.scheduleGoesOut" : "compose.notScheduled", {
    when: scheduled,
  });
}

// What became of the draft as the reader writes: being kept, or kept.
function savedDraftStatus(
  savedDraft: ReturnType<typeof useSavedDraft>,
  t: ReturnType<typeof useT>,
): string {
  if (savedDraft.saving) return t("compose.draftSaving");
  if (savedDraft.kept) return t("compose.savedDraftSaved");
  return "";
}
