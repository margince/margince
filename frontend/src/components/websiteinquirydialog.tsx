// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useId, useState } from "react";
import { api } from "../api/client";
import type { components } from "../api/schema";
import { ifMatch, requireVersion } from "../api/version";
import { Badge, Button, Field, TextInput } from "../design-system/atoms";
import { ErrorLine } from "../design-system/errorline";
import { QueryStates, WriteRefused } from "../design-system/querystates";
import { RecordFormDialog } from "../design-system/recordformdialog";
import { Select } from "../design-system/select";
import { formatDateTime, formatNumber } from "../format/format";
import { useLocale, useT } from "../i18n";
import { useCan } from "../lib/capability";
import { unwrap } from "../lib/problem";
import { useMe } from "../lib/session";
import {
  newInquiryPolicy,
  WEB_FORMS_KEY,
  type WebsiteInquiryPolicy,
} from "../lib/websiteinquiries";
import { EntityRef } from "./entityref";
import { useUnsavedGuard } from "./unsaved";
import { WebsiteInquiryExistingDialog } from "./websiteinquiryexisting";
import { inquiryModeLabel, WebsiteInquiryFields } from "./websiteinquiryfields";

type WebForm = components["schemas"]["WebForm"];
type Automation = components["schemas"]["Automation"];

export function WebsiteInquiryDialog({
  form,
  formId,
  automation,
  onClose,
}: Readonly<{
  form?: WebForm;
  formId?: string;
  automation?: Automation;
  onClose: () => void;
}>) {
  const t = useT();
  const canRead = useCan("integrations", "read");
  const [chosen, setChosen] = useState(form);
  const [existing, setExisting] = useState(false);
  const forms = useQuery({
    queryKey: [WEB_FORMS_KEY],
    enabled: canRead && !chosen && !formId,
    queryFn: async () => unwrap(await api.GET("/web-forms")),
  });
  const single = useQuery({
    queryKey: ["website-inquiry-form", formId],
    gcTime: 0,
    enabled: canRead && !chosen && !!formId,
    queryFn: async () =>
      unwrap(
        await api.GET("/web-forms/{id}", {
          params: { path: { id: formId ?? "" } },
        }),
      ),
  });
  const selected = chosen ?? single.data;
  const policyId = automation?.id ?? selected?.handling_automation_id;
  const policy = useQuery({
    queryKey: ["website-inquiry-policy", policyId],
    gcTime: 0,
    enabled: !!policyId,
    queryFn: async () =>
      unwrap(
        await api.GET("/automations/{id}", {
          params: { path: { id: policyId ?? "" } },
        }),
      ),
  });
  if (existing && selected && policy.data?.inquiry_policy) {
    return (
      <WebsiteInquiryExistingDialog
        form={selected}
        automation={policy.data}
        onClose={onClose}
      />
    );
  }
  if (selected && (!policyId || policy.data)) {
    return (
      <InquiryPolicyEditor
        key={selected.id}
        form={selected}
        automation={policy.data}
        onHandleExisting={() => setExisting(true)}
        onClose={onClose}
      />
    );
  }
  const query = selected ? policy : formId ? single : forms;
  return (
    <RecordFormDialog
      open
      title={t("inquiry.handling")}
      onClose={onClose}
      fieldCount={1}
      actions={<Button onClick={onClose}>{t("deals.cancel")}</Button>}
      form={
        canRead ? (
          <QueryStates query={query} pendingLabel={t("inquiry.handling")}>
            <Field label={t("inquiry.form")}>
              {(control) => (
                <Select
                  {...control}
                  options={(forms.data?.data ?? []).map((entry) => ({
                    value: entry.id,
                    label: entry.name,
                  }))}
                  value=""
                  onChange={(id) =>
                    setChosen(forms.data?.data.find((entry) => entry.id === id))
                  }
                  placeholder={t("inquiry.chooseForm")}
                />
              )}
            </Field>
          </QueryStates>
        ) : (
          <p>{t("inquiry.formAccess")}</p>
        )
      }
    />
  );
}

type HandlingSave = Readonly<{
  form: WebForm;
  automation?: Automation;
  name: string;
  policy: WebsiteInquiryPolicy;
  enabled: boolean;
}>;

