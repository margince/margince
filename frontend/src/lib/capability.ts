import type { components } from "../api/schema";
// The pure half lives in its own module. A consumer that only reads the
// vocabulary then leaves `useMe`, React and the query client out of its bundle.
// It is re-exported here, so every call site in the app keeps one import.
import { grants } from "./accessgrants";
import { useMe } from "./session";

export { type AccessSnapshot, grants } from "./accessgrants";

// Scoping an affordance to the permission it actually needs.
//
// The four predicates this replaces asked which ROLE the user held and inferred
// the grant from the seeded matrix. That inference is only true of a freshly
// bootstrapped installation: the server reads live `role.permissions` at
// authentication, so on any workspace whose stored grants have drifted — an
// object added after bootstrap, an operator-edited role — the client and the
// server disagree, and the client renders a button the server then refuses.
//
// So the answer comes from the server (GET /me carries the merged grants it
// computed) and only the VOCABULARY comes from the contract. `RbacObject` and
// `RbacAction` are generated from crm.yaml's enums, so a misspelled object or
// verb is a TypeScript error rather than a check that compiles and silently
// denies forever.
//
// This is UX honesty, never enforcement: the server's auth.Require is the
// authority on every call, and a client that gets this wrong shows the wrong
// button, not the wrong data.

/**
 * The CLOSED core vocabulary, mirrored from crm.yaml's enum.
 *
 * Exported under its own name because "core" is a real distinction on the
 * server: `policy.IsCoreObject` stays closed and is what the contract-enum
 * parity gate holds the compiled-in set equal to, while `IsGrantableObject` is
 * core ∪ the objects the enabled units registered at boot.
 */
export type CoreRbacObject = components["schemas"]["RbacObject"];

/**
 * An object an enabled extension unit registered (`ext_<unit>_<object>`).
 *
 * It is NOT in the generated union and cannot be: `$.components.schemas.RbacObject`
 * is a core node, and the fragment composer lets a unit extend only nodes it
 * created itself — additive-only ownership is the property that makes an
 * installation's contract reproducible, and an enum-append action would spend
 * it. Widening here instead costs the core vocabulary nothing: a misspelled
 * CORE object is still a type error, because a string that does not start with
 * `ext_` has to be a member of the enum.
 *
 * The runtime never needed the change — `/me`'s `authorization.objects` is
 * string-keyed and already carries registered extension objects — so this is
 * the client catching up to a response it was already being handed.
 *
 * THE COST, stated rather than discovered: this template accepts ANY
 * `ext_`-prefixed string, so a misspelled EXTENSION object compiles. `useCan`
 * then finds no grant and denies, which looks from the screen exactly like a
 * grant the operator has not made — the two failures are indistinguishable
 * without reading `/me`. That is inherent to a vocabulary whose members depend
 * on the COMPOSED SET rather than on the contract: the union cannot be
 * generated because it is not known until an installation is chosen. It is a
 * deliberate trade-off, not an oversight, and only the CORE half of this union
 * catches typos at compile time.
 */
export type ExtensionRbacObject = `ext_${string}`;

export type RbacObject = CoreRbacObject | ExtensionRbacObject;
export type RbacAction = components["schemas"]["RbacAction"];

/**
 * Whether the current principal holds `action` on `object`.
 *
 * Fails closed on every uncertainty — /me still loading, a server too old to
 * send the snapshot, an object the principal holds no grant on. An unknown
 * object resolves to the zero grant on the server too, so a missing key is a
 * denial rather than a gap to fill in optimistically.
 *
 * It answers the OBJECT-RBAC question only. It deliberately does not fold in
 * the licensing seat ceiling, which the server clamps on the HTTP METHOD, not
 * on the RBAC action — the two diverge in both directions, and a route's RBAC
 * action does not tell you which method it is reached by. `GET /ai/usage`
 * gates on `automation:update`, so folding a seat check into an `update`
 * answer would hide a page a read seat may genuinely see.
 */
export function useCan(object: RbacObject, action: RbacAction): boolean {
  return grants(useMe().data, object, action);
}

/**
 * Whether the seat may change data at all: a read seat may only read, and an
 * installation in its read-only period refuses every change.
 *
 * The server clamps this on the HTTP METHOD, before RBAC, so a read seat may
 * read everything its roles grant and write none of it. Only an explicit
 * `full` passes: an absent, unreadable or unrecognized seat denies, so a
 * snapshot that lost the field cannot buy the ability to mutate.
 */
export function useCanMutate(): boolean {
  const readOnly = useInstallationReadOnly();
  return useSeatMayMutate() && !readOnly;
}

/** Whether the seat alone permits mutating, whatever the installation's lock. */
function useSeatMayMutate(): boolean {
  return useMe().data?.authorization?.seat_type === "full";
}

/**
 * Whether a lapsed licence holds the installation in its read-only period:
 * every seat reads, and the server refuses each change with `license_lapsed`.
 */
export function useInstallationReadOnly(): boolean {
  return useMe().data?.license_read_only_until !== undefined;
}

