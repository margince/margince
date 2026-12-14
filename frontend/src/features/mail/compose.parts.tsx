import { Trash2 } from "lucide-react";
import {
  memo,
  type ReactNode,
  useEffect,
  useId,
  useRef,
  useState,
} from "react";
import { EntityRef } from "../../components/entityref";
import { Button } from "../../design-system/atoms";
import { DockedWindow, type DockState } from "../../design-system/dockedwindow";
import { EmailText } from "../../design-system/emailtext";
import { ErrorLine } from "../../design-system/errorline";
import { IconAction } from "../../design-system/iconaction";
import { RichText } from "../../design-system/richtext";
import { formatActivityWhen } from "../../format/activitywhen";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useNoMailboxConnected } from "../../lib/connectors";
import {
  authorName,
  correspondenceSide,
  writtenByReader,
} from "../../lib/messagevoice";
import type { RelinkKind } from "../../lib/recordtargets";
import { useRichTextLabels } from "../../lib/richtextlabels";
import { useViewerZone } from "../../lib/viewerzone";
import type { Activity, VoiceProfile } from "./compose";
import { AiDraftBand } from "./composeaiband";
import { CarriageNotice } from "./composeattachments";
import type { ComposeFields } from "./composefields";
import { FieldNeed, toBox } from "./composehead";
import { ComposePaneFrame, EditDraft } from "./composepane";
import type { ComposePane } from "./composeprops";
import type { Refusal } from "./composerefusal";
import type { useSavedDraft } from "./composesaveddraft";
import { SavedDraftFailure } from "./composesaveddraftnotices";
import { ScheduleMenu, scheduledSendLabel } from "./composeschedule";
import type { ComposeSend } from "./composesend";
import { SignOffPreview } from "./composesignoff";
import type { VoiceDraft } from "./composevoicedraft";
import type { ReplyCarriage } from "./replycarriage";
import { NoMailboxLine, SendRefusal } from "./sendrefusal";

// The composer's window: docked beside the page, at its own size, grown or
// folded. Each opening starts at its own size.
/**
 * The record the message is filed under, as a way back to it.
 *
 * The window docks and outlives the page that opened it. A reader who started
 * from the day's queue or a worklist has the record nowhere on screen.
 *
 * Following this costs nothing, so the link opens in place. `EntityRef` offers
 * `newTab` for a reference inside a dialog, where following it would lose the
 * draft. The dock makes that not so here.
 *
 * It renders the window beside the routed page rather than inside it. A route
 * change leaves the window mounted, and the words are kept on the server as
 * they are typed.
 *
 * Drawn wherever the composer is, the record's own page included. What sits
 * behind the window changes while it stays open. A link that came and went with
 * the page would be the harder of the two to read.
 *
 * A folded window shows its bar and not this. That bar is one button, and a
 * link inside a button is markup no reader can use.
 */
export const ComposeAbout = memo(function ComposeAbout({
  kind,
  id,
  name,
}: Readonly<{
  kind: RelinkKind;
  id: string | null | undefined;
  name: string | undefined;
}>) {
  const t = useT();
  if (!id) {
    return null;
  }
  return (
    <span className="compose-about">
      <span className="compose-about-label">{t("compose.filedUnder")}</span>
      <EntityRef kind={kind} id={id} name={name} />
    </span>
  );
});

export function ComposeFrame({
  title,
  aside,
  onClose,
  closeDisabled,
  bodyId,
  recipientFirst,
  openedFrom,
  pane,
  children,
}: Readonly<{
  title: string;
  /** The record the draft files under, named in the bar. */
  aside?: ReactNode;
  onClose: () => void;
  closeDisabled: boolean;
  openedFrom?: HTMLElement;
  /** Drawn in the opener's panel, which keeps its own focus and close. */
  pane?: ComposePane;
  /** The words' field, where focus lands as the window opens. */
  bodyId: string;
  /** To opens empty and no address is coming, so focus lands in To instead. */
  recipientFirst: boolean;
  children: ReactNode;
}>) {
  const [state, setState] = useState<DockState>("open");
  useToWhenNothingCame(recipientFirst && !pane, bodyId);
  if (pane) {
    return <ComposePaneFrame title={pane.title}>{children}</ComposePaneFrame>;
  }
  return (
    <DockedWindow
      title={title}
      aside={aside}
      state={state}
      onStateChange={setState}
      onClose={onClose}
      closeDisabled={closeDisabled}
      initialFocusTo={() => {
        const body = document.getElementById(bodyId);
        return (
          (recipientFirst ? toBox(body?.closest(".compose-window")) : null) ??
          body
        );
      }}
      openedFrom={openedFrom}
    >
      {children}
    </DockedWindow>
  );
}

// The window opens with focus in the body while an address may still come. When
// none came, focus moves to To, once, unless the reader has moved or typed.
function useToWhenNothingCame(recipientFirst: boolean, bodyId: string) {
  const [openedInTo] = useState(recipientFirst);
  const moved = useRef(openedInTo);
  useEffect(() => {
    if (!recipientFirst || moved.current) return;
    moved.current = true;
    const body = document.getElementById(bodyId);
    if (!body?.contains(document.activeElement)) return;
    if (body.textContent?.trim()) return;
    toBox(body.closest(".compose-window"))?.focus();
  }, [recipientFirst, bodyId]);
}

// The footer: files and draft state on the left, the send at the end where the hand is.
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

