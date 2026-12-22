// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useId, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { ifMatch, requireVersion } from "../../api/version";
import { Button, Field, Modal } from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { DateInput, isoOrBlank } from "../../design-system/dateinput";
import { DialogCancel } from "../../design-system/dialogcancel";
import {
  DrawerBody,
  DrawerFoot,
  DrawerHead,
} from "../../design-system/drawerbands";
import { ErrorLine } from "../../design-system/errorline";
import { refuseUnreadableField } from "../../design-system/formvalidity";
import { Heading } from "../../design-system/heading";
import { WriteRefused } from "../../design-system/querystates";
import { Select } from "../../design-system/select";
import { useT } from "../../i18n";
import { CONTRACT_STATUS_LABEL } from "../../lib/contractstatus";
import { useHealthScope } from "../../lib/healthscope";
import { labelFor } from "../../lib/labelfor";
import { unwrap } from "../../lib/problem";
import { type ContractDraft, draftProblem, pricedIn } from "./contractform";
import { renewContract } from "./contractrenewal";
import { renewDraftOf } from "./contracttermsbody";
import {
  ContractTermsFields,
  useContractCurrency,
  useTermsFaults,
} from "./contracttermsfields";

// The three transitions a signed agreement goes through after it is recorded:
// renew, assert a status, record a cancellation.

type Contract = components["schemas"]["Contract"];
type ContractStatus = NonNullable<Contract["status"]>;

// A status a contract can only ARRIVE at through renewal — the server sets it
// on the predecessor, in the same transaction that creates the successor
// (Store.Renew, contract_lifecycle.go). Asserting it directly is a transition
// refuseInvalidTransition refuses, so it is never offered here.
const ASSERTABLE_STATUSES: ContractStatus[] = [
  "draft",
  "active",
  "expired",
  "cancelled",
];

// A terminal status has no valid transition out of it but a same-status no-op
// (refuseInvalidTransition, contract_lifecycle.go), so offering "change status"
// there is a control that can only refuse — #3573/#3700's reasoning already
// applies to the plan's write controls. Cancel is NOT gated on it: Store.Cancel
// (companycontracts.tsx) is a plain column patch with no status check.
export function isTerminalContractStatus(status: Contract["status"]): boolean {
  return (
    status === "expired" || status === "cancelled" || status === "superseded"
  );
}

// The company's own deals, for the picker below — every status, not only
// `open`: a renewal is usually recorded after the opportunity that won it has
// already closed, so filtering to `open` would hide the one deal a renewal is
// most often actually tied to.
function dealsForCompany(companyId: string, readerScope: string) {
  return {
    queryKey: ["companyDeals", companyId, readerScope],
    queryFn: async () => {
      const data = unwrap(
        await api.GET("/deals", {
          params: { query: { company_id: companyId, limit: 100 } },
        }),
      );
      return data?.data ?? [];
    },
  };
}

