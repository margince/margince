import type { MessageKey } from "../../../i18n/en";
import type { BuildStage } from "./conversation-types";

// The steps a build checklist shows. The server's evaluation stage has no row:
// it runs inside the extraction step, so that row stays current through it.
export const BUILD_STEPS = [
  "snapshot",
  "extract",
  "activate",
] as const satisfies readonly BuildStage[];

export type BuildStep = (typeof BUILD_STEPS)[number];

export const buildStepLabelKeys: Record<BuildStep, MessageKey> = {
  snapshot: "ob.conv.build.snapshot",
  extract: "ob.conv.build.extract",
  activate: "ob.conv.build.activate",
};

/** The index of the step a stage belongs to; -1 before any stage. */
export function reachedStep(stage: BuildStage | null): number {
  if (stage === null) {
    return -1;
  }
  return BUILD_STEPS.indexOf(stage === "evaluate" ? "extract" : stage);
}
