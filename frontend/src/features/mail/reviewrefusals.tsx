// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQuery } from "@tanstack/react-query";
import type { components } from "../../api/schema";
import { CitedLaws, FindingWithLaw } from "../../components/citedlaw";
import { lawsOf } from "../../components/citedprovisions";
import { footerFindingsText } from "../../format/footerfindings";
import { sendingCompanyScope } from "../../format/sendingcompany";
import { sendPermissionReasonKey } from "../../format/sendpermissionreason";
import { useLocale, useT } from "../../i18n";
import { communicationContextLabel } from "../../lib/compose-context";
import { fetchReview } from "./fetchreview";
import { refusalCountryText } from "./refusalcountry";

// What a refused message's review says about each recipient. That is the
// address, the country it was judged under, the missing footer details, the
// reason with its law, the category and the sending company.
//
// One drawing for the exception dialog and the held row in the queue, both fed
// the same review. Two renderings of one review would let a row name a different
// recipient or footer gap than the dialog the sender opens from it.

type CommunicationReview = components["schemas"]["CommunicationReview"];
type RefusedRecipient = CommunicationReview["refusals"][number];

/** The review standing over a held message, read once per id and shared with the dialog's own read. */
export function useHeldReview(reviewId: string | null | undefined) {
  return useQuery({
    queryKey: ["communication-review", reviewId],
    queryFn: () => fetchReview(reviewId ?? ""),
    enabled: Boolean(reviewId),
    retry: false,
  });
}

export function ReviewRefusals({
  review,
}: Readonly<{ review: Pick<CommunicationReview, "refusals"> }>) {
  const t = useT();
  const { locale } = useLocale();
  return review.refusals.map((refusal) => (
    <div
      key={`${refusal.address}-${refusal.subject_id ?? ""}-${refusal.category ?? ""}`}
    >
      <p>{refusal.address}</p>
      {refusalCountryText(refusal, t, locale) && (
        <p className="t-caption">{refusalCountryText(refusal, t, locale)}</p>
      )}
      <ConfirmationFooter refusal={refusal} />
      <p className="t-caption">
        <ReasonWithLaw refusal={refusal} />
      </p>
      <p className="t-caption">
        {communicationContextLabel(
          refusal.requested_category ?? refusal.category,
          t,
        ) ?? t("consent.exceptionOtherPurpose")}
      </p>
      <p className="t-caption">
        {sendingCompanyScope(
          refusal.sending_entity_id,
          refusal.sending_entity_name,
          t,
        )}
      </p>
    </div>
  ));
}

function ConfirmationFooter({
  refusal,
}: Readonly<{ refusal: RefusedRecipient }>) {
  const t = useT();
  const { locale } = useLocale();
  return (
    <>
      {refusal.footer_preview?.length ? (
        <div>
          <p>{t("sendPermission.footer.preview")}</p>
          {refusal.footer_preview.map((text) => (
            <p key={text} className="t-caption">
              {text}
            </p>
          ))}
        </div>
      ) : null}
      {refusal.footer_findings?.length ? (
        <p>
          {footerFindingsText(refusal.footer_findings, t, locale)}{" "}
          <CitedLaws provisions={refusal.footer_findings.flatMap(lawsOf)} />
        </p>
      ) : null}
    </>
  );
}

// Why the engine refused this recipient, with the laws it rests on where a pack
// binding the message cites one.
function ReasonWithLaw({ refusal }: Readonly<{ refusal: RefusedRecipient }>) {
  const t = useT();
  const sentence = t(
    sendPermissionReasonKey(refusal.reason_code, {}, refusal.category),
  );
  return <FindingWithLaw sentence={sentence} provisions={lawsOf(refusal)} />;
}
