import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useId, useState } from "react";
import type { components } from "../../api/schema";
import { CustomFieldControls } from "../../components/customfieldcontrols";
import { useObjectCustomFields } from "../../components/customfields.form";
import { Button, Modal } from "../../design-system/atoms";
import { DialogCancel } from "../../design-system/dialogcancel";
import {
  DrawerBody,
  DrawerFoot,
  DrawerHead,
} from "../../design-system/drawerbands";
import { refuseUnreadableField } from "../../design-system/formvalidity";
import { Heading } from "../../design-system/heading";
import { WriteRefused } from "../../design-system/querystates";
import { useT } from "../../i18n";
import { fileListKeys } from "../../lib/attachmentkeys";
import { uploadAttachment } from "../../lib/attachmentupload";
// The installation read every form shares: one query, one key, so the currency
// this form writes is the same fact the settings screen shows.
import { useSeededCustomFields } from "./contractcustomseed";
import { SignedFileField } from "./contractform.signedfile";
import { contractTermsBody } from "./contracttermsbody";
import {
  ContractTermsFields,
  useContractCurrency,
  useTermsFaults,
} from "./contracttermsfields";
import { createContract, patchContract } from "./contractwrites";

// Recording an agreement.
//
// THE SIGNED DATE IS NEVER PREFILLED. A deal's close timestamp records when
// somebody moved a stage, which is not evidence that anything was signed, and a
// date the form supplied would be indistinguishable from one a human asserted
// the moment it was saved. The field starts empty and says why.
//
// The status is absent from this form on purpose: an agreement is born a draft
// and leaves that state through its own transition, so a correction to a term
// can never silently activate a contract.

export { SignedFileField } from "./contractform.signedfile";

type Contract = components["schemas"]["Contract"];

export type ValueBasis = NonNullable<
  components["schemas"]["CreateContractRequest"]["value_basis"]
>;

// The draft the form edits. Money travels as a pair, so the amount and its
// currency live together — and that currency is only ever one the record or the
// installation stated, never a default this file picked on their behalf.
//
// Exported: RenewContractRequest's terms are the same shape minus
// company_id, so contractlifecycle.tsx's renewal form reuses this type,
// contractTermsBody and ContractTermsFields rather than a second copy of each.
export type ContractDraft = {
  title: string;
  contractNumber: string;
  valueMinor: number;
  // The recurring half of what the agreement is worth, annual, in the same
  // currency as valueMinor. Zero means "not priced recurring", which is what
  // the paired money columns hold as NULL.
  arrMinor: number;
  currency: string;
  valueBasis: ValueBasis;
  startsOn: string;
  endsOn: string;
  renewalOn: string;
  noticePeriodDays: string;
  paymentTermDays: string;
  signedOn: string;
  // The workspace's own fields on this agreement, keyed by cf_ column, holding
  // what the CONTROLS hold: a currency field's major units, a boolean's
  // "true". The stored shape is derived at the write, the way every other
  // custom-field surface does it — seeding raw minor units here and writing
  // them back out multiplied them by the currency's scale a second time.
  customValues: Record<string, string>;
};

const EMPTY_DRAFT: ContractDraft = {
  title: "",
  contractNumber: "",
  valueMinor: 0,
  arrMinor: 0,
  // Blank until the reader picks one: the currency control shows the
  // installation's, which is resolved at the moment of the save (pricedIn).
  currency: "",
  valueBasis: "total",
  startsOn: "",
  endsOn: "",
  renewalOn: "",
  noticePeriodDays: "",
  paymentTermDays: "",
  signedOn: "",
  customValues: {},
};

// The agreement a dialog acts on, held from its opening. A refetch of the same
// row neither reseeds the draft nor lends the write a version nobody here read.
export function useOpenedContract<Row extends Contract | undefined>(
  live: Row,
  open: boolean,
  seed: (opened: Row) => void,
): Row {
  const [contract, setContract] = useState(live);
  const [seededFor, setSeededFor] = useState<string | null>(null);
  const opened = open ? (live?.id ?? "new") : null;
  if (opened === seededFor) {
    return contract;
  }
  setSeededFor(opened);
  if (opened === null) {
    return contract;
  }
  setContract(live);
  seed(live);
  return live;
}

