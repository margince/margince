// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import {
  type QueryKey,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import { Button } from "../../design-system/atoms";
import { useToast } from "../../design-system/toast";
import { type Translator, useLocale, usePlural, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useCanWrite } from "../../lib/capability";
import { writeFailureKey } from "../../lib/connectivity";
import { confirmEffect } from "../../lib/domainquestioncopy";
import {
  problemMessageOf,
  problemStatus,
  refusedForGood,
  unwrap,
  writeMayHaveLanded,
} from "../../lib/problem";
import { DomainReview } from "./worklist.domainreview";
import { type WorklistItem, worklistKey } from "./worklist.queries";

// Answering an undecided domain, from the row that asked.
//
// Its own module rather than more of worklist.row.tsx, the way the briefing
// queue's verbs and the duplicate pair's already are: a source's answer is a
// self-contained piece of work, and the row file decides how work READS rather
// than owning every control it can carry.
//
// The two verbs go to two different stores under two different gates — keeping
// creates the company the triage withheld, discarding writes one seat's own
// capture exclusion — so they are two hooks and not one with a flag.

/**
 * Keeping an undecided domain: the company the triage withheld gets created.
 *
 * The domain is the path, not an id, because that is what identifies an open
 * question — the disposition row's own id never reaches a client.
 */
export function useDomainQuestionKeep(invalidateKeys: readonly QueryKey[]) {
  const t = useT();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (domain: string) => {
      return unwrap(
        await api.POST("/capture/domain-questions/{domain}/keep", {
          params: { path: { domain } },
        }),
        t,
      );
    },
    // A failure refreshes too: a write that may have landed, or a question
    // already gone, shows its true state instead of a stale row.
    onSettled: () => {
      for (const queryKey of invalidateKeys) {
        queryClient.invalidateQueries({ queryKey });
      }
    },
  });
}

/**
 * Discarding an undecided domain: the caller's OWN mail from it stops being
 * captured.
 *
 * A personal rule, never the workspace's. Excluding a domain for everybody is a
 * different act behind a different gate, and this hook cannot reach it — which
 * is deliberate, since the row it is pressed from belongs to one reader.
 */
export function useDomainQuestionDiscard(invalidateKeys: readonly QueryKey[]) {
  const t = useT();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (domain: string) => {
      return unwrap(
        await api.POST("/capture/domain-questions/{domain}/discard", {
          params: { path: { domain } },
        }),
        t,
      );
    },
    onSettled: () => {
      for (const queryKey of invalidateKeys) {
        queryClient.invalidateQueries({ queryKey });
      }
    },
  });
}

/**
 * Keeping a vendor verdict: the domain stays a mail or hosting vendor and no
 * company is created. Only a vendor question offers it.
 */
export function useDomainQuestionKeepVendor(
  invalidateKeys: readonly QueryKey[],
) {
  const t = useT();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (domain: string) => {
      return unwrap(
        await api.POST("/capture/domain-questions/{domain}/keep-vendor", {
          params: { path: { domain } },
        }),
        t,
      );
    },
    onSettled: () => {
      for (const queryKey of invalidateKeys) {
        queryClient.invalidateQueries({ queryKey });
      }
    },
  });
}

/**
 * Confirming a suggested company: the same keep the review's match sends, with
 * the suggestion's id, so the domain and its contacts join that company.
 */
export function useDomainQuestionConfirm(invalidateKeys: readonly QueryKey[]) {
  const t = useT();
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async ({
      domain,
      companyId,
    }: Readonly<{ domain: string; companyId: string }>) => {
      return unwrap(
        await api.POST("/capture/domain-questions/{domain}/keep", {
          params: { path: { domain } },
          body: { company_id: companyId },
        }),
        t,
      );
    },
    onSettled: () => {
      for (const queryKey of invalidateKeys) {
        queryClient.invalidateQueries({ queryKey });
      }
    },
  });
}

// What did not happen, then why and what to do. A write that may have landed
// claims no outcome and asks for a check first. A refusal that will repeat
// names its cause. Only a fault with no stated cause suggests trying again.
function answerFailed(t: Translator, key: MessageKey, error: unknown): string {
  if (writeMayHaveLanded(error)) {
    return t(writeFailureKey(error) ?? "worklist.domainQuestion.mayHaveSaved");
  }
  const status = problemStatus(error);
  const reason =
    status === 404
      ? t("worklist.domainQuestion.refusedGone")
      : status === 409
        ? t("worklist.domainQuestion.refusedAnswered")
        : refusedForGood(error) || writeFailureKey(error) !== null
          ? problemMessageOf(error, t, "")
          : `${problemMessageOf(error, t, "")} ${t("worklist.domainQuestion.failedTryAgain")}`;
  return `${t(key)} ${reason.trim()}`.trim();
}

