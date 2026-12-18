// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { ifMatch, requireVersion } from "../../api/version";
import { useSaveDraft } from "../../design-system/savepage";
import { useLocale, useT } from "../../i18n";
import { problemFieldSentencesOf, unwrap } from "../../lib/problem";
import { PipelineBillingSetting } from "./settings.pipelinebilling";
import { PipelineDealNameSetting } from "./settings.pipelinedealname";

type Pipeline = components["schemas"]["Pipeline"];
type PipelineChanges = components["schemas"]["UpdatePipelineRequest"];
type PipelineDraft = Readonly<{
  opened: Pipeline;
  stage: string;
  template: string;
}>;

const untouched = (pipeline: Pipeline): PipelineDraft => ({
  opened: pipeline,
  stage: pipeline.billing_asked_from_stage_id ?? "",
  template: pipeline.deal_name_template ?? "",
});

function changesOf({
  opened,
  stage,
  template,
}: PipelineDraft): PipelineChanges {
  const saved = untouched(opened);
  return {
    ...(stage !== saved.stage && {
      billing_asked_from_stage_id: stage || null,
    }),
    ...(template.trim() !== saved.template && {
      deal_name_template: template.trim() || null,
    }),
  };
}

const holdsChanges = (draft: PipelineDraft) =>
  Object.keys(changesOf(draft)).length > 0;

// A draft with no change to send follows the live pipeline, so a later edit is
// sent at the live version. It keeps typed spaces that still match.
function currentOf(draft: PipelineDraft | undefined, pipeline: Pipeline) {
  const live = untouched(pipeline);
  if (draft === undefined) return live;
  if (holdsChanges(draft)) return draft;
  return draft.template.trim() === live.template
    ? { ...live, template: draft.template }
    : live;
}

/**
 * The billing stage and the deal name template as one draft. One write sends
 * both, because each write moves the version the other was opened at.
 */
export function PipelineDealSettings({
  pipeline,
  canEdit,
}: Readonly<{ pipeline: Pipeline; canEdit: boolean }>) {
  const t = useT();
  const { locale } = useLocale();
  const client = useQueryClient();
  const [draft, setDraft] = useState<PipelineDraft>();
  const current = currentOf(draft, pipeline);
  const save = useMutation({
    mutationFn: async (sent: PipelineDraft) =>
      unwrap(
        await api.PATCH("/pipelines/{id}", {
          params: {
            path: { id: sent.opened.id },
            ...ifMatch(requireVersion(sent.opened.version)),
          },
          body: changesOf(sent),
        }),
        t,
      ),
    onSuccess: async () => {
      await client.invalidateQueries({ queryKey: ["pipelines"] });
      setDraft(undefined);
    },
  });
  useSaveDraft({
    dirty: holdsChanges(current),
    save: () => save.mutateAsync(current),
    discard: () => {
      setDraft(undefined);
      save.reset();
    },
    placed: ["billing_asked_from_stage_id", "deal_name_template"],
  });
  const edit = (change: Partial<Omit<PipelineDraft, "opened">>) =>
    setDraft((before) => {
      const next = { ...currentOf(before, pipeline), ...change };
      const saved = untouched(next.opened);
      return next.stage === saved.stage && next.template === saved.template
        ? undefined
        : next;
    });
  const faults = problemFieldSentencesOf(save.error, locale);
  const disabled = !canEdit || save.isPending || Boolean(pipeline.archived_at);
  return (
    <>
      <PipelineBillingSetting
        pipeline={pipeline}
        stage={current.stage}
        onChange={(stage) => edit({ stage })}
        disabled={disabled}
        error={faults.get("billing_asked_from_stage_id")}
      />
      <PipelineDealNameSetting
        pipelineName={pipeline.name}
        template={current.template}
        onChange={(template) => edit({ template })}
        disabled={disabled}
        error={faults.get("deal_name_template")}
      />
    </>
  );
}