export function ContractRenewModal({
  contract,
  open,
  onClose,
}: Readonly<{
  contract: Contract;
  open: boolean;
  onClose: () => void;
}>) {
  const t = useT();
  const titleId = useId();
  const formId = useId();
  const queryClient = useQueryClient();
  const [draft, setDraft] = useState<ContractDraft>(renewDraftOf(contract));
  // Never seeded from the predecessor — see renewalBody's comment: the
  // successor's deal is a fresh answer, not a carried-over one.
  const [dealId, setDealId] = useState("");
  const {
    base: baseCurrency,
    currency: contractCurrency,
    unread: currencyUnread,
  } = useContractCurrency(draft.currency);
  // The counterparty is withheld from a reader admitted through the DEAL who
  // cannot open the company (masked_fields names it). They may still renew —
  // write authority follows the deal — so the modal keeps working and the deal
  // picker, which can only be filled by listing that company's deals, says why
  // it is not there rather than showing an empty list that reads as "no deals".
  const anchor = contract.company_id;
  const readerScope = useHealthScope();
  const deals = useQuery({
    ...dealsForCompany(anchor ?? "", readerScope ?? ""),
    enabled: open && anchor != null && readerScope !== undefined,
  });

  // Re-seed when a different row's renewal opens, or the form keeps the
  // previous agreement's title and basis.
  // biome-ignore lint/correctness/useExhaustiveDependencies: contract.id decides whether to reseed; the object itself would reseed on every refetch of the same row, discarding an in-progress edit.
  useEffect(() => {
    if (open) {
      setDraft(renewDraftOf(contract));
      setDealId("");
    }
  }, [open, contract.id]);

  const renew = useMutation({
    mutationFn: async (submitted: {
      predecessor: Contract;
      draft: ContractDraft;
      dealId: string;
    }) =>
      renewContract(submitted.predecessor, submitted.draft, submitted.dealId),
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["companyContracts", contract.company_id],
      });
      queryClient.invalidateQueries({
        queryKey: ["company360", contract.company_id],
      });
      onClose();
    },
  });

  const invalid = draftProblem(draft);
  const [terms, termsRoot] = useTermsFaults(draft, setDraft);
  const refusedRest = terms.rest(renew.error);
  const close = () => {
    renew.reset();
    terms.clear();
    onClose();
  };

  return (
    <Modal open={open} onClose={close} labelledBy={titleId} intent="drawer">
      <DrawerHead>
        <Heading size="large" id={titleId}>
          {t("contracts.renew.title")}
        </Heading>
      </DrawerHead>
      <DrawerBody>
        {/* Not native validation: a browser's step rule refuses amounts that
            draftProblem and the server accept. */}
        <form
          id={formId}
          ref={termsRoot}
          className="form-stack"
          noValidate
          onSubmit={(event) => {
            event.preventDefault();
            if (refuseUnreadableField(event.currentTarget)) {
              return;
            }
            if (invalid === null && !terms.refused()) {
              renew.mutate(
                {
                  predecessor: contract,
                  draft: pricedIn(draft, baseCurrency),
                  dealId,
                },
                { onError: terms.showRefusal },
              );
            }
          }}
        >
          <p>{t("contracts.renew.hint")}</p>
          <ContractTermsFields
            draft={draft}
            setDraft={terms.setDraft}
            currency={contractCurrency}
            currencyUnread={currencyUnread}
            errors={terms.errors}
          />
          {/* Never required: the server accepts a renewal with no deal. */}
          {anchor == null ? (
            <Callout
              kind="standing"
              title={t("contracts.renew.dealWithheldTitle")}
            >
              {t("contracts.renew.dealWithheldCompany")}
            </Callout>
          ) : (
            <Field
              label={t("contracts.renew.deal")}
              hint={t("contracts.renew.dealHint")}
            >
              {(props) => (
                <Select
                  {...props}
                  value={dealId}
                  onChange={setDealId}
                  disabled={deals.isPending}
                  options={[
                    { value: "", label: t("contracts.renew.dealNone") },
                    ...(deals.data ?? []).map((deal) => ({
                      value: deal.id,
                      label: deal.name,
                    })),
                  ]}
                />
              )}
            </Field>
          )}
        </form>
        <WriteRefused
          titleKey="contracts.renew.notSaved"
          message={refusedRest}
        />
      </DrawerBody>
      <DrawerFoot className="actions">
        <DialogCancel onClose={close}>{t("create.cancel")}</DialogCancel>
        <Button
          type="submit"
          form={formId}
          variant="primary"
          reason={invalid ? t(invalid) : undefined}
          pending={renew.isPending}
        >
          {t("contracts.renew.submit")}
        </Button>
      </DrawerFoot>
    </Modal>
  );
}

// A status is a fact a human asserted, never inferred from a date — the same
// invariant contract_lifecycle.go states. This is that assertion's
// only door: one Select, one submit, and the version the row was read at.
async function changeContractStatus(
  contract: Contract,
  status: ContractStatus,
): Promise<Contract> {
  return unwrap(
    await api.POST("/contracts/{id}/status", {
      params: {
        path: { id: contract.id },
        ...ifMatch(requireVersion(contract.version)),
      },
      body: { status },
    }),
  );
}

export function ContractStatusModal({
  contract,
  open,
  onClose,
}: Readonly<{
  contract: Contract;
  open: boolean;
  onClose: () => void;
}>) {
  const t = useT();
  const titleId = useId();
  const queryClient = useQueryClient();
  const [status, setStatus] = useState<ContractStatus>(
    contract.status ?? "draft",
  );

  // biome-ignore lint/correctness/useExhaustiveDependencies: contract.id decides whether to reseed; the object itself would reseed on every refetch of the same row, discarding an in-progress edit.
  useEffect(() => {
    if (open) {
      setStatus(contract.status ?? "draft");
    }
  }, [open, contract.id]);

  const assert = useMutation({
    mutationFn: async (submitted: {
      contract: Contract;
      status: ContractStatus;
    }) => changeContractStatus(submitted.contract, submitted.status),
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["companyContracts", contract.company_id],
      });
      queryClient.invalidateQueries({
        queryKey: ["company360", contract.company_id],
      });
      onClose();
    },
  });

  return (
    <Modal open={open} onClose={onClose} labelledBy={titleId} intent="form">
      <Heading size="large" id={titleId} className="modal-title">
        {t("contracts.statusChange.title")}
      </Heading>

      <div className="form-stack">
        <Field label={t("contracts.statusChange.label")}>
          {(props) => (
            <Select
              {...props}
              value={status}
              onChange={(value) => setStatus(value as ContractStatus)}
              options={ASSERTABLE_STATUSES.map((value) => ({
                value,
                label: t(labelFor(CONTRACT_STATUS_LABEL, value)),
              }))}
            />
          )}
        </Field>
        {/* No transition leaves a terminal status, so the reader is told before
            the save rather than finding the menu item gone after it. */}
        {isTerminalContractStatus(status) && status !== contract.status && (
          <Callout
            tone="warning"
            kind="standing"
            title={t("contracts.statusChange.finalTitle", {
              status: t(labelFor(CONTRACT_STATUS_LABEL, status)),
            })}
          >
            {t("contracts.statusChange.finalBody")}
          </Callout>
        )}
        <ErrorLine error={assert.error} />
      </div>
      <div className="actions">
        <DialogCancel onClose={onClose}>{t("create.cancel")}</DialogCancel>
        {/* recordAssignment (patch.go) records a SET regardless of whether
            the new value equals the old one, so a same-status submit would
            still bump the row's version and write an audit row + a from==to
            contract.status_changed event — a write nobody asked for. */}
        <Button
          variant="primary"
          reason={
            status === contract.status
              ? t("contracts.statusChange.errSame")
              : undefined
          }
          pending={assert.isPending}
          onClick={() => assert.mutate({ contract, status })}
        >
          {t("contracts.statusChange.submit")}
        </Button>
      </div>
    </Modal>
  );
}

