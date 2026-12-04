// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation } from "@tanstack/react-query";
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { useLocale, useT } from "../../i18n";
import type { Locale } from "../../i18n/locale";
import {
  problemCodeOf,
  problemFieldErrorsOf,
  problemMessageOf,
  throwProblem,
} from "../../lib/problem";
import type { RewriteVerb } from "../../lib/rewrites";
import type { ComposeThread } from "./composeanchor";
import type { DealRoute } from "./composedealrecipient";
import type { DraftAsk, FollowUp } from "./composedraftcall";

import {
  draftingSubject,
  keptTag,
  modelWrote,
  servedUntouched,
  useDraftMutation,
} from "./composedraftcall";
import type { DraftNeed, PendingAction } from "./composedraftcontext";
import { fillFromDraft } from "./composedraftfill";
import type { ComposeFields } from "./composefields";
import type { RelinkKind } from "./composerelink";

type Activity = components["schemas"]["Activity"];
type Rejection = { profileId: string; draftRef: string };

// What rejecting a draft needs: the reference to name and the profile that
// served it. Non-null when the judgment has a subject.
function rejectionTarget(
  draftRef: string | null,
  voiceProfileId: string | null,
): Rejection | null {
  if (draftRef === null || voiceProfileId === null) {
    return null;
  }
  return { profileId: voiceProfileId, draftRef };
}

// Whether a precondition the reader could meet holds the draft button back.
// A draft in flight keeps the button live with a turning mark.
function draftBlocked(
  state: Readonly<{
    busy: boolean;
    answering: string | undefined;
    intent: string;
    anchorActivity: Activity | undefined;
    needsRecipient: boolean;
  }>,
): boolean {
  if (state.busy) {
    return true;
  }
  if (!state.answering) {
    return !state.intent.trim() || state.needsRecipient;
  }
  return (
    !state.anchorActivity ||
    state.anchorActivity.content_state === "withheld" ||
    state.needsRecipient
  );
}

// An account or deal draft is written for a known contact, so it waits for
// one in To. A record with none has nobody to write it for.
function draftNeed(groundable: boolean, recipient: DraftRecipient): DraftNeed {
  if (!groundable || recipient.recipientId) {
    return null;
  }
  if (recipient.route) {
    return recipient.noContacts ? "dealContacts" : "dealRecipient";
  }
  return recipient.noContacts ? "contacts" : "recipient";
}

/** Whom an account or deal draft is written for: the first known contact in To. */
type DraftRecipient = Readonly<{
  recipientId: string;
  noContacts: boolean;
  /** Set on a deal composer: the route that reaches the recipient. */
  route?: DealRoute;
}>;

// A 404 on a reply is the anchor being gone: the activity read still answers
// 200 for an archived row. Without an anchor, a 404 means the record is gone.
function draftErrorOf(
  draft: Readonly<{ isError: boolean; error: unknown; variables?: DraftAsk }>,
  anchorFailed: boolean,
  answering: string | undefined,
  t: ReturnType<typeof useT>,
): string | null {
  if (anchorFailed) {
    return t("compose.threadFailed");
  }
  if (!draft.isError) {
    return null;
  }
  // The rewrite path's own length refusal reads as the composer's, not a fault.
  const tooLong = problemFieldErrorsOf(draft.error).some(
    (fault) => fault.code === "too_long",
  );
  if (draft.variables?.verb && tooLong) {
    return t("compose.rewriteTooLong");
  }
  if (answering && problemCodeOf(draft.error) === "not_found") {
    return t("compose.anchorGone");
  }
  return problemMessageOf(draft.error, t);
}

