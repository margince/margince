import { Suspense, useState } from "react";
import type { components } from "../../api/schema";
import { useWritingVerbOffered } from "../../components/activitygate";
import { Button } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { useT } from "../../i18n";
import { lazy } from "../../i18n/lazy";
import type { ChannelReplyProps } from "../../lib/channelreply";
import { useChannelReachable } from "./composereachability";
import type { RelinkKind } from "./composerelink";
import { useCheckFollowUp } from "./followupguard";
import { InvitationAnswer } from "./invitationanswer";
import { rowAnswer } from "./rowanswer";

// The composer loads when the reader presses Reply, not with the row.
const ComposeModal = lazy(async () => ({
  default: (await import("./compose")).ComposeModal,
}));

type EmailTarget = components["schemas"]["ActivityEmailTarget"];
type BusinessReply = components["schemas"]["ActivityBusinessReply"];

// An invitation asks for an RSVP, so its answers stand where the reply would,
// and `onSent` hears an answer. Every reply surface passes through here.
export function ChannelReplyAction(props: ChannelReplyProps) {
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
  contact: ChannelReplyProps["contact"];
}>) {
  const t = useT();
  if (!useWritingVerbOffered("draft_reply", contact)) return null;
  return (
    <Button reason={t(`compose.businessReply.${refusal}`)}>
      {t("compose.reply")}
    </Button>
  );
}

function verbVariant(proposed: ChannelReplyProps["prepared"]) {
  if (!proposed) return undefined;
  return proposed.filled ? "ai" : "aiQuiet";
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
}: ChannelReplyProps) {
  const t = useT();
  // `null` until the verb is first pressed; the drawer stays mounted from then
  // on, which is what lets it animate out rather than vanish. `seq` counts the
  // opens and keys the composer, so each press gets a composer of its own — a
  // drawer that outlives its close would otherwise reopen on the draft the
  // reader abandoned, and offer to send it again.
  const [reply, setReply] = useState<{
    seq: number;
    prepared: ChannelReplyProps["prepared"];
    open: boolean;
    from: HTMLElement;
  } | null>(null);
  // A business chat is answered through the account's link, not the bot the
  // contact's reachability describes.
  const check = useCheckFollowUp();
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
        variant={verbVariant(proposed)}
        pending={check.pending}
        onClick={(event) => {
          const from = event.currentTarget;
          const open = () =>
            setReply((prior) => ({
              seq: (prior?.seq ?? 0) + 1,
              open: true,
              prepared: proposed,
              from,
            }));
          check.beforeOpen(proposed?.guard, activityId, open);
        }}
      >
        {proposed?.label ??
          t(
            withheld || answer === "about"
              ? "compose.writeEmail"
              : "compose.reply",
          )}
      </Button>
      <FollowUpWarning refused={check.refused} />
      {reply !== null && (
        <Suspense fallback={null}>
          <ComposeModal
            key={reply.seq}
            followUpGuard={reply.prepared?.guard}
            // No anchor when the content is withheld, so the dialog matches the
            // button. `Write email` is an account-started send with no prior
            // message to anchor to. Given the withheld activity, it acted as a
            // reply that could not read its original. It showed the row the
            // reader was told was not theirs.
            {...composerRecord({
              activityId: withheld ? undefined : activityId,
              entityType,
              entityId,
              contactId,
              company,
            })}
            // `email`, not the withheld row's own kind. ComposeModal reads
            // `message` as a channel reply and posts to send-message, which
            // needs the conversation it answers. That anchor is withheld here.
            // The original kind made Send throw "a channel reply needs the
            // conversation it answers". Email is what the button says.
            kind={withheld || company ? "email" : kind}
            // Why this one is being answered, where the caller knows. The drawer
            // reads the thread itself. It cannot read the judgement that put
            // this message in front of a rep, which is what the steer field
            // is for.
            intent={reply.prepared?.intent}
            draftOnOpen={reply.prepared !== undefined}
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

function FollowUpWarning({ refused }: Readonly<{ refused: boolean }>) {
  const t = useT();
  return refused ? (
    <ErrorLine inline>{t("worklist.ask.task_unchecked")}</ErrorLine>
  ) : null;
}
