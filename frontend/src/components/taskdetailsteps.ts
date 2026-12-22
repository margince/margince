// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { components } from "../api/schema";
import { type Steps, useTaskNextSteps } from "./tasknextsteps";

type Activity = components["schemas"]["Activity"];

/** How a host lets a task's contact be reached from its detail. */
export type TaskContactMode = "menu" | "none";

/**
 * The steps a task's detail offers, as its host allows the contact to be
 * reached. An internal check offers none; a promise keeps its ways in More.
 */
export function useTaskDetailSteps(
  task: Activity,
  contactMode: TaskContactMode | undefined,
): Steps {
  return useTaskNextSteps(
    contactMode === "none" ? undefined : task,
    false,
    true,
    contactMode === "menu",
  );
}
