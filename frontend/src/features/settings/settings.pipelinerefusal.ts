// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useT } from "../../i18n";
import { useCanWrite, useWriteBlock } from "../../lib/capability";
import { useActionRefusal } from "../../lib/writerefusal";
import { usePageReadOnly } from "./settingsnav";

/** Why the page offers no "New pipeline" or no "New stage", said once for both. */
export function useCreateRefusal(): string | undefined {
  const t = useT();
  const block = useWriteBlock("pipeline");
  // The page's own notice blames the role, so there only a seat adds its line.
  const toldByPage = usePageReadOnly("deals", "pipelines") && block !== "seat";
  const mayCreate = useCanWrite("pipeline", "create");
  const noPipeline = useActionRefusal({ object: "pipeline", action: "create" });
  const noStage = useActionRefusal({ object: "pipeline", action: "update" });
  if (toldByPage) {
    return undefined;
  }
  if (block === "role") {
    return t(mayCreate ? "stage.createRefused" : "pipeline.createAllRefused");
  }
  return noStage ?? (noPipeline && t("pipeline.createRefused"));
}
