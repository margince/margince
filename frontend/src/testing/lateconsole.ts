// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { format } from "node:util";

const LEVELS = ["debug", "error", "info", "log", "trace", "warn"] as const;

/**
 * Sends what `target` logs from now on to `write`, each line named by `file`.
 * A file's tests are over by then, so the runner has no case to show it under,
 * and a line still on its way to the runner when the worker closes fails the
 * whole shard.
 */
export function logPastTheRunner(
  target: Console,
  file: string,
  write: (line: string) => void,
): void {
  for (const level of LEVELS) {
    target[level] = (...args: unknown[]) => {
      write(
        `${file} logged after its last test (console.${level}): ${format(...args)}\n`,
      );
    };
  }
}
