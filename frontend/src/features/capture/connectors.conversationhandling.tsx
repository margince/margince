// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useId, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { requireVersion } from "../../api/version";
import { useNamedOwnerOptions } from "../../components/assigneepicker";
import { useUnsavedGuard } from "../../components/unsaved";
import {
  HandlingDueFields,
  HandlingRecipientFields,
  HandlingSaveButtons,
} from "../../components/websiteinquiryfields";
import { Badge, Field, TextInput } from "../../design-system/atoms";
import { DialogCancel } from "../../design-system/dialogcancel";
import { ErrorLine } from "../../design-system/errorline";
import { QueryStates, WriteRefused } from "../../design-system/querystates";
import { RecordFormDialog } from "../../design-system/recordformdialog";
import { formatNumber } from "../../format/format";
import { useLocale, usePlural, useT } from "../../i18n";
import { unwrap } from "../../lib/problem";

type Automation = components["schemas"]["Automation"];
type ChatPolicy = components["schemas"]["ChatConversationPolicy"];

/** The account a plan belongs to, as its row knows it. */
export type PlanAccount = Readonly<{
  id: string;
  name: string;
  readerTeamId: string;
  teamName: string;
}>;

/** The row's opener of the plan, for a reader who manages the account. An
 *  account without a reader team has nobody a plan could name. */
export function planOpener(
  manages: boolean,
  account: Readonly<{ id: string; readerTeamId?: string | null }>,
  name: string,
  teamName: string,
  open: (account: PlanAccount) => void,
): (() => void) | undefined {
  const team = account.readerTeamId;
  if (!manages || !team) return undefined;
  return () => open({ id: account.id, name, readerTeamId: team, teamName });
}

const CHAT_WORDS = {
  mode: "chatplan.mode",
  keepOwner: "chatplan.keepOwner",
  coordinatorHint: "chatplan.coordinatorHint",
  dueDays: "chatplan.dueDays",
} as const;

/** Everything one save sends, taken when it is pressed. */
type PlanDraft = Readonly<{
  account: string;
  automation?: Automation;
  name: string;
  policy: ChatPolicy;
  enabled: boolean;
}>;

function planKey(account: string) {
  return ["conversation-handling", account];
}

async function readPlan(account: string) {
  return unwrap(
    await api.GET("/channel-connections/{id}/conversation-handling", {
      params: { path: { id: account } },
    }),
  );
}

/** Conversation handling of one business messaging account: who answers a new
 *  conversation, and by when. Admin only; the server refuses anyone else. */
export function ConversationHandlingDialog({
  account,
  onClose,
}: Readonly<{ account: PlanAccount; onClose: () => void }>) {
  const t = useT();
  const plan = useQuery({
    queryKey: planKey(account.id),
    gcTime: 0,
    queryFn: () => readPlan(account.id),
  });
  if (plan.data) {
    return (
      <ConversationPlanEditor
        account={account}
        automation={plan.data.automation}
        readers={plan.data.reader_ids}
        onClose={onClose}
      />
    );
  }
  return (
    <RecordFormDialog
      open
      title={t("chatplan.menu")}
      onClose={onClose}
      fieldCount={1}
      actions={
        <DialogCancel onClose={onClose}>{t("deals.cancel")}</DialogCancel>
      }
      form={
        <QueryStates query={plan} pendingLabel={t("chatplan.menu")}>
          {null}
        </QueryStates>
      }
    />
  );
}

/** What a row says about the account's conversation handling: who gets a new
 *  conversation as a quiet fact, or, when nothing hands them out, a reason
 *  line that says so and names the fix. */
export type HandlingLine = Readonly<{
  fact?: string;
  gap?: string;
  /** The fact names someone who gets no work, so the row must not fold it. */
  unavailable?: boolean;
}>;

/** The account's handling line, read only by a reader who may open the plan,
 *  under the key the plan's save refreshes. */
export function useHandlingLine(
  account: string,
  enabled: boolean,
): HandlingLine {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const plan = useQuery({
    queryKey: [...planKey(account), "fact"],
    enabled,
    queryFn: () => readPlan(account),
  });
  const automation = plan.data?.automation;
  const policy = savedPolicy(account, automation);
  const owners =
    policy.mode === "coordinator"
      ? [policy.coordinator_id]
      : (policy.routing.owners ?? []);
  const live = automation?.status === "enabled";
  const named = useNamedOwnerOptions(owners, enabled && live);
  if (!plan.data) return {};
  if (!automation) return { gap: t("chatplan.gapNone") };
  if (!live) return { gap: t("chatplan.gapPaused") };
  if (!named.roster.data) return {};
  const names = owners.map(
    (id) => named.options.find((option) => option.value === id)?.label,
  );
  const [name] = names;
  // One who left the company or the reader team gets no work, so the row
  // must not read healthy.
  const readers = new Set(plan.data.reader_ids);
  if (
    name === undefined ||
    names.includes(undefined) ||
    owners.some((id) => !readers.has(id))
  )
    return { fact: t("chatplan.factUnavailable"), unavailable: true };
  if (policy.mode === "coordinator")
    return { fact: t("chatplan.factCoordinator", { name }) };
  if (owners.length > 1) {
    return {
      fact: plural("chatplan.factRotate", owners.length, {
        count: formatNumber(owners.length, locale),
      }),
    };
  }
  return { fact: t("chatplan.factOne", { name }) };
}

/** The handling gap belongs on a row that captures; any other row has a
 *  fault to fix first. */
export function handlingGap(
  status: string,
  handling: HandlingLine,
): readonly string[] {
  return status === "connected" && handling.gap ? [handling.gap] : [];
}