function InquiryPolicyEditor({
  form,
  automation,
  onHandleExisting,
  onClose,
}: Readonly<{
  form: WebForm;
  automation?: Automation;
  onHandleExisting: () => void;
  onClose: () => void;
}>) {
  const t = useT();
  const id = useId();
  const client = useQueryClient();
  const me = useMe();
  const [opening] = useState(() => ({ form, automation }));
  const [initial] = useState(
    () =>
      automation?.inquiry_policy ??
      newInquiryPolicy(t("inquiry.taskTitleDefault"), form.id),
  );
  const [policy, setPolicy] = useState(initial);
  const [initialName] = useState(
    () => automation?.name ?? `${t("inquiry.handling")} · ${form.name}`,
  );
  const [name, setName] = useState(initialName);
  const [reviewing, setReviewing] = useState(false);
  const preview = useQuery({
    queryKey: [
      "website-inquiry-preview",
      opening.form.id,
      opening.automation?.id,
      policy,
    ],
    enabled: reviewing,
    retry: false,
    refetchOnWindowFocus: false,
    queryFn: async () =>
      unwrap(
        await api.POST("/web-forms/{id}/handling/preview", {
          params: { path: { id: opening.form.id } },
          body: {
            policy,
            selected: [],
            ...reviewedAutomation(opening.automation),
          },
        }),
      ),
  });
  const save = useMutation({
    mutationFn: async (review: HandlingSave) =>
      unwrap(
        await api.PUT("/web-forms/{id}/handling", {
          params: {
            path: { id: review.form.id },
            ...ifMatch(review.form.version),
          },
          body: {
            name: review.name,
            policy: review.policy,
            enabled: review.enabled,
            ...reviewedAutomation(review.automation),
          },
        }),
      ),
    onSuccess: async () => {
      await client.invalidateQueries({ queryKey: [WEB_FORMS_KEY] });
      await client.invalidateQueries({ queryKey: ["automations"] });
      onClose();
    },
  });
  const saveReview = (enabled: boolean) =>
    save.mutate({
      form: opening.form,
      automation: opening.automation,
      name: name.trim(),
      policy,
      enabled,
    });
  // The fields a review cannot go ahead without, by label, in form order.
  // Review stays pressable; a press with one missing names it instead.
  const missing = [
    [policy.form_id.trim() === "", t("inquiry.form")],
    [
      policy.mode !== "coordinator" &&
        (policy.routing.owners?.length ?? 0) === 0,
      t(policy.mode === "rotate" ? "inquiry.colleagues" : "inquiry.colleague"),
    ],
    [policy.coordinator_id.trim() === "", t("inquiry.coordinator")],
    [policy.task_title.trim() === "", t("inquiry.taskTitle")],
    [policy.timezone.trim() === "", t("auto.deadlineTimezone")],
  ]
    .filter((need): need is [true, string] => need[0] === true)
    .map(([, label]) => label);
  const [attempted, setAttempted] = useState(false);
  const dirty =
    name !== initialName || JSON.stringify(policy) !== JSON.stringify(initial);
  useUnsavedGuard(dirty);
  return (
    <RecordFormDialog
      open
      title={t("inquiry.handling")}
      onClose={onClose}
      fieldCount={8}
      unsaved={dirty}
      closeDisabled={save.isPending}
      form={
        <form
          id={id}
          className="form-stack"
          onSubmit={(event) => {
            event.preventDefault();
            if (missing.length > 0) {
              setAttempted(true);
              return;
            }
            setReviewing(true);
          }}
        >
          <InquiryConfigurationBadge automation={opening.automation} />
          {opening.automation && !reviewing && (
            <ExistingInquiryAction
              disabled={dirty || save.isPending}
              onClick={onHandleExisting}
            />
          )}
          {reviewing ? (
            <>
              <p className="t-body">{t("inquiry.pausedConversionWarning")}</p>
              <InquiryPolicyReview
                policy={policy}
                form={opening.form}
                name={name}
                authorizer={opening.automation?.owner_id ?? me.data?.user.id}
              />
              <QueryStates
                query={preview}
                pendingLabel={t("inquiry.deadlinePreview")}
              >
                {preview.data && (
                  <InquiryDeadlineExample
                    value={preview.data}
                    zone={policy.timezone}
                  />
                )}
              </QueryStates>
            </>
          ) : (
            <>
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
              <WebsiteInquiryFields
                form={opening.form}
                value={policy}
                onChange={setPolicy}
              />
            </>
          )}
          {attempted && !reviewing && missing.length > 0 && (
            <ErrorLine inline>
              {t("inquiry.stillNeeded", { fields: missing.join(", ") })}
            </ErrorLine>
          )}
          <WriteRefused titleKey="inquiry.notSaved" error={save.error} />
        </form>
      }
      actions={
        <>
          <Button
            disabled={save.isPending}
            onClick={reviewing ? () => setReviewing(false) : onClose}
          >
            {t(reviewing ? "inquiry.back" : "deals.cancel")}
          </Button>
          {reviewing ? (
            <>
              <Button
                disabled={save.isPending || preview.isFetching || !preview.data}
                onClick={() => saveReview(false)}
              >
                {t("inquiry.savePaused")}
              </Button>
              <Button
                variant="primary"
                pending={save.isPending}
                disabled={preview.isFetching || !preview.data}
                onClick={() => saveReview(true)}
              >
                {t("inquiry.enable")}
              </Button>
            </>
          ) : (
            <Button type="submit" form={id} variant="primary">
              {t("inquiry.review")}
            </Button>
          )}
        </>
      }
    />
  );
}

