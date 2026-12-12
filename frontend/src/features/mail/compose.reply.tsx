import { Suspense, useState } from "react";
import type { components } from "../../api/schema";
import { useWritingVerbOffered } from "../../components/activitygate";
import { Button } from "../../design-system/atoms";
import { useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import { useChannelReachable } from "./composereachability";
import type { RelinkKind } from "./composerelink";
import { InvitationAnswer } from "./invitationanswer";
import { rowAnswer } from "./rowanswer";

// The composer loads when the reader presses Reply, not with the row.
const ComposeModal = lazy(async () => ({
  default: (await import("./compose")).ComposeModal,
}));

type Activity = components["schemas"]["Activity"];
type EmailTarget = components["schemas"]["ActivityEmailTarget"];
type BusinessReply = components["schemas"]["ActivityBusinessReply"];

type ReplyActionProps = Readonly<{
  activityId: string;
  kind: Activity["kind"];
  /** Where a new email about this row goes (`email_target`). */
  emailTarget?: EmailTarget;
  channelProvider?: string;
  entityType: RelinkKind;
  entityId: string;
  contactId?: string;
  /** The contact whose page draws the row: the reply files under it. */
  contact?: { readonly attachable?: boolean };
  // Told when the message actually went, for a caller whose own view the send
  // changes. ComposeModal invalidates the RECORD timelines it knows about; a
  // surface listing the unanswered — the worklist's waiting lane — is not one
  // of them, so without this its row keeps saying nobody has replied and keeps
  // offering to reply again.
  onSent?: () => void;
  // The row's content is not this reader's to see. The verb still works —
  // writing to the contact is not reading their mail — but it is not a REPLY,
  // and calling it one claims access to the message being answered.
  contentWithheld?: boolean;
  /**
   * This reply is the move a rule PREPARED. The button is indigo because the
   * press has the model write: the composer drafts on open from `intent`.
   * `label` is the caller's, since the word belongs to the ranking surface.
   *
   * Absent on the timelines, which mount the plain reply: nothing proposed
   * those, a reader simply opened a conversation and chose to answer it.
   */
  prepared?: { label: string; intent: string };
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
  businessReply?: BusinessReply;
}>;

// An invitation asks for an RSVP, so its answers stand where the reply would,
// and `onSent` hears an answer. Every reply surface passes through here.
export function ChannelReplyAction(props: ReplyActionProps) {
  const { invitation, contentWithheld, activityId, onSent, businessReply } =
    props;
  if (invitation && !contentWithheld) {
    return (
      <InvitationAnswer
        activityId={activityId}
        invitation={invitation}
        onAnswered={onSent}
      />
    );
  }
  if (businessReply?.refusal !== undefined) {
    return (
      <RefusedBusinessReply
        refusal={businessReply.refusal}
        contact={props.contact}
      />
    );
  }
  // A business chat and its reply task are both answered in the chat, on the
  // message the offer names.
  const answered = businessReply
    ? { kind: "message" as const, activityId: businessReply.anchor_id }
    : {};
  return <ReplyAction {...props} {...answered} />;
}

// A business chat Margince may not answer now keeps its Reply, disabled with
// the reason, for any reader who may write at all.
function RefusedBusinessReply({
  refusal,
  contact,
}: Readonly<{
  refusal: NonNullable<BusinessReply["refusal"]>;
  contact: ReplyActionProps["contact"];
}>) {
  const t = useT();
  if (!useWritingVerbOffered("draft_reply", contact)) return null;
  return (
    <Button reason={t(`compose.businessReply.${refusal}`)}>
      {t("compose.reply")}
    </Button>
  );
}

// The reply affordance for one conversation, shared so two surfaces cannot
// drift. The conversation-memory card wants it without Relink.
//
// The gate is the one TimelineActions applies: a `message` row is withheld
// when its contact cannot be reached on the transport that carried it.
function ReplyAction({
  activityId,
  kind,
  emailTarget,
  channelProvider,
  entityType,
  entityId,
  contactId,
  contact,
  contentWithheld,
  prepared,
  onSent,
  businessReply,
}: ReplyActionProps) {
  const t = useT();
  // `null` until the verb is first pressed; the drawer stays mounted from then
  // on, which is what lets it animate out rather than vanish. `seq` counts the
  // opens and keys the composer, so each press gets a composer of its own — a
  // drawer that outlives its close would otherwise reopen on the draft the
  // reader abandoned, and offer to send it again.
  const [reply, setReply] = useState<{
    seq: number;
    open: boolean;
    from: HTMLElement;
  } | null>(null);
  // A business chat is answered through the account's link, not the bot the
  // contact's reachability describes.
  const reachable = useChannelReachable(
    kind === "message" && businessReply === undefined,
    contactId,
    channelProvider,
  );
  // Every send writes an activity, which a seat without the grant is refused.
  const writable = useWritingVerbOffered("draft_reply", contact);
  const answer = rowAnswer(kind);
  // A written-about row is withheld through `email_target`, which the server
  // leaves out for it, so only mail reaches the withheld branch below.
  if (
    !writable ||
    !reachable ||
    (answer === "about" && !offered(emailTarget))
  ) {
    return null;
  }
  const company = answer === "about" ? companyOf(emailTarget) : undefined;
  const withheld = answer === "reply" && contentWithheld;
  // WITHHELD CONTENT IS NOT A PREPARED REPLY. `Write email` is an
  // account-started send with no prior message to answer, so a mark claiming a
  // rule read this thread and worked out an answer would claim exactly the
  // access the row has just been refused.
  const proposed = withheld ? undefined : prepared;
  return (
    <>
      <Button
        variant={proposed ? "ai" : undefined}
        onClick={(event) => {
          const from = event.currentTarget;
          setReply((prior) => ({
            seq: (prior?.seq ?? 0) + 1,
            open: true,
            from,
          }));
        }}
      >
        {proposed?.label ??
          t(
            withheld || answer === "about"
              ? "compose.writeEmail"
              : "compose.reply",
          )}
      </Button>
      {reply !== null && (
        <Suspense fallback={null}>
          <ComposeModal
            key={reply.seq}
            // No anchor when the content is withheld, which is what makes the
            // dialog match the button. `Write email` is an ACCOUNT-STARTED send
            // — ComposeModal's own word for one with no prior message to anchor
            // to — and handing it the withheld activity made it behave like a
            // reply that could not read what it was replying to: `THIS
            // CONVERSATION` re-rendered the row the reader had just been told
            // was not theirs, above a To field useReplyRecipient could resolve
            // nobody into.
            {...composerRecord({
              activityId: withheld ? undefined : activityId,
              entityType,
              entityId,
              contactId,
              company,
            })}
            // `email`, not the withheld row's own kind. ComposeModal reads
            // `message` as a CHANNEL reply and posts to send-message, which
            // needs the conversation it answers — and the anchor is exactly
            // what is withheld here. Passing the original kind left the
            // button's own Send throwing "a channel reply needs the
            // conversation it answers": the dialog opened and could not send.
            //
            // Email is not a fallback, it is what the button says. `Write
            // email` is an account-started send, the same shape the composer
            // uses when there is no prior message at all.
            kind={withheld || company ? "email" : kind}
            // WHY THIS ONE IS BEING ANSWERED, where the caller knows. The drawer
            // reads the thread for itself; what it cannot read is the judgement
            // that put this message in front of a rep, and that judgement is what
            // the steer field is for.
            intent={proposed?.intent}
            draftOnOpen={proposed !== undefined}
            open={reply.open}
            onClose={() => setReply({ ...reply, open: false })}
            onSent={onSent}
            openedFrom={reply.from}
          />
        </Suspense>
      )}
    </>
  );
}

/** A target the server names and does not refuse. */
function offered(target: EmailTarget | undefined): boolean {
  return target !== undefined && target.refusal === undefined;
}

/** The company a written-about row's email goes to, when that is the target. */
function companyOf(target: EmailTarget | undefined): string | undefined {
  return target?.entity_type === "company" ? target.entity_id : undefined;
}

// A company has no one address, so the composer opens on the company itself
// and asks which of its contacts the mail is for. Every other target answers
// on the row.
function composerRecord({
  activityId,
  entityType,
  entityId,
  contactId,
  company,
}: Readonly<{
  activityId: string | undefined;
  entityType: RelinkKind;
  entityId: string;
  contactId: string | undefined;
  company: string | undefined;
}>) {
  if (company !== undefined) {
    return {
      activityId: undefined,
      entityType: "company" as const,
      entityId: company,
      contactId: undefined,
    };
  }
  return { activityId, entityType, entityId, contactId };
}