// The voice draft: asking the model for words, rewriting them, and rejecting
// a served draft so the voice profile learns it missed.
export function useVoiceDraft({
  open,
  fields,
  answering,
  entityType,
  entityId,
  followUp,
  projectId,
  recipient,
  groundable,
  thread,
  bodyId,
  voiceProfileId,
  sendPending,
  sourceBlocked,
}: Readonly<{
  open: boolean;
  fields: ComposeFields;
  answering: string | undefined;
  entityType: RelinkKind;
  entityId: string;
  followUp?: FollowUp;
  /** The project the picker holds, which grounds the draft. */
  projectId: string;
  recipient: DraftRecipient;
  groundable: boolean;
  thread: ComposeThread;
  bodyId: string;
  voiceProfileId: string | null;
  sendPending: boolean;
  sourceBlocked?: boolean;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const { account, draftEpoch, body, html, intent } = fields;
  const { recipientId } = recipient;

  // A draft raises the provenance band above the body and pushes the words
  // past the fold. After the paint, the body scrolls back into view.
  // "nearest" moves nothing when the body already fits, as on a rewrite.
  const revealDraftedBody = () => {
    globalThis.requestAnimationFrame(() => {
      // jsdom has no scrollIntoView; the browser has one.
      document.getElementById(bodyId)?.scrollIntoView?.({ block: "nearest" });
    });
  };

  // The last model draft that reached the body, so it arrives as a model's
  // words do. A held-back draft never shows, nor words no model wrote.
  const [drafted, setDrafted] = useState<string | null>(null);
  // The words on screen before the last rewrite verb, and the words it left.
  // Undo brings them back while the rewrite's words still stand.
  const [rewritten, setRewritten] = useState<{
    before: Readonly<{ text: string; html: string }>;
    after: string;
  } | null>(null);

  const draft = useDraftMutation({
    entityId,
    onUnavailable: (reason) => fields.setDraftUnavailable(reason),
    onDrafted: (result, ask) => {
      const written = fillFromDraft(result, {
        subject: fields.subject,
        body,
        toEmpty: fields.to.length === 0,
        copies: [...fields.cc, ...fields.bcc],
        rewrite: ask.rewrite === true || result.revised === true,
        setSubject: fields.setSubject,
        setBody: fields.adoptDraftedBody,
        setServedBody: fields.setServedBody,
        setTo: fields.setTo,
        setDraftRef: fields.setDraftRef,
        setProvenance: fields.setProvenance,
        setReasoning: account.setReasoning,
        setScope: account.setScope,
        fromInstruction: !ask.verb,
        context: fields.context,
        reasonFromDraft: fields.reasonFromDraft,
        setContext: fields.setContext,
        setMeetingEvidence: fields.setMeetingEvidence,
        setReasonFromDraft: fields.setReasonFromDraft,
      });
      // The rep's words stood in the way, so say the new draft was dropped.
      fields.setDraftKept(!written);
      if (written) {
        // A pick counts once its words are on screen; a kept body keeps its own.
        if (ask.language) fields.setLanguage(ask.language);
        if (!ask.verb) fields.setDraftedIntent(ask.intent);
        setDrafted(modelWrote(result.draft) ? result.draft.body : null);
        setRewritten(
          ask.verb
            ? {
                before: { text: ask.body, html: ask.html },
                after: result.draft.body,
              }
            : null,
        );
      }
      revealDraftedBody();
    },
    resetUnavailable: () => {
      fields.setDraftUnavailable(null);
      fields.setDraftKept(false);
    },
    onSkipped: (ask) => {
      if (open && ask.activityId === answering && ask.entityId === entityId)
        fields.setDraftKept(true);
    },
    isCurrent: (ask) =>
      open &&
      ask.epoch === draftEpoch.current &&
      ask.body === body &&
      ask.html === html &&
      ask.intent === intent &&
      (answering !== undefined ||
        ask.subject === draftingSubject(fields.subject)) &&
      ask.activityId === answering &&
      ask.entityId === entityId &&
      ask.entityType === entityType &&
      ask.grounding.recipientId === recipientId &&
      ask.dealRoute?.companyId === recipient.route?.companyId &&
      ask.grounding.dealId === account.dealId &&
      ask.grounding.projectId === projectId,
    t,
  });

  // Rejecting is a judgment with its own control, never a side effect of
  // closing. The reference is deterministic, so a guessed rejection would
  // stand in for a later identical draft that is sent.
  const rejectable = rejectionTarget(fields.draftRef, voiceProfileId);
  const discard = useMutation({
    mutationFn: async (rejected: Rejection) => {
      const { error, response } = await api.POST(
        "/voice-profiles/{id}/draft-rejections",
        {
          params: { path: { id: rejected.profileId } },
          body: { draft_ref: rejected.draftRef },
        },
      );
      // Only a real 2xx landed. A bodiless gateway 5xx has a falsy `error`,
      // and the server's signal would still be open.
      if (!response.ok) {
        throwProblem(error || { title: t("compose.actionFailed") });
      }
    },
    onMutate: () => {
      // A rejection and a send are rival verdicts on one draft. Dropping the
      // reference now means a racing send carries no draft at all.
      fields.setDraftRef(null);
    },
    onError: (_error, rejected) => {
      // The signal is still open, so the reference returns and stays retryable.
      fields.setDraftRef(rejected.draftRef);
    },
    onSuccess: () => {
      // The rejected words go; the recipients and the project tag are the
      // rep's and stay.
      fields.setSubject((current) => keptTag(current));
      fields.clearRejected();
    },
  });

  // While a rejection is in flight, nothing else may act on its draft. The
  // text stays frozen, so a returned reference names the words on screen.
  const rejectionInFlight = discard.isPending;
  const ask = (
    turn: Readonly<{ verb?: RewriteVerb; language?: Locale }> = {},
  ): DraftAsk => {
    const language = turn.language ?? fields.language;
    return {
      activityId: answering,
      subject: draftingSubject(fields.subject),
      entityType,
      entityId,
      followUp,
      dealRoute: recipient.route,
      intent,
      epoch: draftEpoch.current,
      body,
      html,
      grounding: { ...account.grounding, recipientId, projectId },
      ...(turn.verb === undefined ? {} : { verb: turn.verb, reader: locale }),
      ...(language ? { language } : {}),
      // A pick replaces only the model's untouched words. Over the rep's own
      // words it waits for a model revision.
      rewrite:
        turn.verb !== undefined ||
        (turn.language !== undefined &&
          servedUntouched({ text: body, html, served: fields.servedBody })),
    };
  };
  // A press reads the words of the last commit, as a fresh closure would. The
  // verbs keep one identity, so the draft band skips the body's keystrokes.
  const latestAsk = useRef(ask);
  useLayoutEffect(() => {
    latestAsk.current = ask;
  });
  const { mutate } = draft;
  const run = useCallback(() => mutate(latestAsk.current()), [mutate]);
  const rewrite = useCallback(
    (verb: RewriteVerb) => mutate(latestAsk.current({ verb })),
    [mutate],
  );
  const pending = draft.isPending;
  const disabled = draftBlocked({
    busy: rejectionInFlight || sendPending || sourceBlocked === true,
    answering,
    intent,
    anchorActivity: thread.anchorActivity,
    needsRecipient: groundable && !recipientId,
  });
  const error = draftErrorOf(draft, thread.anchorRead.failed, answering, t);
  const control = useMemo<PendingAction>(
    () => ({ run, pending, disabled, error }),
    [run, pending, disabled, error],
  );
  const discardControl = rejectable
    ? {
        run: () => discard.mutate(rejectable),
        pending: discard.isPending,
        disabled: sendPending,
        error: discard.isError ? problemMessageOf(discard.error, t) : null,
      }
    : null;
  return {
    draft,
    control,
    discardControl,
    rejectionInFlight,
    drafted,
    need: draftNeed(groundable, recipient),
    // A rewrite replaces the body, so it waits for any draft in flight.
    rewrite,
    // An edit of the words, back to the ones the rep had: their marks return too.
    undoRewrite:
      rewritten && body === rewritten.after && !draft.isPending
        ? () => {
            fields.editBody(rewritten.before);
            setRewritten(null);
          }
        : null,
    // The words on screen, written again in another language under the same ask.
    relanguage: (language: Locale) => draft.mutate(ask({ language })),
  };
}

export type VoiceDraft = ReturnType<typeof useVoiceDraft>;

// The verb that opened the composer promised a draft. So the draft starts once
// it can be asked for, once per opening, and never over words on screen.
export function useDraftOnOpen({
  open,
  asked,
  mail,
  settled,
  held,
  body,
  control,
}: Readonly<{
  open: boolean;
  asked: boolean | undefined;
  /** A channel reply has no drafting to start. */
  mail: boolean;
  /** A saved draft has had its chance to come back. */
  settled: boolean;
  held: boolean;
  body: string;
  control: PendingAction;
}>) {
  const started = useRef(false);
  const wanted = open && asked === true && mail;
  const ready = settled && body === "";
  const { run, disabled, pending } = control;
  useEffect(() => {
    if (!wanted) {
      started.current = false;
      return;
    }
    if (held) {
      started.current = true;
      return;
    }
    if (started.current || !ready || disabled || pending) return;
    started.current = true;
    run();
  }, [wanted, ready, held, disabled, pending, run]);
}
