// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { Console } from "node:console";
import { PassThrough } from "node:stream";
import { describe, expect, it } from "vitest";
import { logPastTheRunner } from "./lateconsole";

describe("logPastTheRunner", () => {
  it("writes every level to the sink, named by its file and formatted", () => {
    const runner = new PassThrough();
    const target = new Console({ stdout: runner, stderr: runner });
    const written: string[] = [];
    logPastTheRunner(target, "src/App.test.tsx", (line) => written.push(line));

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
});
