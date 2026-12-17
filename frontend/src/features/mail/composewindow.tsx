// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useId, useMemo, useState } from "react";
import type { components } from "../../api/schema";
import { useT } from "../../i18n";
import type { Transport } from "../../lib/contacttransports";
import { useVoiceProfile } from "../../lib/voice-profile";
import { ChannelDraftNotice, ReadOnlyRecordNotice } from "./compose.notices";
import { useComposeAccess } from "./composeaccess";
import {
  useComposeThread,
  useConversationNames,
  windowTitle,
} from "./composeanchor";
import { AttachAction, AttachedFiles } from "./composeattachments";
import { useKeptDraft } from "./composeautosave";
import { useDealChoice } from "./composedeal";
import { useDraftRecipient } from "./composedealrecipient";
import { type ComposeFields, useComposeFields } from "./composefields";
import { useComposeRecords } from "./composefiling";
import { ComposeFoot } from "./composefoot";
import { useInlineReview, useOverrideExplanation } from "./composeinlinereview";
import { groundingOf } from "./composelinks";
import { useMeeting } from "./composemeeting";
import { useSendHolds } from "./composepane";
import type { ComposeProps } from "./composeprops";
import { ComposeQuestions, meetingSubjectOf } from "./composequestions";
import { useRecipientOffer } from "./composerecipientoffer";
import { useDraftRestore, useSavedDraft } from "./composesaveddraft";
import { savedFieldsOf } from "./composesaveddraftfields";
import {
  ScheduleDialogOnDemand,
  useMomentPicker,
  useSendAfterPick,
} from "./composeschedule";
import { useComposeSend } from "./composesend";
import { InlineBlockers, markedRecipients } from "./composesendanyway";
import { sendWording } from "./composesendhold";
import {
  useAnswerTarget,
  useConversationSwitch,
  useTargetFiles,
  useTransportDial,
} from "./composetarget";
import { ThreadBar } from "./composethreadbar";
import { useDraftOnOpen, useVoiceDraft } from "./composevoicedraft";
import { replyProvider, useReplyCarriage } from "./replycarriage";
import "./compose.css";
import { ComposeHead } from "./compose.head";
import {
  ComposeAbout,
  ComposeBody,
  ComposeFrame,
  ReplyQuote,
} from "./compose.parts";

// One frozen empty list for the default. A fresh array would remake the
// transport lookup on each keystroke's render.
const NO_TRANSPORTS: readonly Transport[] = [];

