// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { ifMatch, requireVersion } from "../../api/version";
import { Field } from "../../design-system/atoms";
import { useSaveDraft } from "../../design-system/savepage";
import { Select } from "../../design-system/select";
import { useT } from "../../i18n";
import { problemMessageOf, unwrap } from "../../lib/problem";

type Pipeline = components["schemas"]["Pipeline"];
type BillingDraft = Readonly<{ opened: Pipeline; stage: string }>;

export function PipelineBillingSetting({
  pipeline,
  canEdit,
}: Readonly<{ pipeline: Pipeline; canEdit: boolean }>) {
  const t = useT();
  const client = useQueryClient();
  const [draft, setDraft] = useState<BillingDraft>();
  const current = draft ?? {
    opened: pipeline,
    stage: pipeline.billing_asked_from_stage_id ?? "",
  };
  const save = useMutation({
    mutationFn: async ({ opened, stage }: BillingDraft) =>
      unwrap(
        await api.PATCH("/pipelines/{id}", {
          params: {
            path: { id: opened.id },
            ...ifMatch(requireVersion(opened.version)),
          },
          body: { billing_asked_from_stage_id: stage || null },
        }),
        t,
      ),
    onSuccess: async () => {
      await client.invalidateQueries({ queryKey: ["pipelines"] });
      setDraft(undefined);
    },
  });
  useSaveDraft({
    dirty:
      draft !== undefined &&
      current.stage !== (current.opened.billing_asked_from_stage_id ?? ""),
    save: () => save.mutateAsync(current),
    discard: () => {
      setDraft(undefined);
      save.reset();
    },
    placed: ["billing_asked_from_stage_id"],
  });
  const options = [
    { value: "", label: t("pipeline.billingAtWin") },
    ...(pipeline.stages ?? [])
      .filter((stage) => stage.semantic === "open")
      .map((stage) => ({ value: stage.id, label: stage.name })),
  ];
  return (
    <Field
      label={t("pipeline.billingStage")}
      hint={t("pipeline.billingHint")}
      error={save.error ? problemMessageOf(save.error, t) : undefined}
    >
      {(control) => (
        <Select
          {...control}
          value={current.stage}
          options={options}
          disabled={!canEdit || save.isPending || Boolean(pipeline.archived_at)}
          onChange={(stage) =>
            setDraft((before) => {
              const opened = before?.opened ?? pipeline;
              return stage === (opened.billing_asked_from_stage_id ?? "")
                ? undefined
                : { opened, stage };
            })
          }
        />
      )}
    </Field>
  );
}
