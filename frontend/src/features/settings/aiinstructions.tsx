// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { Button } from "../../design-system/button";
import { Checkbox, Field, Textarea } from "../../design-system/field";
import { Panel, PanelBody, PanelIntro } from "../../design-system/panel";
import { QueryStates, WriteRefused } from "../../design-system/querystates";
import type { Toast } from "../../design-system/toast";
import { formatDateTime } from "../../format/format";
import { useLocale, useT } from "../../i18n";
import type { MessageKey } from "../../i18n/en";
import { unwrap } from "../../lib/problem";
import { useViewerZone } from "../../lib/viewerzone";

type Saved = components["schemas"]["MyAiTaskInstruction"];

const TASK = "mail_assessment";
const QUERY_KEY = ["me", "ai-task-instructions", TASK];
const MAX_LENGTH = 600;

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

function useSave(toast: Toast) {
  const t = useT();
  const client = useQueryClient();
  return useMutation({
    mutationFn: async (
      body: components["schemas"]["SaveMyAiTaskInstructionRequest"],
    ) =>
      unwrap(
        await api.PUT("/me/ai-task-instructions/{task}", {
          params: { path: { task: TASK } },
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
            ? "aiInstructions.cleared"
            : "aiInstructions.saved",
        ),
      );
      await client.invalidateQueries({ queryKey: QUERY_KEY });
    },
  });
}

function toggled(list: string[], kind: string, on: boolean): string[] {
  return on ? [...list, kind] : list.filter((k) => k !== kind);
}

function KindList({
  legend,
  chosen,
  blocked,
  onChange,
}: Readonly<{
  legend: MessageKey;
  chosen: string[];
  blocked: string[];
  onChange: (kind: string, on: boolean) => void;
}>) {
  const t = useT();
  return (
    <fieldset className="form-stack">
      <legend>{t(legend)}</legend>
      {KINDS.map(({ kind, label }) => (
        <Checkbox
          key={kind}
          label={t(label)}
          checked={chosen.includes(kind)}
          disabled={blocked.includes(kind)}
          onChange={(e) => onChange(kind, e.target.checked)}
        />
      ))}
    </fieldset>
  );
}

function InstructionForm({
  saved,
  toast,
}: Readonly<{ saved: Saved; toast: Toast }>) {
  const t = useT();
  const { locale } = useLocale();
  const zone = useViewerZone();
  const save = useSave(toast);
  const [text, setText] = useState(saved.instruction);
  const [business, setBusiness] = useState(saved.count_as_business);
  const [notBusiness, setNotBusiness] = useState(saved.count_as_not_business);
  useEffect(() => {
    setText(saved.instruction);
    setBusiness(saved.count_as_business);
    setNotBusiness(saved.count_as_not_business);
  }, [saved]);
  const empty =
    text.trim() === "" && business.length + notBusiness.length === 0;
  return (
    <div className="form-stack">
      <Field
        label={t("aiInstructions.textLabel")}
        hint={t("aiInstructions.textHint")}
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
      <KindList
        legend="aiInstructions.businessLegend"
        chosen={business}
        blocked={notBusiness}
        onChange={(kind, on) => setBusiness((list) => toggled(list, kind, on))}
      />
      <KindList
        legend="aiInstructions.notBusinessLegend"
        chosen={notBusiness}
        blocked={business}
        onChange={(kind, on) =>
          setNotBusiness((list) => toggled(list, kind, on))
        }
      />
      <p>
        {t("aiInstructions.configuration", {
          configuration: saved.configuration,
        })}
      </p>
      <p>
        {saved.updated_at
          ? t("aiInstructions.changed", {
              when: formatDateTime(saved.updated_at, locale, zone),
            })
          : t("aiInstructions.neverChanged")}
      </p>
      <div className="button-row">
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
          disabled={saved.configuration === "core" && empty}
          pending={save.isPending}
          onClick={() => save.mutate({ instruction: "" })}
        >
          {t("aiInstructions.clear")}
        </Button>
      </div>
      <WriteRefused titleKey="aiInstructions.failed" error={save.error} />
    </div>
  );
}

/** Account page card: your own words added on top of the mail decision. They apply to your
 *  mailbox only and never change the answer format or a safety rule. */
export function AiInstructionsPanel({ toast }: Readonly<{ toast: Toast }>) {
  const t = useT();
  const query = useQuery({
    queryKey: QUERY_KEY,
    queryFn: async () =>
      unwrap(
        await api.GET("/me/ai-task-instructions/{task}", {
          params: { path: { task: TASK } },
        }),
      ),
  });
  return (
    <Panel title={t("aiInstructions.title")}>
      <PanelBody>
        <PanelIntro>{t("aiInstructions.help")}</PanelIntro>
        <QueryStates query={query} pendingLabel={t("aiInstructions.title")}>
          {query.data?.configuration && (
            <InstructionForm saved={query.data} toast={toast} />
          )}
        </QueryStates>
      </PanelBody>
    </Panel>
  );
}
