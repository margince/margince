// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { UseMutationResult } from "@tanstack/react-query";
import type { components } from "../api/schema";

export type TaskPatch = {
  id: string;
  // The version the press was decided against. Every verb on a task goes
  // through this one mutation, so pinning it here pins all four at once.
  // Unpinned, two contacts could each complete one task and be told it worked.
  version: number | undefined;
  body: {
    is_done?: boolean;
    due_at?: string;
    remind_at?: string | null;
    remind_intent?: components["schemas"]["IntentTime"];
  };
};

/** The task write a surface hands to the windows and controls that press it. */
export type TaskUpdate = UseMutationResult<
  number | undefined,
  Error,
  TaskPatch,
  (() => void) | undefined
>;