// The confirm-first composer for mail and for a captured channel. The rep's
// own click is the approval, so this path sends no approval token. A channel
// reply posts send-message and drops the subject, Cc and drafting.
export function ComposeWindow({
  initialMessage,
  forwarding,
  initialReason,
  initialDealId,
  activityId,
  sourceBlocked: openingBlocked,
  entityType,
  entityId,
  contactId,
  followUp,
  recordAddress,
  kind,
  transports = NO_TRANSPORTS,
  initialTransportId,
  staleThread = false,
  intent: askedIntent,
  draftOnOpen,
  edit,
  open,
  onClose,
  onSent,
  openedFrom,
  pane,
}: ComposeProps) {
  const t = useT();
  // A shut composer asks for nothing it does not share with the page behind it.
  const voiceProfile = useVoiceProfile(open);
  const bodyId = useId();
  const dial = useTransportDial({ open, transports, initialTransportId, kind });
  const { isChannelReply } = dial;
  const reason = useOverrideExplanation(open);
  const fields = useComposeFields({
    initialMessage,
    initialReason,
    askedIntent,
    edit,
  });
  const meeting = useMeeting(
    open,
    meetingSubjectOf(entityType, entityId, recordAddress, fields),
    useComposeAccess(open, entityType, entityId),
  );
  const { answering, choose, sourceBlocked } = useAnswerTarget({
    open,
    channelAnchorId: dial.channel?.anchorId,
    openingBlocked,
    activityId,
  });
  const fileTarget = answering ?? "";
  const attached = useTargetFiles(fileTarget, edit?.files);
  const momentPicker = useMomentPicker();
  // The foot's place for the editor's marks, so they sit beside Send.
  const [markRow, setMarkRow] = useState<HTMLDivElement | null>(null);
  // The account-started path is keyed on the resolved anchor: a record with
  // earlier mail answers it rather than asking for a recipient.
  const newMessage = !answering && !isChannelReply;
  const { groundable, accountCompanyId, account } = useDraftRecipient(
    { newMessage, entityType, entityId },
    fields,
    { contactId, recordAddress },
  );
  const offer = useRecipientOffer({
    open,
    isChannelReply,
    answering,
    recordAddress: account.offeredAddress,
    to: fields.to,
    setTo: fields.setTo,
    copies: [...fields.cc, ...fields.bcc],
  });
  const { to, cc, bcc } = fields;
  const addressed = useMemo(() => [...to, ...cc, ...bcc], [to, cc, bcc]);
  const names = useConversationNames(open, entityType, entityId);
  const thread = useComposeThread({
    open,
    answering,
    rowKind: answering === activityId ? kind : undefined,
    isChannelReply,
    entityType,
    entityId,
    nameOf: names.nameOf,
    setSubject: fields.setSubject,
  });
  const carriage = useReplyCarriage(
    isChannelReply,
    replyProvider(isChannelReply, thread.anchorActivity, dial.channel),
    attached.files,
    fields.body,
    open,
  );
  const records = useComposeRecords({
    open,
    isChannelReply,
    entityType,
    entityId,
    recipientId: account.recipientId,
    answering,
    subject: fields.subject,
    setSubject: fields.setSubject,
    addressed,
    initialProjectId: edit?.projectId,
  });
  const projectId = records.projectFiling.projectId;
  const { settle } = offer;
  const { restoreSaved } = fields;
  const { adoptSavedSubject } = records.projectFiling;
  const restoreFields = useDraftRestore({
    settle,
    restoreSaved,
    adoptSavedSubject,
    setFiles: attached.setFiles,
    account: {
      setDealId: fields.account.setDealId,
      setProjectId: records.projectFiling.setProjectId,
    },
    setOverrideExplanation: reason.setText,
  });
  const dealChoice = useDealChoice({
    open,
    entityType,
    entityId,
    replying: !newMessage,
    context: fields.context,
    dealId: fields.account.dealId,
  });
  const grounding = groundingOf({
    entityType,
    replying: !newMessage,
    contactIds: account.contactIds,
    dealId: dealChoice.dealId,
    projectId,
  });
  const savedDraft = useSavedDraft({
    where: {
      answering,
      forwarding,
      prefilled: initialMessage !== undefined,
      entityType,
      entityId: edit ? "" : entityId,
      isChannelReply,
    },
    open,
    fields: savedFieldsOf(
      fields,
      attached.files,
      {
        ...groundingOf({
          entityType,
          replying: !newMessage,
          contactIds: account.contactIds,
          dealId: fields.account.dealId,
          projectId,
        }),
        projectId: records.projectFiling.draftProjectId,
      },
      reason.text,
    ),
    replyTo: thread.anchorActivity,
    offeredRecipient: offer.standing.offeredAddress,
    initialIntent: askedIntent,
    initialMessage,
    onRestore: restoreFields,
    onClose,
  });
  const send = useComposeSend({
    open,
    isChannelReply,
    answering,
    entityType,
    entityId,
    dealId: initialDealId,
    fields,
    files: attached.files,
    carriageBlocked: carriage.blocks.length > 0,
    sourceBlocked,
    anchor: thread,
    grounding,
    projectId,
    needsDeal: dealChoice.needsChoice,
    savedDraft,
    meeting,
    replaces: edit?.replaces,
    checksUnknown: pane !== undefined,
    onSent,
    onClose,
  });
  const inlineReview = useInlineReview(send);
  const sending = useSendHolds(entityId, bodyId, pane, inlineReview);
  const { sendPending } = sending;
  const voice = useVoiceDraft({
    open,
    fields,
    answering,
    entityType,
    entityId,
    followUp,
    projectId,
    recipient: account,
    groundable,
    thread,
    bodyId,
    voiceProfileId: voiceProfile.data?.id ?? null,
    sendPending,
    sourceBlocked,
  });
  useDraftOnOpen({
    open,
    asked: draftOnOpen,
    mail: !isChannelReply,
    settled: savedDraft.settled,
    held: savedDraft.held !== null,
    body: fields.body,
    control: voice.control,
  });
  const busy = sendPending || voice.rejectionInFlight;
  const locked = voice.rejectionInFlight || sending.locked;
  const held = locked || savedDraft.saving;
  // Every hold on the Send button, so Cmd/Ctrl+Enter waits for the same ones.
  const sendBlocked = [
    held,
    sendPending,
    fields.addressRefused,
    send.hold.blocks,
  ].includes(true);
  useKeptDraft(savedDraft.keeper, sendPending);
  const selectMessage = useConversationSwitch({
    answering,
    choose,
    fields,
    offer,
    busy,
    resetRequests: () => forgetRequests(voice, fields, send),
  });
  // A new transport is a new conversation, and the offer is per conversation.
  const changeTransport = (next: string) => {
    fields.clearForTransport();
    dial.turn(next);
    offer.rearm();
  };
  const scheduling = !isChannelReply && fields.sendAt !== "";
  const title = windowTitle({
    isChannelReply,
    wordingTitle: t(sendWording(isChannelReply, scheduling).title),
    replying: thread.replying,
    anchor: thread.anchorActivity,
    subject: fields.subject,
    recordName: records.recordName,
    t,
  });
  return (
    <>
      <MomentDialog picker={momentPicker} fields={fields} send={send} />
      {open && (
        <ComposeFrame
          title={title}
          aside={
            <ComposeAbout
              kind={entityType}
              id={entityId}
              name={records.recordName}
            />
          }
          onClose={savedDraft.requestClose}
          closeDisabled={sendPending}
          bodyId={bodyId}
          recipientFirst={startsInTo(newMessage, account, fields.to)}
          openedFrom={openedFrom}
          pane={pane}
        >
          <ChannelDraftNotice
            requested={draftOnOpen}
            channel={isChannelReply}
          />
          {!isChannelReply && (
            <ThreadBar
              thread={thread}
              answering={answering}
              recordName={records.recordName}
              viewerId={names.viewerId}
              nameOf={names.nameOf}
              onSelect={selectMessage}
              disabled={busy}
            />
          )}
          <ReadOnlyRecordNotice access={meeting.access} />
          <div ref={send.fieldsRef} className="compose-window">
            <div className="compose-sheet">
              <ComposeHead
                group={severalContacts(thread.anchorActivity)}
                fields={fields}
                savedDraft={savedDraft}
                dial={dial}
                transports={transports}
                onTransportChange={changeTransport}
                staleThread={staleThread}
                answering={thread.replying ? answering : undefined}
                viewerId={names.viewerId}
                nameOf={names.nameOf}
                activityId={activityId}
                records={records}
                accountCompanyId={accountCompanyId}
                flagged={send.flagged}
                marked={markedRecipients(inlineReview.review, fields, t)}
                rejectionInFlight={locked}
                onToEditing={settle}
              />
              <ComposeBody
                bodyId={bodyId}
                fields={fields}
                mail={!isChannelReply}
                replying={thread.replying}
                earlier={
                  answering && <ReplyQuote message={thread.anchorActivity} />
                }
                voiceMaturity={voiceProfile.data?.maturity}
                carriage={carriage}
                send={send}
                sendBlocked={sendBlocked}
                voice={voice}
                locked={locked}
                keysSend={!pane}
                marksIn={markRow}
                attach={
                  <AttachAction
                    key={fileTarget}
                    entityType={entityType}
                    entityId={entityId}
                    chosen={attached.files}
                    onChange={attached.setFiles}
                    disabled={locked}
                  />
                }
              />
            </div>
            <AttachedFiles
              chosen={attached.files}
              onChange={attached.setFiles}
              disabled={locked}
            />
            <InlineBlockers
              isChannelReply={isChannelReply}
              refusal={inlineReview.refusal}
              sendUnavailable={fields.sendUnavailable}
              bodyKey={sendWording(isChannelReply, scheduling).body}
              state={inlineReview}
              explanation={reason.text}
              onExplanationChange={reason.setText}
            >
              <ComposeQuestions
                meeting={meeting}
                fields={fields}
                send={send}
                anchor={thread}
                dealChoice={dealChoice}
              />
            </InlineBlockers>
          </div>
          <ComposeFoot
            scheduling={scheduling}
            editing={edit !== undefined}
            send={send}
            isChannelReply={isChannelReply}
            // The button stays live with fields outstanding, so a press can
            // name them. A rejection or a draft save in flight holds it.
            held={held}
            onPickMoment={momentPicker.pick}
            {...fields.scheduleControl}
            savedDraft={savedDraft}
            busy={busy}
            addressRefused={fields.addressRefused}
            marksRef={setMarkRow}
            {...sending.foot}
          />
        </ComposeFrame>
      )}
    </>
  );
}

