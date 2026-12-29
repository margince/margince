// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Badge } from "../design-system/atoms";
import { Hash } from "../design-system/icons";
import { StatusBadge } from "../design-system/statusbadge";
import { useT } from "../i18n";
import { labelFor } from "../lib/labelfor";
import { PHASE_LABEL, type ProjectPhase } from "./projectform";

/** Where the work on a project is. No phase asks for action, so none is coloured. */
export function PhaseBadge({ phase }: Readonly<{ phase: ProjectPhase }>) {
  const t = useT();
  return <StatusBadge kind="neutral" label={t(labelFor(PHASE_LABEL, phase))} />;
}

/** The handle people write in a subject line; hovering it says what it is for. */
export function ProjectKeyTag({
  projectKey,
}: Readonly<{ projectKey: string }>) {
  const t = useT();
  return (
    <Badge job="category" icon={Hash}>
      <span title={t("project.keyMinted", { key: projectKey })}>
        {projectKey}
      </span>
    </Badge>
  );
}
