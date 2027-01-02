// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Button } from "../../design-system/button";
import { Field, Textarea } from "../../design-system/field";
import { Panel, PanelBody, PanelIntro } from "../../design-system/panel";
import { QueryStates, WriteRefused } from "../../design-system/querystates";
import { Select } from "../../design-system/select";
import { type Toast, useToast } from "../../design-system/toast";
import { formatDateTime } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { useCan, useCanWrite } from "../../lib/capability";
import { unwrap } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";
import { ExampleNotes, withExample } from "./aiinstructions.examples";

type Saved = components["schemas"]["MyAiTaskInstruction"];

const MAIL_TASK = "mail_assessment";
const DRAFT_TASK = "draft_reply";
const REWRITE_TASK = "rewrite";
const MAX_LENGTH = 600;

/** Whose words the form edits: the member's own, or the workspace layer an admin sets. */
type Scope = "member" | "workspace";
const queryKey = (scope: Scope, task: string) => [
  scope === "member" ? "me" : "workspace",
  "ai-task-instructions",
  task,
];

// The kinds a member may count as business or not, in the order the assessment names them.
const KINDS: readonly { kind: string; label: MessageKey }[] = [
  { kind: "business", label: "aiInstructions.kind.business" },
  { kind: "schedule", label: "aiInstructions.kind.schedule" },
  { kind: "delivered", label: "aiInstructions.kind.delivered" },
  { kind: "assignment", label: "aiInstructions.kind.assignment" },
  { kind: "legal", label: "aiInstructions.kind.legal" },
  { kind: "finance", label: "aiInstructions.kind.finance" },
  { kind: "personnel", label: "aiInstructions.kind.personnel" },
  { kind: "personal", label: "aiInstructions.kind.personal" },
  { kind: "security", label: "aiInstructions.kind.security" },
  { kind: "notification", label: "aiInstructions.kind.notification" },
  { kind: "marketing", label: "aiInstructions.kind.marketing" },
  { kind: "cold", label: "aiInstructions.kind.cold" },
  { kind: "social", label: "aiInstructions.kind.social" },
  { kind: "other", label: "aiInstructions.kind.other" },
];

function useSave(toast: Toast, scope: Scope, task: string) {
  const t = useT();
  const client = useQueryClient();
  return useMutation({
    mutationFn: async (
      body: components["schemas"]["SaveMyAiTaskInstructionRequest"],
    ) =>
      unwrap(
        scope === "member"
          ? await api.PUT("/me/ai-task-instructions/{task}", {
              params: { path: { task } },
              body,
            })
          : await api.PUT("/ai/task-instructions/{task}", {
              params: { path: { task } },
              body,
            }),
      ),
    onSuccess: async (saved) => {
      toast.show(
        t(
          saved.instruction === "" &&
            saved.count_as_business.length +
              saved.count_as_not_business.length ===
              0
            ? task !== MAIL_TASK
              ? "aiInstructions.draftCleared"
              : "aiInstructions.cleared"
            : task !== MAIL_TASK
              ? "aiInstructions.draftSaved"
              : "aiInstructions.saved",
        ),
      );
      await client.invalidateQueries({ queryKey: queryKey(scope, task) });
    },
  });
}

function toggled(list: string[], kind: string, on: boolean): string[] {
  return on ? [...list, kind] : list.filter((k) => k !== kind);
}

