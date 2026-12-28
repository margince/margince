// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { useT } from "../../i18n";
import {
  useCanWrite,
  useWriteBlock,
  useWriteRefusal,
} from "../../lib/capability";
import { useMe } from "../../lib/session";
import { WRITE_BLOCK_REFUSAL } from "../../lib/writerefusal";
import { usePageReadOnly } from "./settingsnav";

/** Why the page offers no "New pipeline" or no "New stage", said once for both. */
export function useCreateRefusal(): string | undefined {
  const t = useT();
  const block = useWriteBlock("pipeline");
  // The page's own notice blames the role, so there only a seat adds its line.
  const toldByPage = usePageReadOnly("deals", "pipelines") && block !== "seat";
  const mayCreate = useCanWrite("pipeline", "create");
  const blocked = {
    license: t(WRITE_BLOCK_REFUSAL.license),
    seat: t(WRITE_BLOCK_REFUSAL.seat),
  };
  const noPipeline = useWriteRefusal("pipeline", "create", {
    ...blocked,
    grant: t("pipeline.createRefused"),
  });
  const noStage = useWriteRefusal("pipeline", "update", {
    ...blocked,
    grant: t(mayCreate ? "stage.createRefused" : WRITE_BLOCK_REFUSAL.role),
  });
  // A /me still loading denies every verb without refusing any of them.
  const answered = useMe().isSuccess;
  return answered && !toldByPage ? (noStage ?? noPipeline) : undefined;
}
