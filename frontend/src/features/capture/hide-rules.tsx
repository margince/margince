// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useQueryClient } from "@tanstack/react-query";
import { useId, useRef, useState } from "react";
import {
  Button,
  EmptyState,
  Field,
  Modal,
  SegmentedControl,
  TextInput,
} from "../../design-system/atoms";
import { DialogCancel } from "../../design-system/dialogcancel";
import { Heading } from "../../design-system/heading";
import { IconAction } from "../../design-system/iconaction";
import { Trash2 } from "../../design-system/icons";
import { PanelIntro } from "../../design-system/panel";
import { QueryStates, WriteRefused } from "../../design-system/querystates";
import { useFieldFaults } from "../../design-system/savepage";
import { SettingList, SettingRow } from "../../design-system/settingrow";
import { formatNumber } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useCanWrite, useGrantRefused } from "../../lib/capability";
import { hideRuleMessage } from "../../lib/capturevalue";
import {
  HIDE_RULE_MAX,
  type HideRule,
  type HideRuleBody,
  hideRulesFull,
  useAddHideRule,
  useHideRules,
  useRemoveHideRule,
} from "../../lib/hiderules";
import { labelFor } from "../../lib/labelfor";
import { blankRequired } from "../../lib/problem";
import {
  neighbourVerb,
  useRowHandoff,
  useUndoableRemoval,
} from "../../lib/undoableremoval";

// The seat's standing rules, each naming a sender or a domain whose later mail
// is hidden. The rules are the reader's own; nobody else's are listed here.

type Scope = HideRule["scope"];

const SCOPES: readonly Scope[] = ["sender", "domain"];

const scopeLabel: Record<Scope, MessageKey> = {
  sender: "hideRules.scope.sender",
  domain: "hideRules.scope.domain",
};

export function HideRules() {
  const t = useT();
  const query = useHideRules();
  return (
    <>
      <PanelIntro>{t("hideRules.reach")}</PanelIntro>
      <PanelIntro>{t("hideRules.spared")}</PanelIntro>
      <PanelIntro>{t("hideRules.kept")}</PanelIntro>
      <QueryStates
        query={query}
        pendingLabel={t("hideRules.title")}
        pendingLines={3}
        keep
      >
        <RuleList rules={query.data ?? []} />
      </QueryStates>
    </>
  );
}

function RuleList({ rules }: Readonly<{ rules: readonly HideRule[] }>) {
  const t = useT();
  const { locale } = useLocale();
  const mayWrite = useCanWrite("activity", "update");
  const readOnly = useGrantRefused({ object: "activity", action: "update" });
  const max = formatNumber(HIDE_RULE_MAX, locale);
  const [adding, setAdding] = useState(false);
  const queryClient = useQueryClient();
  const addVerb = useRef<HTMLButtonElement>(null);
  const fullId = useId();
  const full = rules.length >= HIDE_RULE_MAX;
  return (
    <>
      {readOnly && <PanelIntro>{t("hideRules.readOnly")}</PanelIntro>}
      {(mayWrite || rules.length > 0) && (
        <SettingList testId="hide-rules">
          {mayWrite && (
            <SettingRow
              label={t("hideRules.addLabel")}
              description={
                <span id={fullId}>
                  {full
                    ? t("hideRules.full", { max })
                    : t("hideRules.addDescription")}
                </span>
              }
              control={
                <Button
                  ref={addVerb}
                  aria-haspopup="dialog"
                  reasonId={full ? fullId : undefined}
                  onClick={() => setAdding(true)}
                >
                  {t("hideRules.add")}
                </Button>
              }
            />
          )}
          {rules.map((rule) => (
            <RuleRow
              key={rule.id}
              rule={rule}
              mayWrite={mayWrite}
              max={max}
              landing={() => addVerb.current}
            />
          ))}
        </SettingList>
      )}
      {rules.length === 0 && <EmptyState>{t("hideRules.empty")}</EmptyState>}
      {adding && (
        <AddRuleDialog
          max={max}
          onClose={() => setAdding(false)}
          // The rule that fills the list disables the button in the same
          // commit as the close, so the list is asked and not the button.
          returnFocusTo={() =>
            hideRulesFull(queryClient)
              ? neighbourVerb(addVerb.current)
              : addVerb.current
          }
        />
      )}
    </>
  );
}