function InstructionForm({
  saved,
  toast,
  scope,
  task,
  hintKey,
}: Readonly<{
  saved: Saved;
  toast: Toast;
  scope: Scope;
  task: string;
  hintKey: MessageKey;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const save = useSave(toast, scope, task);
  const withKinds = task === MAIL_TASK;
  const shared = scope === "workspace";
  const [text, setText] = useState(saved.instruction);
  const [business, setBusiness] = useState(saved.count_as_business);
  const [notBusiness, setNotBusiness] = useState(saved.count_as_not_business);
  return (
    <form className="form-stack" onSubmit={(e) => e.preventDefault()}>
      <Field
        label={t(
          shared
            ? "aiInstructions.workspaceTextLabel"
            : withKinds
              ? "aiInstructions.textLabel"
              : "aiInstructions.draftTextLabel",
        )}
        hint={t(hintKey)}
      >
        {(control) => (
          <Textarea
            {...control}
            value={text}
            maxLength={MAX_LENGTH}
            onChange={(e) => setText(e.target.value)}
          />
        )}
      </Field>
      {withKinds && (
        <>
          {!shared && (
            <ExampleNotes
              text={text}
              maxLength={MAX_LENGTH}
              onAdd={(example) =>
                setText((current) => withExample(current, example))
              }
            />
          )}
          <p>{t("aiInstructions.sender")}</p>
          <p>
            {t(
              shared
                ? "aiInstructions.workspaceChoices"
                : "aiInstructions.choices",
            )}
          </p>
          {KINDS.map(({ kind, label }) => (
            <Field key={kind} label={t(label)}>
              {(control) => (
                <Select
                  {...control}
                  value={
                    business.includes(kind)
                      ? "business"
                      : notBusiness.includes(kind)
                        ? "notBusiness"
                        : "decides"
                  }
                  options={[
                    { value: "decides", label: t("aiInstructions.decides") },
                    { value: "business", label: t("aiInstructions.business") },
                    {
                      value: "notBusiness",
                      label: t("aiInstructions.notBusiness"),
                    },
                  ]}
                  onChange={(choice) => {
                    setBusiness((list) =>
                      toggled(list, kind, choice === "business"),
                    );
                    setNotBusiness((list) =>
                      toggled(list, kind, choice === "notBusiness"),
                    );
                  }}
                />
              )}
            </Field>
          ))}
        </>
      )}
      <p>
        {saved.updated_at
          ? t("aiInstructions.changed", {
              when: formatDateTime(saved.updated_at, locale, zone),
            })
          : t("aiInstructions.neverChanged")}
      </p>
      <div className="form-actions">
        <Button
          pending={save.isPending}
          onClick={() =>
            save.mutate({
              instruction: text,
              count_as_business: business,
              count_as_not_business: notBusiness,
            })
          }
        >
          {t("aiInstructions.save")}
        </Button>
        <Button
          variant="ghost"
          pending={save.isPending}
          onClick={() =>
            save.mutate(
              { instruction: "" },
              {
                onSuccess: () => {
                  setText("");
                  setBusiness([]);
                  setNotBusiness([]);
                },
              },
            )
          }
        >
          {t(
            shared
              ? "aiInstructions.workspaceClear"
              : withKinds
                ? "aiInstructions.clear"
                : "aiInstructions.draftClear",
          )}
        </Button>
      </div>
      <WriteRefused
        titleKey={
          withKinds || shared
            ? "aiInstructions.failed"
            : "aiInstructions.draftFailed"
        }
        error={save.error}
      />
    </form>
  );
}

function InstructionCard({
  toast,
  scope = "member",
  task,
  titleKey,
  helpKey,
  hintKey,
}: Readonly<{
  toast: Toast;
  scope?: Scope;
  task: string;
  titleKey: MessageKey;
  helpKey: MessageKey;
  hintKey: MessageKey;
}>) {
  const t = useT();
  const query = useQuery({
    queryKey: queryKey(scope, task),
    queryFn: async () =>
      unwrap(
        scope === "member"
          ? await api.GET("/me/ai-task-instructions/{task}", {
              params: { path: { task } },
            })
          : await api.GET("/ai/task-instructions/{task}", {
              params: { path: { task } },
            }),
      ),
  });
  return (
    <Panel title={t(titleKey)}>
      <PanelBody>
        <PanelIntro>{t(helpKey)}</PanelIntro>
        <QueryStates query={query} pendingLabel={t(titleKey)}>
          {query.data?.configuration && (
            <InstructionForm
              key={`${query.data.configuration}${query.data.updated_at ?? ""}`}
              saved={query.data}
              toast={toast}
              scope={scope}
              task={task}
              hintKey={hintKey}
            />
          )}
        </QueryStates>
      </PanelBody>
    </Panel>
  );
}

/** Account page card: your own words added on top of the mail decision. They apply to your
 *  mailbox only and never change the answer format or a safety rule. */
export function AiInstructionsPanel({ toast }: Readonly<{ toast: Toast }>) {
  return (
    <InstructionCard
      toast={toast}
      task={MAIL_TASK}
      titleKey="aiInstructions.title"
      helpKey="aiInstructions.help"
      hintKey="aiInstructions.textHint"
    />
  );
}

/** Account page card: your own words added on top of the reply drafter. They apply to your
 *  drafts only and never change the answer format or a safety rule. */
export function AiDraftNotesPanel({ toast }: Readonly<{ toast: Toast }>) {
  return (
    <InstructionCard
      toast={toast}
      task={DRAFT_TASK}
      titleKey="aiInstructions.draftTitle"
      helpKey="aiInstructions.draftHelp"
      hintKey="aiInstructions.draftHint"
    />
  );
}

/** Account page card: your own words on how a rewrite is worded. They apply to your
 *  rewrites only and never add content. */
export function AiRewriteNotesPanel({ toast }: Readonly<{ toast: Toast }>) {
  return (
    <InstructionCard
      toast={toast}
      task={REWRITE_TASK}
      titleKey="aiInstructions.rewriteTitle"
      helpKey="aiInstructions.rewriteHelp"
      hintKey="aiInstructions.rewriteHint"
    />
  );
}

/** Settings > AI card for admins: the workspace's own words on the mail decision. They apply
 *  to every member's mailbox, before the member's own notes, and never change the answer
 *  format or a safety rule. */
export function AiWorkspaceInstructionsPanel() {
  const toast = useToast();
  // The card loads with the read grant and saves with the update grant, so it needs both.
  const canRead = useCan("ai_routing", "read");
  const canEdit = useCanWrite("ai_routing", "update");
  if (!canRead || !canEdit) return null;
  return (
    <InstructionCard
      toast={toast}
      scope="workspace"
      task={MAIL_TASK}
      titleKey="aiInstructions.workspaceTitle"
      helpKey="aiInstructions.workspaceHelp"
      hintKey="aiInstructions.workspaceHint"
    />
  );
}
