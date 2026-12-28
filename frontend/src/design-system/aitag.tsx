// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useContext } from "react";
import { useT } from "../i18n";
import { Badge } from "./atoms";
import { OnPaper } from "./voiceend";

/**
 * "AI" on a panel or a text the connected AI worked on. Leave it out where a
 * `Voice` with its chip opens the same panel, and where the served writer
 * (`generated_by`) is not the model. On a `VoicePaper` it is a plain label, as
 * print has no indigo.
 */
export function AiTag() {
  const t = useT();
  const paper = useContext(OnPaper);
  if (paper) return <Badge job="category">{t("aiBadge.assisted")}</Badge>;
  return (
    <Badge job="category" tone="ai" detail={t("aiBadge.assisted")}>
      {t("aiBadge.ai")}
    </Badge>
  );
}
