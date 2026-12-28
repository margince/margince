// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../../api/schema";
import { Badge } from "../../design-system/atoms";
import { DrawerHead } from "../../design-system/drawerbands";
import { Heading } from "../../design-system/heading";
import { Row } from "../../design-system/stack";
import { useT } from "../../i18n";
import { aiTaskLabel } from "../../lib/ai-task-label";
import { executionModeLabel } from "./ai-decision-labels";
import { TaskName } from "./ai-task-name";

/** The task sheet's head: the task's name, how it runs and whether it decides. */
export function TaskSheetHead({
  route,
  titleId,
}: Readonly<{
  route: components["schemas"]["AiFeatureRoute"];
  titleId: string;
}>) {
  const t = useT();
  const mode = executionModeLabel(route.execution_mode, t);
  const decides = route.decides === true;
  return (
    <DrawerHead>
      <Heading size="large" id={titleId} className="t-h2 modal-title">
        <TaskName
          name={aiTaskLabel(route.task, t, route.display_name)}
          task={route.task}
          mode={mode}
          summary={route.summary}
          inTitle
        />
      </Heading>
      <p className="t-caption">
        {[decides ? t("aiTaskSheet.decision") : null, mode]
          .filter(Boolean)
          .join(" · ")}
      </p>
      {decides ? (
        <Row>
          <Badge job="category">{t("aiTasks.decisionFirst")}</Badge>
        </Row>
      ) : null}
    </DrawerHead>
  );
}