export function ContractForm({
  companyId,
  contract: live,
  open,
  onClose,
}: Readonly<{
  companyId: string;
  contract?: Contract;
  open: boolean;
  onClose: () => void;
}>) {
  const t = useT();
  const titleId = useId();
  const formId = useId();
  const queryClient = useQueryClient();
  const [draft, setDraft] = useState<ContractDraft>(draftOf(live));
  const [file, setFile] = useState<File | undefined>();

  // What the custom fields held when this form opened, raw. The patch is a
  // DIFF against it rather than a snapshot of the whole slice: no cf_ column
  // is clearable, so sending every untouched empty field would be sending a
  // clear the server refuses.
  // The RAW stored slice the form opened on, not the converted strings the
  // controls hold. customFieldsToPatch puts the baseline through
  // customFieldFormValue itself, so handing it an already-converted value
  // converts a currency twice: a stored 10000 became "100", was re-converted
  // to "1", and a genuine edit to 1 then compared EQUAL and vanished.
  const [openedCustom, setOpenedCustom] = useState<Record<string, unknown>>({});

  // The agreement as this opening last wrote it, for a retry after its file
  // failed to attach. An earlier opening's write must not answer for this one.
  const [opening, setOpening] = useState(0);
  const [landed, setLanded] = useState<{
    opening: number;
    contract: Contract;
  } | null>(null);
  const written = landed?.opening === opening ? landed.contract : undefined;

  // Re-seed when the modal opens on a DIFFERENT agreement. Without this the
  // form keeps the previous row's values, and a reader correcting the second
  // contract they clicked would be editing the first one's numbers.
  const contract = useOpenedContract(live, open, (opened) => {
    setDraft(draftOf(opened));
    setOpenedCustom({});
    setFile(undefined);
    setOpening((count) => count + 1);
  });
  const cf = useObjectCustomFields("contract", contract ? "record" : "create");

  // A recorded agreement keeps its own currency (draftOf preserves it); a new
  // one takes the installation's unless the reader picks another.
  const {
    base: baseCurrency,
    currency: contractCurrency,
    unread: currencyUnread,
  } = useContractCurrency(draft.currency);

  // The custom half, seeded SEPARATELY from the terms above: the catalog is a
  // second read, and what a reader has already typed has to survive its arrival.
  useSeededCustomFields({
    open,
    recordId: contract?.id ?? null,
    // The live row: a field added since the opening is missing from the held one.
    stored: cf.recordSlice(live ?? {}),
    formFields: cf.formFields,
    catalogKey: cf.fields.map((field) => field.column_name).join(","),
    values: draft.customValues,
    replace: (values, baseline) => {
      setOpenedCustom(baseline);
      setDraft((current) => ({ ...current, customValues: values }));
    },
    add: (values, baseline) => {
      setOpenedCustom((current) => ({ ...current, ...baseline }));
      setDraft((current) => ({
        ...current,
        customValues: { ...current.customValues, ...values },
      }));
    },
  });

  // The draft is a VARIABLE, never a closure over render state: a click that
  // lands before React re-arms the mutation's options would otherwise submit
  // the previous render's form — choices nobody made.
  const save = useMutation({
    mutationFn: async (submitted: {
      companyId: string;
      contract?: Contract;
      draft: ContractDraft;
      openedCustom: Record<string, unknown>;
      file?: File;
      opening: number;
    }) => {
      const saved = submitted.contract
        ? await patchContract(
            submitted.contract,
            submitted.draft,
            cf.toPatch(submitted.draft.customValues, submitted.openedCustom),
          )
        : await createContract(
            submitted.companyId,
            submitted.draft,
            cf.toBody(submitted.draft.customValues),
          );
      setLanded({ opening: submitted.opening, contract: saved });
      if (submitted.file) {
        // A SECOND request, which can fail on its own. The agreement is saved
        // by then, so a failure here says the FILE did not attach rather than
        // implying the whole thing was lost.
        //
        // Filed against the COMPANY with the agreement named as an extra part,
        // so the signed paper also appears in the account's own library rather
        // than only under the contract.
        await uploadAttachment(
          { entityType: "company", entityId: submitted.companyId },
          submitted.file,
          { contract_id: saved.id },
        );
      }
      return saved;
    },
    // On a refusal too: a reader told that the agreement changed reopens it on
    // the row as it now stands.
    onSettled: (_saved, _error, { companyId, contract }) => {
      queryClient.invalidateQueries({
        queryKey: ["companyContracts", companyId],
      });
      queryClient.invalidateQueries({ queryKey: ["company360", companyId] });
      // The project 360 draws this agreement too, and would keep serving the
      // pre-save row from cache.
      if (contract?.project_id) {
        queryClient.invalidateQueries({
          queryKey: ["project", contract.project_id],
        });
      }
      for (const queryKey of fileListKeys({
        entityType: "company",
        entityId: companyId,
      })) {
        queryClient.invalidateQueries({ queryKey });
      }
      // The paper list this form and the contract row both read; without it
      // an upload lands on the server and neither surface shows it.
      queryClient.invalidateQueries({ queryKey: ["contractPaper", companyId] });
    },
  });

  const invalid = draftProblem(draft);
  const [terms, termsRoot] = useTermsFaults(draft, setDraft);
  const refusedRest = terms.rest(save.error);
  const close = () => {
    save.reset();
    terms.clear();
    onClose();
  };

  return (
    <Modal open={open} onClose={close} labelledBy={titleId} intent="drawer">
      <DrawerHead>
        <Heading size="large" id={titleId}>
          {t(contract ? "contracts.form.editTitle" : "contracts.form.title")}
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
              save.mutate(
                {
                  companyId,
                  contract: written ?? contract,
                  draft: pricedIn(draft, baseCurrency),
                  openedCustom: written
                    ? cf.recordSlice(written)
                    : openedCustom,
                  file,
                  opening,
                },
                { onSuccess: onClose, onError: terms.showRefusal },
              );
            }
          }}
        >
          <ContractTermsFields
            draft={draft}
            setDraft={terms.setDraft}
            currency={contractCurrency}
            currencyUnread={currencyUnread}
            errors={terms.errors}
          />
          <CustomFieldControls
            fields={cf.formFields}
            values={draft.customValues}
            onChange={(customValues) => setDraft({ ...draft, customValues })}
          />
          <SignedFileField
            companyId={companyId}
            contractID={contract?.id}
            file={file}
            onPick={setFile}
          />
        </form>
        <WriteRefused
          titleKey="contracts.form.notSaved"
          message={refusedRest}
        />
      </DrawerBody>
      <DrawerFoot className="actions">
        <DialogCancel onClose={close}>{t("create.cancel")}</DialogCancel>
        {/* A reason in a paragraph above the button reaches no screen reader. */}
        <Button
          type="submit"
          form={formId}
          variant="primary"
          reason={invalid ? t(invalid) : undefined}
          pending={save.isPending}
        >
          {t(contract ? "contracts.form.saveEdit" : "contracts.form.save")}
        </Button>
      </DrawerFoot>
    </Modal>
  );
}

