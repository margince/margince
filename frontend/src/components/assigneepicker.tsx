// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { Field } from "../design-system/atoms";
import { Select } from "../design-system/select";
import { forReader } from "../format/collate";
import { type Locale, useLocale, useT } from "../i18n";
import {
  RosterFailedLine,
  useRoster,
  useRosterPartial,
  useRosterPartialHint,
} from "./entityref";
import {
  type AssignedRecord,
  useNamedColleagues,
} from "./recordassignments.queries";
import { useEveryMember } from "./roster";

/** A workspace user as a picker option; a long list's filter also reads the email. */
export type UserOption = {
  value: string;
  label: string;
  keywords?: readonly string[];
};

/**
 * Picker options with the roster read behind them, so a picker can say when
 * that read failed instead of offering an empty list (`RosterFailedLine`).
 */
export type UserOptions = {
  options: UserOption[];
  roster: ReturnType<typeof useRoster>;
};

type RosterEntry = NonNullable<ReturnType<typeof useRoster>["data"]>[number];
type MemberStatus = components["schemas"]["User"]["status"];

/**
 * Whether the server says this entry's seat may own records: an active human
 * seat that can write. An entry without the answer is offered, and the write
 * decides.
 */
function mayOwnRecords(entry: RosterEntry): boolean {
  if (!("display_name" in entry) || entry.is_agent) {
    return false;
  }
  return entry.can_own_records !== false;
}

export function userOption(entry: {
  id: string;
  display_name?: string;
  email?: string;
}): UserOption {
  return entry.display_name !== undefined
    ? {
        value: entry.id,
        label: entry.display_name,
        keywords: entry.email ? [entry.email] : [],
      }
    : { value: entry.id, label: entry.id };
}

// By name, in the order the owner filter of a list uses, so one colleague sits
// in one place in every list of colleagues.
function ownerOptions(
  roster: ReturnType<typeof useRoster>,
  admits: (entry: RosterEntry) => boolean,
  locale: Locale,
): UserOptions {
  return {
    options: (roster.data ?? [])
      .filter(admits)
      .map(userOption)
      .sort((a, b) => forReader(a.label, b.label, locale)),
    roster,
  };
}

/**
 * The colleagues a record may be handed to. Every record owner picker reads
 * this, and so does a website form's owner of new leads.
 */
export function useRecordOwnerOptions(enabled = true): UserOptions {
  const { locale } = useLocale();
  return ownerOptions(useRoster("user", enabled), mayOwnRecords, locale);
}

/**
 * The record owners among the colleagues the server named, for a plan that may
 * only hand work to them. The roster names a member's teams only to a member
 * administrator, so the plan's own read says who they are.
 */
export function useNamedOwnerOptions(
  named: readonly string[],
  enabled = true,
): UserOptions {
  const { locale } = useLocale();
  return ownerOptions(
    useRoster("user", enabled),
    (entry) => mayOwnRecords(entry) && named.includes(entry.id),
    locale,
  );
}

/**
 * The colleagues an automation may run as. Each is a seat that may own records
 * and lies inside the reader's own write scope, as the server answers it.
 */
export function useRunAsOwnerOptions(enabled = true): UserOptions {
  const { locale } = useLocale();
  return ownerOptions(
    useRoster("user", enabled),
    (entry) =>
      mayOwnRecords(entry) &&
      "display_name" in entry &&
      entry.assignable !== false,
    locale,
  );
}

const STATUS_SUFFIX: Partial<
  Record<
    MemberStatus,
    "list.ownerDeactivated" | "list.ownerSuspended" | "list.ownerInvited"
  >
> = {
  deactivated: "list.ownerDeactivated",
  suspended: "list.ownerSuspended",
  invited: "list.ownerInvited",
};

/**
 * Every member a list can be filtered by owner, those who left included and
 * named as such. That is how a former colleague's records are found to hand on.
 */
export function useMemberFilterOptions(enabled: boolean) {
  const t = useT();
  const walk = useEveryMember(enabled);
  const options: UserOption[] = (walk.data?.entries ?? []).flatMap((entry) => {
    if (!("display_name" in entry) || entry.is_agent) {
      return [];
    }
    const suffix = STATUS_SUFFIX[entry.status];
    return [
      {
        ...userOption(entry),
        label: suffix
          ? t(suffix, { name: entry.display_name })
          : entry.display_name,
      },
    ];
  });
  return {
    options,
    loading: walk.isPending,
    failed: walk.isError,
    partial: walk.data?.partial === true,
  };
}

