import { memo, type ReactNode, useEffect, useRef, useState } from "react";
import { EntityRef } from "../../components/entityref";
import { Button } from "../../design-system/atoms";
import { DockedWindow, type DockState } from "../../design-system/dockedwindow";
import { EmailText } from "../../design-system/emailtext";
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
import { ComposePaneFrame } from "./composepane";
import type { ComposePane } from "./composeprops";
import type { Refusal } from "./composerefusal";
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
