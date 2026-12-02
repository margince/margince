// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { FileText } from "lucide-react";
import type { ActivityGate } from "../../components/activitygate";
import { LogActivityAction } from "../../components/logactivity.action";
import { Button } from "../../design-system/atoms";
import { VerbWord } from "../../design-system/iconaction";
import { useT } from "../../i18n";
import { useShortcut } from "../../lib/shortcuts";

export type LogDrawer = "log" | "task" | null;

/**
 * Log, and the one drawer it shares with the menu's Add task, opened on the
 * kind the verb asked for. The drawer stays mounted when Log is not
 * `offered`, because Add task opens it too.
 */
export function ProjectLogVerbs({
  projectId,
  offered,
  refusedReasonId,
  activity,
  drawer,
  onDrawer,
}: Readonly<{
  projectId: string;
  offered: boolean;
  refusedReasonId?: string;
  activity: ActivityGate;
  drawer: LogDrawer;
  onDrawer: (next: LogDrawer) => void;
}>) {
  const t = useT();
  const logKeys = useShortcut(
    "record.logActivity",
    () => onDrawer("log"),
    offered && !activity.pending && !refusedReasonId,
  );
  return (
    <>
      {offered && (
        <Button
          disabled={activity.pending}
          reasonId={refusedReasonId}
          title={t("log.title")}
          onClick={() => onDrawer("log")}
          aria-keyshortcuts={logKeys}
        >
          <FileText aria-hidden="true" />
          <VerbWord word={t("record.verb.log")} label={t("log.title")} />
        </Button>
      )}
      {drawer && (
        <LogActivityAction
          entityType="project"
          entityId={projectId}
          askedKind={drawer === "task" ? "task" : undefined}
          openOnMount
          onClose={() => onDrawer(null)}
        />
      )}
    </>
  );
}