// Cancellation is two facts and NO state change — the same invariant
// Store.Cancel's own comment states. The customer stays under contract until
// the effective date; only the row's "ends" reading moves, not its status.
async function cancelContract(
  contract: Contract,
  noticeOn: string,
  effectiveOn: string,
): Promise<Contract> {
  return unwrap(
    await api.POST("/contracts/{id}/cancellation", {
      params: {
        path: { id: contract.id },
        ...ifMatch(requireVersion(contract.version)),
      },
      body: {
        cancellation_notice_on: noticeOn,
        cancellation_effective_on: effectiveOn,
      },
    }),
  );
}

export function ContractCancelModal({
  contract,
  open,
  onClose,
}: Readonly<{
  contract: Contract;
  open: boolean;
  onClose: () => void;
}>) {
  const t = useT();
  const titleId = useId();
  const queryClient = useQueryClient();
  const [noticeOn, setNoticeOn] = useState("");
  const [effectiveOn, setEffectiveOn] = useState("");

  // biome-ignore lint/correctness/useExhaustiveDependencies: contract.id decides whether to reseed; the object itself would reseed on every refetch of the same row, discarding an in-progress edit.
  useEffect(() => {
    if (open) {
      setNoticeOn(contract.cancellation_notice_on ?? "");
      setEffectiveOn(contract.cancellation_effective_on ?? "");
    }
  }, [open, contract.id]);

  const cancel = useMutation({
    mutationFn: async (submitted: {
      contract: Contract;
      noticeOn: string;
      effectiveOn: string;
    }) =>
      cancelContract(
        submitted.contract,
        submitted.noticeOn,
        submitted.effectiveOn,
      ),
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ["companyContracts", contract.company_id],
      });
      queryClient.invalidateQueries({
        queryKey: ["company360", contract.company_id],
      });
      onClose();
    },
  });

  // Mirrors the two CHECK constraints contractCheckError names
  // (contract_lifecycle.go): a cancellation cannot take effect before notice
  // was given, and not after the term already ends. Held here too so the
  // control does not enable a submit the server is certain to refuse.
  const invalid =
    noticeOn === "" || effectiveOn === ""
      ? "contracts.cancel.errIncomplete"
      : effectiveOn < noticeOn
        ? "contracts.cancel.errOrder"
        : contract.ends_on && effectiveOn > contract.ends_on
          ? "contracts.cancel.errTermEnd"
          : null;

  return (
    <Modal open={open} onClose={onClose} labelledBy={titleId} intent="form">
      <Heading size="large" id={titleId} className="modal-title">
        {t("contracts.cancel.title")}
      </Heading>
      <div className="form-stack">
        <p>{t("contracts.cancel.hint")}</p>
        <Field label={t("contracts.cancel.noticeOn")} required>
          {(props) => (
            <DateInput
              {...props}
              value={isoOrBlank(noticeOn)}
              onChange={(e) => setNoticeOn(e.target.value)}
            />
          )}
        </Field>
        <Field
          label={t("contracts.cancel.effectiveOn")}
          hint={t("contracts.cancel.effectiveOnHint")}
          required
        >
          {(props) => (
            <DateInput
              {...props}
              value={isoOrBlank(effectiveOn)}
              onChange={(e) => setEffectiveOn(e.target.value)}
            />
          )}
        </Field>
        <ErrorLine error={cancel.error} />
      </div>
      <div className="actions">
        <DialogCancel onClose={onClose}>{t("create.cancel")}</DialogCancel>
        <Button
          variant="danger"
          reason={invalid ? t(invalid) : undefined}
          pending={cancel.isPending}
          onClick={(event) => {
            if (!refuseUnreadableField(event.currentTarget)) {
              cancel.mutate({ contract, noticeOn, effectiveOn });
            }
          }}
        >
          {t("contracts.cancel.submit")}
        </Button>
      </div>
    </Modal>
  );
}
