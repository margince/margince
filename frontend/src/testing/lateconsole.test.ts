// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Console } from "node:console";
import { PassThrough } from "node:stream";
import { afterEach, describe, expect, it, vi } from "vitest";
import { logPastTheRunner } from "./lateconsole";

function lateConsole() {
  const runner = new PassThrough();
  const target = new Console({ stdout: runner, stderr: runner });
  const written: string[] = [];
  logPastTheRunner(target, "src/App.test.tsx", {
    write: (line) => written.push(line),
  });
  return { runner, target, written };
}

describe("logPastTheRunner", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("writes every level to the sink, named by its file and formatted", () => {
    const { runner, target, written } = lateConsole();

    target.error("the screen's code could not be loaded: %s", "brief");
    target.warn({ code: "service_unavailable" });
    target.log("done");

    expect(written).toEqual([
      "src/App.test.tsx logged after its last test (console.error): the screen's code could not be loaded: brief\n",
      "src/App.test.tsx logged after its last test (console.warn): { code: 'service_unavailable' }\n",
      "src/App.test.tsx logged after its last test (console.log): done\n",
    ]);
    expect(runner.read()).toBeNull();
  });

  // The vm pool tears a file's globals down before its late lines arrive.
  it("still writes once the file's process global is gone", () => {
    const { target, written } = lateConsole();
    vi.stubGlobal("process", undefined);

    target.error("late line");

    vi.unstubAllGlobals();
    expect(written).toEqual([
      "src/App.test.tsx logged after its last test (console.error): late line\n",
    ]);
  });
});