// draftOf reads an existing agreement back into the form's shape, so correcting
// one starts from what is recorded rather than from a blank the reader has to
// retype — and might get wrong a second time.

function draftOf(contract: Contract | undefined): ContractDraft {
  if (!contract) {
    return EMPTY_DRAFT;
  }
  return {
    title: contract.title,
    contractNumber: contract.contract_number ?? "",
    valueMinor: contract.value_minor ?? 0,
    arrMinor: contract.arr_minor ?? 0,
    // A recorded agreement keeps its OWN currency. The two money columns are
    // paired by the database, so an agreement carrying none carries no amount
    // either: it is being priced here for the first time, exactly like a new
    // one, and takes the installation's unit at the save.
    currency: contract.currency ?? "",
    valueBasis: contract.value_basis as ValueBasis,
    startsOn: contract.starts_on ?? "",
    endsOn: contract.ends_on ?? "",
    renewalOn: contract.renewal_on ?? "",
    noticePeriodDays:
      contract.notice_period_days == null
        ? ""
        : String(contract.notice_period_days),
    paymentTermDays:
      contract.payment_term_days == null
        ? ""
        : String(contract.payment_term_days),
    signedOn: contract.signed_on ?? "",
    // The catalog is not readable from a module function, so the stored
    // custom values are seeded by the form itself once the schema lands.
    // Empty here rather than absent: the member is required, and a draft that
    // omitted it would be a draft the form could not construct.
    customValues: {},
  };
}