/**
 * `useCanWrite` for the few changes a locked installation still admits: the
 * licence itself and data-subject requests. The read-only period does not
 * refuse them; the seat and the grant still do.
 */
export function useCanWriteWhileLocked(
  object: RbacObject,
  action: RbacAction,
): boolean {
  const granted = useCan(object, action);
  const seatMayMutate = useSeatMayMutate();
  return granted && seatMayMutate;
}

/** The grant a shared record action needs; its caller states it, never the action. */
export type RequiredGrant = {
  readonly object: RbacObject;
  readonly action: RbacAction;
};

/**
 * Whether a shared record action (archive, merge) is refused to this seat by
 * its grant. False until /me has answered, so no refusal is claimed before the
 * server has decided what the seat holds.
 */
export function useGrantRefused({ object, action }: RequiredGrant): boolean {
  const allowed = useCanWrite(object, action);
  const answered = useMe().data?.authorization !== undefined;
  return answered && !allowed;
}

/**
 * Both axes, for a control that issues a MUTATING request — the common case.
 *
 * Use `useCan` alone only where the control issues a GET whose RBAC action
 * happens to be a write verb (`GET /ai/usage` gates on `automation:update`;
 * the webhook list gates on `webhook_subscription:update`). Folding
 * the seat into those would hide a page a read seat may genuinely see.
 */
export function useCanWrite(object: RbacObject, action: RbacAction): boolean {
  const granted = useCan(object, action);
  const mutable = useCanMutate();
  return granted && mutable;
}

/**
 * Whether this caller may change THIS record: the object grant, the seat
 * ceiling, and the server's own per-row answer, all three.
 *
 * The axes are independent and each is necessary. A rep holds
 * `company.update` on the OBJECT and still may not write a colleague's
 * company; a full seat with the grant still may not write an archived one. The
 * per-row half comes from the server as `record.writable`, because ownership,
 * team membership and record grants are not in the /me snapshot — re-deriving
 * them here would be a second implementation of the write gate, which is the
 * defect this hook exists to prevent rather than one to commit while preventing
 * it.
 *
 * UX HONESTY, never enforcement, exactly like the rest of this file: the server
 * refuses a write it did not authorize whatever this returns. All it buys is
 * that a reader is not shown a control the save would refuse.
 *
 * An absent `writable` denies. A response from a server too old to send it, or
 * a projection that does not carry it, reads as not-writable — the same
 * fail-closed answer every other predicate here gives.
 */
export function useCanWriteRecord(
  object: RbacObject,
  record: { readonly writable?: boolean } | undefined,
): boolean {
  // Runs unconditionally: the number of hooks a render performs must not
  // depend on whether the record has arrived yet.
  const granted = useCanWrite(object, "update");
  return granted && (record?.writable ?? false);
}

/**
 * A record whose write verbs a page draws: the server's per-row answer and
 * the lifecycle stamp, which is the pair every refusal below reads.
 */
export type WritableRecord = {
  readonly owner_id?: string | null;
  readonly write_refusal?: string;
  readonly writable?: boolean;
  readonly archived_at?: string | null;
};

/**
 * Which axis refuses every change to `object`: the lapsed licence, then the
 * seat, then the role.
 */
export type WriteBlock = "license" | "seat" | "role";

/**
 * Whether the licence, the seat or the role refuses every change to `object`,
 * or undefined when none does. Undefined until /me answers, so none is blamed
 * early. The licence comes first: it refuses every seat, and a renewal lifts it.
 */
export function useWriteBlock(object: RbacObject): WriteBlock | undefined {
  const answered = useMe().data?.authorization !== undefined;
  const readOnly = useInstallationReadOnly();
  const mutable = useCanMutate();
  const granted = useCan(object, "update");
  if (!answered) {
    return undefined;
  }
  if (readOnly) {
    return "license";
  }
  if (!mutable) {
    return "seat";
  }
  return granted ? undefined : "role";
}

/**
 * Why this caller may not change THIS record, or undefined when they may.
 * Archived comes first: a reader can act on it. The seat and the role follow,
 * which only an administrator lifts. Last is a row its owner can share.
 */
export function useRecordWriteRefusal(
  object: RbacObject,
  record: WritableRecord | undefined,
  reasons: Readonly<{
    archived: string;
    license: string;
    seat: string;
    readOnlyRole: string;
    notYours: string;
  }>,
): string | undefined {
  // Both run unconditionally: the number of hooks a render performs must not
  // depend on the record's state.
  const canWrite = useCanWriteRecord(object, record);
  const block = useWriteBlock(object);
  if (record?.archived_at) {
    return reasons.archived;
  }
  if (canWrite) {
    return undefined;
  }
  if (block) {
    return {
      license: reasons.license,
      seat: reasons.seat,
      role: reasons.readOnlyRole,
    }[block];
  }
  switch (record?.write_refusal) {
    case "seat_read_only":
      return reasons.seat;
    case "role":
      return reasons.readOnlyRole;
    case "archived":
      return reasons.archived;
    default:
      return reasons.notYours;
  }
}