function ExistingInquiryAction({
  disabled,
  onClick,
}: Readonly<{ disabled: boolean; onClick: () => void }>) {
  const t = useT();
  const read = useCan("activity", "read");
  const update = useCan("activity", "update");
  const create = useCan("activity", "create");
  const can = read && update && create;
  if (!can) return null;
  return (
    <Button disabled={disabled} onClick={onClick}>
      {t("inquiry.existing")}
    </Button>
  );
}

function InquiryPolicyReview({
  policy,
  form,
  name,
  authorizer,
}: Readonly<{
  policy: WebsiteInquiryPolicy;
  form: WebForm;
  name: string;
  authorizer?: string;
}>) {
  const t = useT();
  const { locale } = useLocale();
  return (
    <>
      <p>{t("inquiry.conversion")}</p>
      <dl>
        <dt>{t("auto.name")}</dt>
        <dd>{name}</dd>
        <dt>{t("auto.colOwner")}</dt>
        <dd>
          {authorizer ? (
            <EntityRef kind="user" id={authorizer} asText />
          ) : (
            t("auto.ownerNone")
          )}
        </dd>
        <dt>{t("inquiry.form")}</dt>
        <dd>{form.name}</dd>
        <dt>{t("inquiry.mode")}</dt>
        <dd>{inquiryModeLabel(policy.mode, t)}</dd>
        {policy.mode !== "coordinator" && (
          <>
            <dt>{t("inquiry.colleagues")}</dt>
            <dd>
              <ul>
                {(policy.routing.owners ?? []).map((owner) => (
                  <li key={owner}>
                    <EntityRef kind="user" id={owner} asText />
                  </li>
                ))}
              </ul>
            </dd>
          </>
        )}
        <dt>{t("inquiry.coordinator")}</dt>
        <dd>
          <EntityRef kind="user" id={policy.coordinator_id} asText />
        </dd>
        <dt>{t("inquiry.taskTitle")}</dt>
        <dd>{policy.task_title}</dd>
        <dt>{t("inquiry.dueDays")}</dt>
        <dd>{formatNumber(policy.due_in_days, locale)}</dd>
        <dt>{t("auto.deadlineTimezone")}</dt>
        <dd>{policy.timezone}</dd>
      </dl>
      <p>{t("inquiry.futureOnly")}</p>
    </>
  );
}

function InquiryDeadlineExample({
  value,
  zone,
}: Readonly<{
  value: components["schemas"]["WebsiteInquiryHandlingPreview"];
  zone: string;
}>) {
  const t = useT();
  const { locale } = useLocale();
  return (
    <p>
      {t("inquiry.deadlineExample", {
        received: formatDateTime(value.received_at, locale, zone),
        due: formatDateTime(value.example_due_at, locale, zone),
        zone,
      })}
    </p>
  );
}

function reviewedAutomation(automation: Automation | undefined) {
  return automation
    ? {
        automation_id: automation.id,
        automation_version: requireVersion(automation.version),
      }
    : {};
}

function InquiryConfigurationBadge({
  automation,
}: Readonly<{ automation?: Automation }>) {
  const t = useT();
  if (!automation)
    return <Badge tone="warning">{t("inquiry.needsSetup")}</Badge>;
  const enabled = automation.status === "enabled";
  return (
    <Badge tone={enabled ? "success" : "warning"}>
      {t(enabled ? "auto.statusEnabled" : "auto.statusPaused")}
    </Badge>
  );
}