// What the send came back with, under the words it is about. That is a send
// the server cannot make yet, or a refusal with what to do about it. A channel
// reply states its one promise here too, having no checks to state it in.
export function ComposeOutcome({
  isChannelReply,
  bodyKey,
  sendUnavailable,
  refusal,
}: Readonly<{
  isChannelReply: boolean;
  bodyKey: MessageKey;
  sendUnavailable: boolean;
  refusal: Refusal;
}>) {
  const t = useT();
  const noMailbox = useNoMailboxConnected();
  return (
    <>
      {isChannelReply && <p>{t(bodyKey)}</p>}
      {sendUnavailable && <p>{t("compose.sendUnavailable")}</p>}
      {!isChannelReply && noMailbox && refusal !== "noMailbox" && (
        <NoMailboxLine standing />
      )}
      <SendRefusal refusal={refusal} />
    </>
  );
}

// The words the reader writes: the ask for a model's draft above them, the
// sign-off and the thread they answer under them.
export function ComposeBody({
  bodyId,
  fields,
  mail,
  replying,
  earlier,
  voiceMaturity,
  carriage,
  send,
  sendBlocked,
  voice,
  marksIn,
  attach,
  locked = false,
  keysSend = true,
}: Readonly<{
  bodyId: string;
  fields: ComposeFields;
  /** Mail drafts and signs; a channel message does neither. */
  mail: boolean;
  replying: boolean;
  /** The thread's earlier messages, folded under the words of a reply. */
  earlier?: ReactNode;
  voiceMaturity: VoiceProfile["maturity"] | undefined;
  /** What the reply's channel carries: no paperclip where it takes no files. */
  carriage: ReplyCarriage;
  /** The fields a press of Send flagged; Cmd/Ctrl+Enter is that press. */
  send: ComposeSend;
  /** Cmd/Ctrl+Enter is Send, and waits whenever the Send button does. */
  sendBlocked: boolean;
  voice: VoiceDraft;
  /** Where the editor's marks draw, in the foot; null until it mounts. */
  marksIn: Element | null;
  /** The paperclip, among the editor's own marks. */
  attach: ReactNode;
  /** A write about these words is in flight, so they cannot change. */
  locked?: boolean;
  /** Cmd/Ctrl+Enter sends; false where only the button may. */
  keysSend?: boolean;
}>) {
  const t = useT();
  const richTextLabels = useRichTextLabels();
  const frozen = voice.rejectionInFlight || locked;
  return (
    <>
      {mail && (
        <AiDraftBand
          replying={replying}
          fields={fields}
          voice={voice}
          voiceMaturity={voiceMaturity}
        />
      )}
      {/* Both renderings travel. A text client, a screen reader and a spam
          filter read the plain part. */}
      <RichText
        id={bodyId}
        value={fields.html}
        onChange={fields.editBody}
        label={t("compose.body")}
        placeholder={t("compose.bodyPlaceholder")}
        labels={richTextLabels}
        fillRows={8}
        disabled={frozen}
        actions={carriage.takesFiles ? attach : null}
        footIn={marksIn}
        revealText={voice.drafted}
        thinking={voice.control.pending ? t("compose.draftingBody") : null}
        // A held Send still claims the keys, so they type no line break. In
        // an edit the keys press Send now, the footer's primary.
        onSubmit={() => {
          if (sendBlocked || !keysSend) return;
          if (send.editing) send.confirmNow();
          else send.confirm();
        }}
        undoableRevision={fields.undoableRevision}
      />
      <FieldNeed
        show={send.flagged.has("body")}
        need={t("compose.missingBody")}
      />
      {mail && <SignOffPreview body={fields.body} subject={fields.subject} />}
      {earlier}
      <CarriageNotice channel={carriage.channel} blocks={carriage.blocks} />
    </>
  );
}

// A chat message is answered as a message; anything else quoted is a mail.
function toggleKey(open: boolean, chat: boolean) {
  if (chat) {
    return open ? "compose.selectedHideMessage" : "compose.selectedShowMessage";
  }
  return open ? "compose.selectedHide" : "compose.selectedShow";
}

export function ReplyQuote({
  message,
}: Readonly<{ message: Activity | undefined }>) {
  const readerZone = useViewerZone();
  const t = useT();
  const { locale } = useLocale();
  const [open, setOpen] = useState(false);
  if (!message?.body || message.content_state === "withheld") return null;
  const who = writtenByReader(message)
    ? t("compose.quotedYou")
    : (authorName(message) ??
      (correspondenceSide(message) === "ours"
        ? t(message.voice?.author ? "compose.quotedTeam" : "compose.quotedYou")
        : message.email_summary?.counterparty?.trim() || t("email.received")));
  return (
    <div className="compose-earlier">
      <Button
        variant="link"
        aria-expanded={open}
        onClick={() => setOpen((was) => !was)}
      >
        {t(toggleKey(open, message.kind === "message"))}
      </Button>
      {open && (
        <figure className="compose-quoted">
          <figcaption className="t-caption">
            {t("compose.quotedHeader", {
              when: formatActivityWhen(
                message.occurred_at,
                message.occurred_precision,
                locale,
                readerZone,
              ),
              who,
            })}
          </figcaption>
          <blockquote>
            <EmailText body={message.body} subject={message.subject} />
          </blockquote>
        </figure>
      )}
    </div>
  );
}
