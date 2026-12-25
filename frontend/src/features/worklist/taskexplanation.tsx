// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Why one task is on the list, written from that task's own records.
//
// The server writes it once per reader and keeps it until the task, its
// message or the relationship moves. So it is asked for only when the details
// open, or for the one task Home holds in hand. Facts are what happened, the assessment is what waiting costs, and the
// recommendation is the next step. A section the server left unsaid is not
// drawn, because no sentence here may fit any other task.

import { useQuery } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { api } from "../../api/client";
import { openCitation } from "../../components/citationroute";
import {
  type BriefSentence,
  Citations,
  type Cited,
  SentenceList,
} from "../../components/citations";
import { AiPending } from "../../design-system/aipending";
import { AiReveal } from "../../design-system/aireveal";
import { Button } from "../../design-system/atoms";
import { Voice, type VoiceKind } from "../../design-system/voice";
import { useT } from "../../i18n";
import { useOpenSource, useSourceOpener } from "../../lib/opensource";
import { unwrap } from "../../lib/problem";

export function useTaskExplanation(taskId: string, enabled = true) {
  const t = useT();
  return useQuery({
    queryKey: ["task-explanation", taskId],
    enabled,
    queryFn: async () =>
      unwrap(
        await api.GET("/activities/{id}/task-explanation", {
          params: { path: { id: taskId } },
        }),
        t,
      ),
    // The answer is cached server-side on its inputs, so a reopen within the
    // session needs no second round trip.
    staleTime: 5 * 60 * 1000,
  });
}

export type TaskExplanationParts = Readonly<{
  happened: BriefSentence[];
  stakes: BriefSentence[];
  next: BriefSentence[];
}>;

/** The explanation's sentences, by the section each belongs to. */
export function explanationParts(
  sentences: readonly BriefSentence[],
): TaskExplanationParts {
  return {
    happened: sentences.filter((s) => (s.nature ?? "fact") === "fact"),
    stakes: sentences.filter((s) => s.nature === "assessment"),
    next: sentences.filter((s) => s.nature === "recommendation"),
  };
}

/** The sections a task's details draw, in the panel's own section shape. */
export function TaskExplanationSections({
  taskId,
  section,
  todo,
}: Readonly<{
  taskId: string;
  section: (heading: string, children: ReactNode) => ReactNode;
  // The row's verbs and request check: under the recommendation's heading when
  // there is one, else on their own, since no heading names them.
  todo?: ReactNode;
}>) {
  const t = useT();
  const explanation = useTaskExplanation(taskId);
  const openerFor = useSourceOpener();
  const onOpenEmail = (id: string) => openerFor({ id, kind: "email" })?.();
  if (explanation.isPending) {
    return section(
      t("worklist.why.happened"),
      <AiPending label={t("worklist.why.writing")} lines={3} />,
    );
  }
  const parts = explanationParts(explanation.data?.sentences ?? []);
  const byModel = explanation.data?.generated_by === "model";
  const said = (kind: VoiceKind, sentences: BriefSentence[]) => (
    <AiReveal
      text={byModel ? sentences.map((s) => s.text).join(" ") : undefined}
    >
      <SentenceList
        kind={kind}
        natures={false}
        sentences={sentences}
        onOpenRecord={openCitation}
        onOpenEmail={onOpenEmail}
      />
    </AiReveal>
  );
  return (
    <>
      {parts.happened.length > 0 &&
        section(t("worklist.why.happened"), said("update", parts.happened))}
      {parts.stakes.length > 0 &&
        section(t("worklist.why.consequence"), said("insight", parts.stakes))}
      {parts.next.length > 0
        ? section(
            t("worklist.why.todo"),
            <>
              {said("suggestion", parts.next)}
              {todo && <div className="worklist-why-todo">{todo}</div>}
            </>,
          )
        : todo}
    </>
  );
}