/** A row's facts with its handling line after them, once that is read. A
 *  row with no reader fact shows the handling line alone. */
export function withHandling(
  facts: string | null,
  handling: string | undefined,
): string | null {
  if (handling === undefined) return facts;
  return facts === null ? handling : `${facts} · ${handling}`;
}

// The saved params, read field by field: the automation answers them untyped.
function savedPolicy(account: string, automation?: Automation): ChatPolicy {
  const params = automation?.params ?? {};
  const text = (key: string) => {
    const value = params[key];
    return typeof value === "string" ? value : "";
  };
  const mode = params.mode;
  const routing = params.routing;
  const owners =
    typeof routing === "object" &&
    routing !== null &&
    "owners" in routing &&
    Array.isArray(routing.owners)
      ? routing.owners.filter((id): id is string => typeof id === "string")
      : [];
  return {
    chat_account_id: account,
    mode: mode === "rotate" || mode === "coordinator" ? mode : "one_colleague",
    routing: mode === "coordinator" ? {} : { owners },
    coordinator_id: text("coordinator_id"),
    due_in_days:
      typeof params.due_in_days === "number" ? params.due_in_days : 1,
    timezone: text("timezone"),
  };
}

function ConversationPlanEditor({
  account,
  automation: current,
  readers,
  onClose,
}: Readonly<{
  account: PlanAccount;
  automation?: Automation;
  readers: readonly string[];
  onClose: () => void;
}>) {
  const t = useT();
  const id = useId();
  const client = useQueryClient();
  const colleagues = useNamedOwnerOptions(readers);
  // The draft and the version a save sends come from one read. A refetch
  // with a colleague's newer plan then cannot carry this draft past it.
  const [automation] = useState(current);
  const [initial] = useState(() => savedPolicy(account.id, automation));
  const [policy, setPolicy] = useState(initial);
  const [initialName] = useState(
    () => automation?.name ?? t("chatplan.defaultName", { name: account.name }),
  );
  const [name, setName] = useState(initialName);
  const [attempted, setAttempted] = useState(false);
  const save = useMutation({
    mutationFn: async (draft: PlanDraft) =>
      unwrap(
        await api.PUT("/channel-connections/{id}/conversation-handling", {
          params: { path: { id: draft.account } },
          body: {
            name: draft.name,
            policy: draft.policy,
            enabled: draft.enabled,
            ...(draft.automation
              ? {
                  automation_id: draft.automation.id,
                  automation_version: requireVersion(draft.automation.version),
                }
              : {}),
          },
        }),
      ),
    onSuccess: async (_, draft) => {
      await client.invalidateQueries({ queryKey: planKey(draft.account) });
      await client.invalidateQueries({ queryKey: ["automations"] });
      onClose();
    },
  });
  // The fields a save cannot go ahead without, by label, in form order.
  const missing = [
    [name.trim() === "", t("auto.name")],
    [
      policy.mode !== "coordinator" &&
        (policy.routing.owners?.length ?? 0) === 0,
      t(policy.mode === "rotate" ? "inquiry.colleagues" : "inquiry.colleague"),
    ],
    [policy.coordinator_id === "", t("inquiry.coordinator")],
    [policy.timezone === "", t("auto.deadlineTimezone")],
  ]
    .filter((need): need is [true, string] => need[0] === true)
    .map(([, label]) => label);
  const submit = (enabled: boolean) => {
    if (missing.length > 0) {
      setAttempted(true);
      return;
    }
    save.mutate({
      account: account.id,
      automation,
      name: name.trim(),
      policy,
      enabled,
    });
  };
  const dirty =
    name !== initialName || JSON.stringify(policy) !== JSON.stringify(initial);
  useUnsavedGuard(dirty);
  const enabled = automation?.status === "enabled";
  return (
    <RecordFormDialog
      open
      title={t("chatplan.menu")}
      onClose={onClose}
      fieldCount={7}
      unsaved={dirty}
      closeDisabled={save.isPending}
      form={
        <form
          id={id}
          className="form-stack"
          onSubmit={(event) => {
            event.preventDefault();
            submit(true);
          }}
        >
          {automation ? (
            <Badge job="status" tone={enabled ? "success" : "warning"}>
              {t(enabled ? "auto.statusEnabled" : "auto.statusPaused")}
            </Badge>
          ) : (
            <Badge job="status" tone="warning">
              {t("inquiry.needsSetup")}
            </Badge>
          )}
          <p className="t-body">
            {t("chatplan.readersOnly", { team: account.teamName })}
          </p>
          <Field label={t("auto.name")}>
            {(control) => (
              <TextInput
                {...control}
                required
                maxLength={200}
                value={name}
                onChange={(event) => setName(event.target.value)}
              />
            )}
          </Field>
          <HandlingRecipientFields
            value={policy}
            onChange={setPolicy}
            colleagues={colleagues}
            words={CHAT_WORDS}
          />
          <HandlingDueFields
            value={policy}
            onChange={setPolicy}
            words={CHAT_WORDS}
          />
          {attempted && missing.length > 0 && (
            <ErrorLine inline>
              {t("inquiry.stillNeeded", { fields: missing.join(", ") })}
            </ErrorLine>
          )}
          <WriteRefused titleKey="chatplan.notSaved" error={save.error} />
        </form>
      }
      actions={
        <>
          <DialogCancel disabled={save.isPending} onClose={onClose}>
            {t("deals.cancel")}
          </DialogCancel>
          <HandlingSaveButtons
            on={enabled}
            pending={save.isPending}
            form={id}
            onSave={submit}
          />
        </>
      }
    />
  );
}
