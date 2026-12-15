// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { format } from "node:util";

const LEVELS = ["debug", "error", "info", "log", "trace", "warn"] as const;

/** Where a late line goes: the caller's stderr, held before the file ends. */
export interface LateLineSink {
  write(line: string): unknown;
}

/**
 * Sends what `target` logs from now on to `sink`, each line named by `file`.
 * A file's tests are over by then, so the runner has no case to show it under.
 * A line still on its way to the runner when the worker closes fails the whole
 * shard. The sink is an object, not a lookup: by the time a late line arrives
 * the vm pool has removed the file's globals, `process` among them.
 */
export function logPastTheRunner(
  target: Console,
  file: string,
  sink: LateLineSink,
): void {
  for (const level of LEVELS) {
    target[level] = (...args: unknown[]) => {
      sink.write(
        `${file} logged after its last test (console.${level}): ${format(...args)}\n`,
      );
    };
  }
}
