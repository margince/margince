import { useMutation } from "@tanstack/react-query";
import { api } from "../../api/client";
import { ifMatch, requireVersion } from "../../api/version";
import { useT } from "../../i18n";
import { useClaimRecord } from "../../lib/claimrecord";
import { throwProblem, unwrap } from "../../lib/problem";
import { useKindWriteRefusal } from "../../lib/writerefusal";
import type { Lead, UpdateLeadRequest } from "./leads";

/** The lead as the reader saw it when the writing control opened. */
type LeadAsOpened = Readonly<{
  version?: number;
  owner_id?: unknown;
  archived_at?: unknown;
}>;

/**
 * One write's variables: what to change, and the record it is changing.
 *
 * The version and the closed flag travel with the body, not read off `lead`
 * inside the mutation. A handler belongs to the render that drew the pressed
 * control, so its version cannot be older than that control. A `mutationFn`
 * reads the render it closes over, which after React Query's passive re-arm is
 * not always the one on screen.
 */
type LeadWrite = {
  body: UpdateLeadRequest;
  version: number;
  /** Whether the record was already closed when the reader pressed. */
  archived: boolean;
};

export function useLeadPatch(lead: Lead, id: string, onChanged: () => void) {
  const t = useT();
  // A lead that takes no writes (closed, or not this caller's to change)
  // refuses every control here by one fact, derived once. A per-control test
  // misses the control that had to remember on its own. The sentence travels
  // with the answer, so each refused control can say which fact it was.
  const readOnlyReason = useKindWriteRefusal("lead", lead);
  const readOnly = Boolean(readOnlyReason);
  // A closed lead keeps its verbs on show, refused by the page's sentence. One
  // the reader may never change draws none.
  const verbsShown = Boolean(lead.archived_at) || !readOnly;
  const send = async ({ body, version, archived }: LeadWrite) => {
    // The last word on a terminal lead, in one place rather than per control.
    // The server refuses every one of these writes, and a later control would
    // otherwise have to remember. It reads the flag the press carried, so a
    // lead that went terminal while the page was open is refused.
    if (archived) {
      // Catalog copy in a problem body, like every other refusal this screen
      // shows. "A terminal lead takes no writes" is a sentence for whoever
      // reads this file, not for whoever is refused.
      throwProblem({ detail: t("lead.terminalReadOnly") });
    }
    return unwrap(
      await api.PATCH("/leads/{id}", {
        params: { path: { id }, ...ifMatch(requireVersion(version)) },
        body,
      }),
    );
  };
  const patch = useMutation({
    mutationKey: ["lead-edit", id],
    mutationFn: send,
    onSuccess: onChanged,
  });
  // The owner list states its own refusal, so its writes stay out of the
  // page band that reads `patch`.
  const reassign = useMutation({
    mutationKey: ["lead-edit", id],
    mutationFn: send,
    onSuccess: onChanged,
  });
  const claim = useMutation({
    mutationKey: ["lead-claim", lead.id],
    mutationFn: useClaimRecord("lead", lead.id),
    onSuccess: onChanged,
    // A claim is refused mostly because a colleague was first. So the page
    // reads the lead again and shows who holds it.
    onError: onChanged,
  });

  // Stamps a write with the version and closure of the lead it was made against.
  const write = (body: UpdateLeadRequest, from: LeadAsOpened): LeadWrite => ({
    body,
    version: requireVersion(from.version),
    archived: Boolean(from.archived_at),
  });
  const save = (
    body: UpdateLeadRequest,
    options?: Readonly<{ onSuccess?: () => void }>,
  ) => patch.mutate(write(body, lead), options);
  // Taking an unowned lead is a claim, not a patch: the write arm refuses an
  // ownerless row.
  const assign = (
    ownerId: string,
    from: LeadAsOpened,
    meId: string | undefined,
  ) =>
    !from.owner_id && ownerId === meId
      ? claim.mutateAsync(from.version)
      : reassign.mutateAsync(write({ owner_id: ownerId }, from));
  // Back to the unassigned queue: the same write with no owner.
  const unassign = (from: LeadAsOpened) =>
    reassign.mutateAsync(write({ owner_id: null }, from));

  return {
    patch,
    claim,
    readOnly,
    readOnlyReason,
    verbsShown,
    save,
    assign,
    unassign,
  };
}
