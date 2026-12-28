import { useId } from "react";
import { AppLink } from "../../design-system/applink";
import { Button, Modal } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { DrawerBody, DrawerHead } from "../../design-system/drawerbands";
import { Heading } from "../../design-system/heading";
import { Stamp } from "../../design-system/icons";
import { WriteRefused } from "../../design-system/querystates";
import { useT } from "../../i18n";
import { useApproval } from "../../lib/approvalread";
import { isGone } from "../../lib/problem";
import { useUrlParams } from "../../lib/urlstate";
import { worklistKey } from "../../lib/workkeys";
import { worklistHistoryHref } from "../../lib/worklistrouting";
import { ApprovalBundleReview } from "../worklist/worklist.bundle";
import { ApprovalProposal } from "./approvalproposal";
import { ApprovalRow } from "./approvalrow";

export { APPROVAL_PARAM, approvalHref } from "../../lib/approvalhref";

import { APPROVAL_PARAM } from "../../lib/approvalhref";

/**
 * One decision, fetched whole and answered in a drawer: the same ApprovalRow
 * the record page draws, posting to the same endpoint, so no surface that
 * opens it adds authority of its own.
 */
export function ApprovalDecisionDrawer({
  approvalId,
  open,
  onClose,
  returnFocusTo,
}: Readonly<{
  approvalId: string;
  open: boolean;
  onClose: () => void;
  returnFocusTo?: () => HTMLElement | null;
}>) {
  const t = useT();
  const titleId = useId();
  return (
    <Modal
      open={open}
      onClose={onClose}
      labelledBy={titleId}
      intent="drawer-reading"
      returnFocusTo={returnFocusTo}
    >
      <DrawerHead>
        <Heading size="large" id={titleId} className="t-h2">
          {t("worklist.decision.title")}
        </Heading>
      </DrawerHead>
      <DrawerBody>
        <ApprovalDecision approvalId={approvalId} onAlreadyDecided={onClose} />
      </DrawerBody>
    </Modal>
  );
}

/**
 * One decision, answered where it is drawn: the drawer's body, and the body of
 * any surface that already has the room. Mounted only where it is shown, so a
 * queue of decisions fires no read per row nobody opened.
 */
export function ApprovalDecision({
  approvalId,
  onAlreadyDecided,
}: Readonly<{ approvalId: string; onAlreadyDecided?: () => void }>) {
  const t = useT();
  const approval = useApproval(approvalId);
  const usable = approval.data?.kind ? approval.data : undefined;
  // A notice outlives its decision, so a link can arrive after somebody
  // answered it. That reads as the answer, with nothing left to press.
  const pending = usable?.status === "pending";
  if (usable?.bundle_id && pending) {
    return <ApprovalBundleReview approval={usable} />;
  }
  if (usable) {
    return (
      <ApprovalRow
        approval={usable}
        decided={!pending}
        extraInvalidateKeys={[worklistKey]}
        onAlreadyDecided={onAlreadyDecided}
      />
    );
  }
  if (approval.isPending) {
    return <p>{t("worklist.decision.loading")}</p>;
  }
  // A notice outlives the request it announced: a 404 is an answered or
  // withdrawn request, and only another failure is worth a retry.
  if (!approval.isError || isGone(approval.error)) {
    return (
      <Callout
        kind="standing"
        icon={Stamp}
        title={t("worklist.decision.gone")}
        actions={
          <AppLink className="btn btn-link" href={worklistHistoryHref()}>
            {t("worklist.decision.goneLink")}
          </AppLink>
        }
      >
        {t("worklist.decision.goneNext")}
      </Callout>
    );
  }
  return (
    <WriteRefused
      titleKey="worklist.decision.unavailable"
      error={approval.error}
      actions={
        <Button onClick={() => approval.refetch()}>{t("common.retry")}</Button>
      }
    />
  );
}

/**
 * What a pending decision would do, without its verbs, for a card that asks
 * the question and answers it in the drawer. The read is the one the drawer
 * makes, so opening it after costs nothing. Nothing until it has an answer.
 */
export function ApprovalProposalPreview({
  approvalId,
  className,
}: Readonly<{ approvalId: string; className?: string }>) {
  const approval = useApproval(approvalId);
  const usable = approval.data?.kind ? approval.data : undefined;
  return usable?.status === "pending" ? (
    <ApprovalProposal approval={usable} className={className} />
  ) : null;
}

/** The decision the address names, open over Home until the reader closes it. */
export function LinkedApprovalDrawer() {
  const [params, setParams] = useUrlParams();
  const approvalId = params.get(APPROVAL_PARAM) ?? "";
  const close = () => {
    const next = new Map(params);
    next.delete(APPROVAL_PARAM);
    setParams(next);
  };
  return (
    <ApprovalDecisionDrawer
      approvalId={approvalId}
      open={approvalId !== ""}
      onClose={close}
    />
  );
}