/**
 * The viewer first, under `you`, then every other member by name: how the
 * owner dial and the filter builder both list who may own a record.
 */
export function youThenByName(
  members: readonly UserOption[],
  viewerId: string | undefined,
  you: string,
  locale: Locale,
): UserOption[] {
  const others = members
    .filter((member) => member.value !== viewerId)
    .sort((a, b) => forReader(a.label, b.label, locale));
  return viewerId ? [{ value: viewerId, label: you }, ...others] : others;
}

/**
 * The workspace's contacts as assignment options — everyone the roster carries
 * LESS agent seats.
 *
 * An agent seat is an Agent Runner identity, not a colleague: the server refuses
 * one as an assignee or owner (the activities module's
 * `ensureAssigneeCanHoldWork`), so offering it is a control whose only outcome
 * is a refusal. Every picker that hands work to somebody asks that same
 * question of the same roster, so it is spelled once here rather than re-derived
 * beside each one — a second copy is how the two would drift until one offered a
 * seat the other refused. A caller that OFFERS this list still owes its reader
 * `useRosterPartial` beside it, for the same reason `useRoster` does.
 *
 * `enabled` defers the roster walk for a caller mounted before it needs the
 * list — a composer whose assignee picker only applies to a task has no reason
 * to walk `/users` while a note is being written.
 */
export function useAssignableUserOptions(
  enabled = true,
  records: readonly AssignedRecord[] = NO_RECORDS,
): UserOptions {
  const roster = useRoster("user", enabled);
  const named = useNamedColleagues(enabled ? records : NO_RECORDS);
  const options = (roster.data ?? [])
    .filter((entry) => !("is_agent" in entry && entry.is_agent))
    .map(userOption);
  return { options: namedColleaguesFirst(options, named), roster };
}

const NO_RECORDS: readonly AssignedRecord[] = [];

/**
 * The colleagues named on the record first, each labelled with the roles they
 * hold there, then everyone else in roster order. The role is a label only:
 * nothing is chosen for the reader, and no role limits who may be picked.
 */
export function namedColleaguesFirst(
  options: readonly UserOption[],
  named: ReadonlyMap<string, readonly string[]>,
): UserOption[] {
  const first: UserOption[] = [];
  const rest: UserOption[] = [];
  for (const option of options) {
    const roles = named.get(option.value);
    if (roles) {
      first.push({ ...option, label: `${option.label} · ${roles.join(", ")}` });
    } else {
      rest.push(option);
    }
  }
  return [...first, ...rest];
}

/**
 * The assignee picker for a task being written: the workspace's contacts, less
 * agent seats, plus a leading "Me". A task that names nobody goes to its writer.
 *
 * Renders nothing while `active` is false, and its roster walk is deferred to
 * that same flag — a note or meeting is not held by a colleague, so neither the
 * control nor the `/users` walk behind it appears while one is being logged.
 * Because it OFFERS colleagues it owes the roster-partial caveat beside it: a
 * picker missing contacts looks exactly like a small workspace, so the `Field`
 * carries the hint into the control's `aria-describedby`.
 */
export function TaskAssigneeField({
  active,
  value,
  onChange,
  records,
}: Readonly<{
  active: boolean;
  value: string;
  onChange: (next: string) => void;
  /** The records the task is about; colleagues named on them come first. */
  records?: readonly AssignedRecord[];
}>) {
  const t = useT();
  const { options, roster } = useAssignableUserOptions(active, records);
  const partialHint = useRosterPartialHint(useRosterPartial("user", active));
  if (!active) {
    return null;
  }
  return (
    <>
      <Field label={t("log.assignee")} hint={partialHint}>
        {(control) => (
          <Select
            {...control}
            options={[{ value: "", label: t("log.assigneeMe") }, ...options]}
            value={value}
            onChange={onChange}
          />
        )}
      </Field>
      <RosterFailedLine kind="user" roster={roster} />
    </>
  );
}