// No verb is drawn as the expected press: the machine could not tell which
// company this is, and a filled button would repeat its guess. A suggestion
// is confirmed by a person, never linked on its own.
//
// Each button asks whether the row offers it: a control drawn past the
// server's offer is a button that 403s. Confirm and Choose need the company
// grant, because both link the domain to a company. The rarer answers are the
// row menu's (`DomainQuestionMenu`).
export function DomainQuestionAnswer({
  item,
}: Readonly<{ item: WorklistItem }>) {
  if (!useLinksDomain()) return null;
  return (
    <>
      <DomainQuestionConfirm item={item} />
      <DomainQuestionChoose item={item} />
    </>
  );
}

/** Whether the reader may link a domain to a company. */
export function useLinksDomain(): boolean {
  return useCanWrite("company", "update");
}

/** Confirms the company Margince suggests; nothing where it suggests none. */
export function DomainQuestionConfirm({
  item,
}: Readonly<{ item: WorklistItem }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const toast = useToast();
  const confirm = useDomainQuestionConfirm([worklistKey]);
  const domain = item.id;
  const context = item.domain_context;
  const suggestion = context?.suggested_company;
  if (!suggestion) return null;
  return (
    <Button
      action="confirmMatch"
      pending={confirm.isPending}
      title={confirmEffect(
        { t, plural, locale },
        domain,
        suggestion.name,
        context,
      )}
      onClick={() =>
        confirm.mutate(
          { domain, companyId: suggestion.id },
          {
            onSuccess: () => toast.show(t("worklist.domainQuestion.confirmed")),
            onError: (error) =>
              toast.show(
                answerFailed(t, "worklist.domainQuestion.confirmFailed", error),
                { tone: "danger" },
              ),
          },
        )
      }
    >
      {t("worklist.domainQuestion.confirmNamed", { name: suggestion.name })}
    </Button>
  );
}

/** Picks the company in the domain review. */
export function DomainQuestionChoose({
  item,
}: Readonly<{ item: WorklistItem }>) {
  const t = useT();
  const [review, setReview] = useState(false);
  return (
    <>
      <Button action="chooseCompany" onClick={() => setReview(true)}>
        {t(
          item.domain_context?.suggested_company
            ? "worklist.domainQuestion.chooseAnother"
            : "worklist.domainQuestion.choose",
        )}
      </Button>
      {review && (
        <DomainReview domain={item.id} onClose={() => setReview(false)} />
      )}
    </>
  );
}

// The answers a reader reaches for less often, as lines of the row's menu.
export function DomainQuestionMenu({ item }: Readonly<{ item: WorklistItem }>) {
  const t = useT();
  const toast = useToast();
  const keep = useDomainQuestionKeep([worklistKey]);
  const discard = useDomainQuestionDiscard([worklistKey]);
  const keepVendor = useDomainQuestionKeepVendor([worklistKey]);
  const busy = keep.isPending || discard.isPending || keepVendor.isPending;
  const domain = item.id;
  const { actions } = item;
  const failed = (key: MessageKey) => (error: unknown) =>
    toast.show(answerFailed(t, key, error), { tone: "danger" });
  return (
    <>
      {actions.includes("keep") &&
        item.domain_reason_code !== "forwarded_identity" && (
          <Button
            action="createCompany"
            variant="ghost"
            disabled={busy}
            onClick={() =>
              keep.mutate(domain, {
                onSuccess: () => toast.show(t("worklist.verb.domainKept")),
                onError: failed("worklist.verb.domainKeepFailed"),
              })
            }
          >
            {t("worklist.verb.keep")}
          </Button>
        )}
      {actions.includes("keep_as_vendor") && (
        <Button
          action="keepAsVendor"
          variant="ghost"
          disabled={busy}
          onClick={() =>
            keepVendor.mutate(domain, {
              onSuccess: () =>
                toast.show(t("worklist.verb.domainKeptAsVendor")),
              onError: failed("worklist.verb.domainKeepAsVendorFailed"),
            })
          }
        >
          {t("worklist.verb.keepAsVendor")}
        </Button>
      )}
      {actions.includes("discard") && (
        <Button
          action="exclude"
          variant="ghost"
          disabled={busy}
          title={t("worklist.domainQuestion.stopCapturingEffect", { domain })}
          onClick={() =>
            discard.mutate(domain, {
              onSuccess: () => toast.show(t("worklist.verb.domainDiscarded")),
              onError: failed("worklist.verb.domainDiscardFailed"),
            })
          }
        >
          {t("worklist.verb.discard")}
        </Button>
      )}
    </>
  );
}