/**
 * Why this caller may not take a write verb, or undefined when they may.
 *
 * `useCanWrite` folds two refusals with different remedies: a read seat needs
 * a full seat, a missing grant needs a role change. A sentence blaming the
 * role for a seat sends the reader to the wrong fix, so each gets its own.
 * The seat comes first: no grant lets a read seat write. A lapsed licence
 * comes before it, because it refuses every seat.
 */
export function useWriteRefusal(
  object: RbacObject,
  action: RbacAction,
  reasons: Readonly<{ license: string; seat: string; grant: string }>,
): string | undefined {
  const granted = useCan(object, action);
  const readOnly = useInstallationReadOnly();
  if (!useCanMutate()) {
    return readOnly ? reasons.license : reasons.seat;
  }
  return granted ? undefined : reasons.grant;
}

/**
 * Both axes, for a control whose request is an UPSERT — one endpoint that
 * inserts or replaces, so which grant it needs is not knowable until the server
 * has read the row.
 *
 * The rate sheets are the case: setting a rate asks for `create` on a new
 * (currency, day) and `update` when it replaces one. The server admits the call
 * on either and then demands the specific one inside the transaction, so a
 * control that asked for `create` alone would hide the editor from a principal
 * holding only `update` — who the server would have admitted. Mirror the
 * server's admission, and let it refuse the specific write.
 */
export function useCanUpsert(object: RbacObject): boolean {
  // Both calls run unconditionally: the number of hooks a render performs must
  // not depend on the first answer.
  const create = useCan(object, "create");
  const update = useCan(object, "update");
  const mutable = useCanMutate();
  return (create || update) && mutable;
}

/**
 * Whether the principal holds the `admin` role.
 *
 * Reading a role key is the re-derivation everything above exists to avoid, so
 * this is the deliberate exception and its scope is fixed: identity
 * administration, role grants, the extension inventory, the audit read, the
 * installation's own company profile, the non-production reset, and who is on
 * a team (identity/teams.go refuses anyone else a membership change). Those
 * routes gate on the role SERVER-SIDE and no RBAC object describes them — a
 * `role` object would encode a constant, and an admin who revoked their own
 * grant on it could never restore it — so the role is their honest predicate
 * rather than a stand-in for one.
 *
 * The role editor holds it for the same reason: creating and restoring a role,
 * and turning a right on, are the admin's alone (identity/roles.go
 * refuseWideningUnlessAdmin), and no grant stands for them.
 *
 * One more surface holds it for the opposite reason: the agent's cost figure
 * on the rail. The server serves it on `automation:update`, a grant wider than
 * the administrator — ops holds it, and an edited role may — so there the role
 * narrows a grant that exists rather than standing in for one that does not.
 *
 * It is one function so the predicate cannot drift. Before this, four call
 * sites in three files asked the question in two spellings, and the wider one
 * (`admin || ops`) rendered surfaces the server then refused.
 *
 * The seat ceiling is deliberately absent: an admin on a read seat still READS
 * the member roster and the audit trail, and each mutating control inside these
 * surfaces asks `useCanMutate` for itself.
 *
 * Any OTHER surface reaching for this instead of a grant is a bug.
 */
export function useHoldsAdminRole(): boolean {
  return holdsAdminRole(useMe().data?.roles);
}

// The roster asks it of a target member to name the last-admin lock, which
// `allowed_actions` withholds without saying why.
export function holdsAdminRole(roles: readonly string[] | undefined): boolean {
  return (roles ?? []).includes("admin");
}

/**
 * Whether the principal holds an OPERATOR seat — `admin` or `ops`.
 *
 * This is the Admin settings section's gate. The section is installation
 * posture: what the company is, who is on it, what it captures, what it
 * keeps, what it spends. A rep or a manager configures none of that, and the
 * entries inside it are the only place the product offers it — so the section
 * is absent for them rather than a page of withheld cards, which is the one
 * shape that says nothing false about the installation (design-system/README.md:
 * a surface that reports no fact cannot be misread as reporting zero).
 *
 * `ops` is inside the gate rather than outside it because an ops seat is an
 * operator of this installation and the server agrees: the embedding reindex,
 * the license read and the consent registry all answer it. Narrowing to `admin`
 * alone would hide surfaces the server serves an ops principal, which is the
 * client disagreeing with the authority.
 *
 * The entries inside the section keep their own read predicates. A principal
 * without the `job_health` read finds job health withheld by its card, and one
 * without the admin role finds the danger zone withheld. This predicate decides
 * whether the section exists for a reader, never what they may do inside it.
 */
export function useHoldsOperatorSeat(): boolean {
  const roles = useMe().data?.roles ?? [];
  return roles.includes("admin") || roles.includes("ops");
}

/**
 * Whether a directory-group grant hands out the `admin` role, which asks for a
 * typed confirmation before it is saved. It names the role being GRANTED, not
 * the reader's authority: the server's assignable-roles ceiling still decides
 * who may grant it. Retired when AssignableRole says what a role may do.
 */
export function grantsAdminRole(roleKey: string): boolean {
  return roleKey === "admin";
}