/** A block that puts a step forward is a suggestion; any other is a reading. */
export function explanationKind(
  sentences: readonly BriefSentence[],
): VoiceKind {
  return sentences.some((s) => s.nature === "recommendation")
    ? "suggestion"
    : "insight";
}

export type TaskStoryParts = Readonly<{
  story: BriefSentence[];
  rest: BriefSentence[];
}>;

/**
 * Home's split of the explanation. The source fact and the first next step
 * lead, or the stakes when neither was said. The rest waits under a fold.
 * An internal check leads with the fact alone: its next step is not the reader's to take.
 */
export function storyParts(
  sentences: readonly BriefSentence[],
  factsOnly = false,
): TaskStoryParts {
  const { happened, stakes, next } = explanationParts(sentences);
  const lead = [happened[0], factsOnly ? undefined : next[0]].filter(
    (sentence): sentence is BriefSentence => sentence !== undefined,
  );
  const story = lead.length > 0 ? lead : stakes.slice(0, 1);
  return {
    story,
    rest: sentences.filter((sentence) => !story.includes(sentence)),
  };
}

/** The story under Home's task title, from the cached explanation. */
export function TaskStory({
  taskId,
  factsOnly,
}: Readonly<{ taskId: string; factsOnly: boolean }>) {
  const t = useT();
  const explanation = useTaskExplanation(taskId);
  if (explanation.isPending) {
    return <AiPending label={t("worklist.why.writing")} lines={2} />;
  }
  const { story } = storyParts(explanation.data?.sentences ?? [], factsOnly);
  if (story.length === 0) return null;
  const text = story.map((sentence) => sentence.text).join(" ");
  return (
    <AiReveal
      text={explanation.data?.generated_by === "model" ? text : undefined}
    >
      <div className="task-home-story">
        <Voice kind={explanationKind(story)}>{text}</Voice>
      </div>
    </AiReveal>
  );
}

/**
 * Every record the explanation cites, once, less the task's own source, which
 * the panel draws itself. A named message or call reads by its own title.
 */
export function TaskSources({
  taskId,
  own,
}: Readonly<{ taskId: string; own?: string | null }>) {
  const explanation = useTaskExplanation(taskId);
  const openerFor = useSourceOpener();
  const openSource = useOpenSource();
  const cited = citedOnce(explanation.data?.sentences ?? [], own);
  if (cited.length === 0) return null;
  const titled = cited.filter(
    (each) =>
      each.entity_type === "activity" && each.name && !each.email_summary,
  );
  const rest = cited.filter((each) => !titled.includes(each));
  return (
    <div className="task-home-sources">
      {titled.length > 0 && (
        <ul className="task-home-source-list">
          {titled.map((each) => (
            <li key={each.entity_id}>
              {openSource ? (
                <Button
                  variant="link"
                  onClick={() => openSource(each.entity_id)}
                >
                  {each.name}
                </Button>
              ) : (
                each.name
              )}
            </li>
          ))}
        </ul>
      )}
      {rest.length > 0 && (
        <div>
          <Citations
            evidence={rest}
            onOpenRecord={openCitation}
            onOpenEmail={(id) => openerFor({ id, kind: "email" })?.()}
          />
        </div>
      )}
    </div>
  );
}

/** The explanation's citations, each record once, in the order first cited. */
function citedOnce(
  sentences: readonly BriefSentence[],
  own?: string | null,
): Cited[] {
  const seen = new Set<string>();
  return sentences
    .flatMap((sentence) => sentence.evidence)
    .filter((each) => {
      const key = `${each.entity_type}:${each.entity_id}`;
      if (each.entity_id === own || seen.has(key)) return false;
      seen.add(key);
      return true;
    });
}

/** How many records `TaskSources` draws, for the fold's count. */
export function useTaskSourceCount(taskId: string, own?: string | null) {
  const explanation = useTaskExplanation(taskId);
  return citedOnce(explanation.data?.sentences ?? [], own).length;
}