/**
 * The draft as it will be SAVED: an amount the reader typed, in the currency the
 * agreement already records, or else the installation's own.
 *
 * Resolved at the save rather than seeded into the draft because the modal opens
 * the instant a reader clicks a row, which can be before the installation read
 * has answered — a draft seeded with the blank would keep the blank after the
 * answer arrived, and re-seeding on arrival would throw away what the reader had
 * typed by then.
 *
 * With no answer at all the currency stays blank, and `contractBody` sends the
 * half-pair the form actually holds. That is the one honest option left: the
 * server refuses it where the reader can see the refusal, whereas dropping the
 * amount would report a saved agreement whose value quietly went nowhere.
 */
export function pricedIn(
  draft: ContractDraft,
  baseCurrency: string | undefined,
): ContractDraft {
  if (draft.currency !== "") {
    return draft;
  }
  return { ...draft, currency: baseCurrency ?? "" };
}

// What the form refuses before the server has to.
//
// These mirror the database's own constraints rather than adding rules of their
// own: the server is still the authority, and a form that refused MORE than the
// server would make a legal agreement unrecordable.
export function draftProblem(
  draft: ContractDraft,
):
  | "contracts.form.errNoName"
  | "contracts.form.errTermOrder"
  | "contracts.form.errNegativeAmount"
  | null {
  if (draft.title.trim() === "") {
    return "contracts.form.errNoName";
  }
  // The body sends an amount below zero as "no amount", which would clear the
  // stored one; refusing here keeps it.
  if (draft.valueMinor < 0 || draft.arrMinor < 0) {
    return "contracts.form.errNegativeAmount";
  }
  if (
    draft.startsOn !== "" &&
    draft.endsOn !== "" &&
    draft.endsOn < draft.startsOn
  ) {
    return "contracts.form.errTermOrder";
  }
  return null;
}

// The wire body, with every empty field left OUT rather than sent as an empty
// string. An omitted date is "not recorded"; an empty string is a value the
// server would have to reject, and the difference is what keeps a half-filled
// form from reading as a half-known agreement.
// The seven fields a create and a renewal share, with the same
// omit-rather-than-send-empty rule both need: an omitted date is "not
// recorded"; an empty string is a value the server would have to reject, and
// the difference is what keeps a half-filled form from reading as a
// half-known agreement. Money is a PAIR: an amount with no currency cannot be
// converted, and the record's own CHECK refuses half of one, so the amount
// travels with the currency the form HOLDS — never one it made up, and never
// without the amount the reader typed.
export type ContractTermsFragment = Pick<
  components["schemas"]["CreateContractRequest"],
  | "contract_number"
  | "value_minor"
  | "arr_minor"
  | "currency"
  | "starts_on"
  | "ends_on"
  | "renewal_on"
  | "notice_period_days"
  | "payment_term_days"
  | "signed_on"
>;

export function contractBody(
  companyId: string,
  draft: ContractDraft,
): components["schemas"]["CreateContractRequest"] {
  return {
    company_id: companyId,
    title: draft.title.trim(),
    value_basis: draft.valueBasis,
    // Stated rather than defaulted: whether an agreement renews itself is a
    // fact about the paper, and a field the form quietly omitted would be a
    // guess the record could not distinguish from an answer.
    auto_renew: false,
    ...contractTermsBody(draft),
  };
}
