import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { ifMatch, requireVersion } from "../../api/version";
import { unwrap } from "../../lib/problem";
import { type ContractDraft, contractBody } from "./contractform";

// The two writes the contract form makes. Extracted from contractform.tsx so
// that file stays under the length cap; both are called from one place and
// neither is reused elsewhere.

type Contract = components["schemas"]["Contract"];

export async function createContract(
  companyId: string,
  draft: ContractDraft,
  // The workspace's own answers, already through coerceWrite. Passed in rather
  // than read here: contractBody is a pure function with no catalog, and the
  // column's writer wants minor units and a JSON boolean, not the strings the
  // controls hold. Spreading the draft's raw strings instead — which this did
  // briefly — let the server drop every one of them and answer 201.
  custom: Record<string, unknown> = {},
): Promise<Contract> {
  return unwrap(
    await api.POST("/contracts", {
      body: { ...contractBody(companyId, draft), ...custom },
    }),
  );
}

// A correction sends nulls for the fields a human cleared: once somebody has
// removed a value, "I typed this by mistake" and "we never agreed one" are the
// same answer, and leaving the old value in place would keep asserting the
// mistake.
export async function patchContract(
  contract: Contract,
  draft: ContractDraft,
  // What the custom fields held when the form opened. The named terms above
  // send explicit nulls to clear; the custom half cannot — no cf_ column is
  // clearable — so it travels as a diff and an untouched empty field is
  // simply absent rather than a clear the server refuses.
  customPatch: Record<string, unknown> = {},
): Promise<Contract> {
  return unwrap(
    await api.PATCH("/contracts/{id}", {
      params: {
        path: { id: contract.id },
        ...ifMatch(requireVersion(contract.version)),
      },
      body: {
        title: draft.title.trim(),
        contract_number: draft.contractNumber.trim() || null,
        value_minor: draft.valueMinor > 0 ? draft.valueMinor : null,
        arr_minor: draft.arrMinor > 0 ? draft.arrMinor : null,
        // Same pairing as a create, and no guessed currency. A figure whose
        // currency the form does not hold goes out as a half, for the server to
        // refuse in the open. Either figure keeps the code, since an agreement
        // priced only on its recurring value still needs one.
        currency:
          (draft.valueMinor > 0 || draft.arrMinor > 0) && draft.currency !== ""
            ? draft.currency
            : null,
        value_basis: draft.valueBasis,
        ...customPatch,
        starts_on: draft.startsOn || null,
        ends_on: draft.endsOn || null,
        renewal_on: draft.renewalOn || null,
        notice_period_days: draft.noticePeriodDays
          ? Number(draft.noticePeriodDays)
          : null,
        // Emptiness, not falsiness: 0 means due on receipt and is a likely answer.
        // A truthiness check would send null and clear the term they just set.
        payment_term_days:
          draft.paymentTermDays !== "" ? Number(draft.paymentTermDays) : null,
        signed_on: draft.signedOn || null,
      },
    }),
  );
}
