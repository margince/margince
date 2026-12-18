// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { ifMatch, requireVersion } from "../../api/version";
import { Field, TextInput } from "../../design-system/field";
import { useSaveDraft } from "../../design-system/savepage";
import { useT } from "../../i18n";
import { problemMessageOf, unwrap } from "../../lib/problem";

type Pipeline = components["schemas"]["Pipeline"];
type NameDraft = Readonly<{ opened: Pipeline; template: string }>;

const SAMPLE_COMPANY = "Acme GmbH";
const NAME_LIMIT = 120;

function exampleName(template: string, pipeline: string): string {
  const name = template
    .replaceAll("{company}", SAMPLE_COMPANY)
    .replaceAll("{pipeline}", pipeline)
    .trim();
  return name === ""
    ? SAMPLE_COMPANY
    : Array.from(name).slice(0, NAME_LIMIT).join("");
}

export function PipelineDealNameSetting({
  pipeline,
  canEdit,
}: Readonly<{ pipeline: Pipeline; canEdit: boolean }>) {
  const t = useT();
  const client = useQueryClient();
  const [draft, setDraft] = useState<NameDraft>();
  const saved = pipeline.deal_name_template ?? "";
  const current = draft ?? { opened: pipeline, template: saved };
  const save = useMutation({
    mutationFn: async ({ opened, template }: NameDraft) =>
      unwrap(
        await api.PATCH("/pipelines/{id}", {
          params: {
            path: { id: opened.id },
            ...ifMatch(requireVersion(opened.version)),
          },
          body: { deal_name_template: template.trim() || null },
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
      current.template.trim() !== (current.opened.deal_name_template ?? ""),
    save: () => save.mutateAsync(current),
    discard: () => {
      setDraft(undefined);
      save.reset();
    },
    placed: ["deal_name_template"],
  });
  return (
    <Field
      label={t("pipeline.dealNameTemplate")}
      hint={
        <>
          {t("pipeline.dealNameTemplateHint")}{" "}
          {t("pipeline.dealNameTemplateExample", {
            name: exampleName(current.template, pipeline.name),
          })}
        </>
      }
      error={save.error ? problemMessageOf(save.error, t) : undefined}
    >
      {(control) => (
        <TextInput
          {...control}
          value={current.template}
          maxLength={NAME_LIMIT}
          placeholder={t("pipeline.dealNameTemplatePlaceholder")}
          disabled={!canEdit || save.isPending || Boolean(pipeline.archived_at)}
          onChange={(event) => {
            const template = event.target.value;
            setDraft((before) => {
              const opened = before?.opened ?? pipeline;
              return template === (opened.deal_name_template ?? "")
                ? undefined
                : { opened, template };
            });
          }}
        />
      )}
    </Field>
  );
}
