// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useT } from "../i18n";
import { Badge } from "./atoms";

/**
 * "AI" on a panel or a text the connected AI worked on. Leave it out where a
 * `Voice` with its chip opens the same panel, and where the served writer
 * (`generated_by`) is not the model.
 */
export function AiTag() {
  const t = useT();
  return (
    <Badge job="category" tone="ai" detail={t("co.assistant.aiTag")}>
      {t("aiBadge.ai")}
    </Badge>
  );
}