// The answers on screen belong to the conversation the reader just left.
function forgetRequests(
  voice: ReturnType<typeof useVoiceDraft>,
  fields: ComposeFields,
  send: ReturnType<typeof useComposeSend>,
) {
  voice.draft.reset();
  fields.setDraftKept(false);
  send.send.reset();
  send.clearAttempt();
}

function MomentDialog({
  picker,
  fields,
  send,
}: Readonly<{
  picker: ReturnType<typeof useMomentPicker>;
  fields: ComposeFields;
  send: ReturnType<typeof useComposeSend>;
}>) {
  const onChosen = useSendAfterPick(send.confirm);
  const now = new Date();
  return (
    <ScheduleDialogOnDemand
      open={picker.open}
      onClose={picker.close}
      {...fields.scheduleControl}
      onChoose={(next) => {
        fields.setSendAt(next);
        onChosen();
      }}
      now={now}
      sampledAt={now.getTime()}
    />
  );
}

// The cursor starts in To on a new message with no address on its way there.
function startsInTo(
  newMessage: boolean,
  account: Readonly<{ nothingOffered: boolean }>,
  to: readonly string[],
): boolean {
  return newMessage && account.nothingOffered && to.length === 0;
}

// A link is evidence of involvement, never permission to add someone to To or Cc.
function severalContacts(
  activity: components["schemas"]["Activity"] | undefined,
) {
  if (
    activity?.direction !== "outbound" ||
    activity.content_state === "withheld"
  )
    return false;
  const ids = activity.links
    ?.filter((link) => link.entity_type === "contact")
    .map((link) => link.entity_id);
  return new Set(ids).size > 1;
}