function RuleRow({
  rule,
  mayWrite,
  max,
  landing,
}: Readonly<{
  rule: HideRule;
  mayWrite: boolean;
  max: string;
  landing: () => HTMLElement | null;
}>) {
  const t = useT();
  const verbs = useRowHandoff(landing);
  const toasts = useUndoableRemoval<HideRuleBody>({
    removed: t("hideRules.removed"),
    restored: t("hideRules.restored"),
    restoreRefused: (error) => hideRuleMessage(error, undefined, t, max),
  });
  const restore = useAddHideRule(toasts.restored);
  const remove = useRemoveHideRule(
    toasts.removed((rule) => restore.mutate(rule)),
  );
  return (
    <SettingRow
      label={rule.value}
      description={t(labelFor(scopeLabel, rule.scope))}
      control={
        mayWrite && (
          <span className="cell-actions" ref={verbs}>
            <IconAction
              variant="ghost"
              pending={remove.isPending}
              label={t("hideRules.remove", { value: rule.value })}
              icon={<Trash2 aria-hidden />}
              onClick={() => remove.mutate(rule)}
            />
          </span>
        )
      }
    />
  );
}

// Mounted only while it is open, so a half-typed address is gone the next time.
function AddRuleDialog({
  max,
  onClose,
  returnFocusTo,
}: Readonly<{
  max: string;
  onClose: () => void;
  returnFocusTo: () => HTMLElement | null;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const add = useAddHideRule();
  const headingId = useId();
  const formId = useId();
  const [faults, faultsRoot] = useFieldFaults();
  const [scope, setScope] = useState<Scope>("sender");
  const [draft, setDraft] = useState("");
  const value = draft.trim();
  const valueLabel = t(
    scope === "sender" ? "hideRules.address" : "hideRules.scope.domain",
  );
  return (
    <Modal
      open
      onClose={onClose}
      closeDisabled={add.isPending}
      returnFocusTo={returnFocusTo}
      labelledBy={headingId}
      intent="form"
    >
      <Heading size="large" id={headingId} className="t-h2 modal-title">
        {t("hideRules.addLabel")}
      </Heading>
      <form
        id={formId}
        ref={faultsRoot}
        className="form-stack"
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          const blank = blankRequired(locale, { value: [valueLabel, value] });
          if (faults.show(blank)) return;
          add.mutate({ scope, value }, { onSuccess: onClose });
        }}
      >
        <SegmentedControl
          options={SCOPES}
          value={scope}
          onChange={(next) => {
            setScope(next);
            faults.edited("value");
          }}
          labels={{
            sender: t("hideRules.scope.sender"),
            domain: t("hideRules.scope.domain"),
          }}
          label={t("hideRules.scopeLabel")}
        />
        <Field
          label={valueLabel}
          required
          hint={t(
            scope === "sender"
              ? "hideRules.senderHint"
              : "hideRules.domainHint",
          )}
          error={faults.of("value")}
        >
          {(control) => (
            <TextInput
              {...control}
              value={draft}
              placeholder={t(
                scope === "sender"
                  ? "captureExclusions.placeholder.address"
                  : "captureExclusions.placeholder.domain",
              )}
              onChange={(event) => {
                setDraft(event.target.value);
                faults.edited("value");
              }}
            />
          )}
        </Field>
        {add.isError && (
          <WriteRefused
            titleKey="hideRules.notAdded"
            message={hideRuleMessage(add.error, add.variables?.scope, t, max)}
          />
        )}
      </form>
      <div className="actions">
        <DialogCancel type="button" onClose={onClose}>
          {t("create.cancel")}
        </DialogCancel>
        <Button
          type="submit"
          form={formId}
          variant="primary"
          pending={add.isPending}
        >
          {t("hideRules.add")}
        </Button>
      </div>
    </Modal>
  );
}
