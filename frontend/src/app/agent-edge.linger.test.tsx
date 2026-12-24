// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */

import { act, cleanup, render, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { AgentEdge } from "./agent-edge";
import type { EdgeLoopOptions } from "./agent-edge-loop";
import { setEdgeLightShown } from "./agent-edge-preference";
import { clearAgentEdge, publishAgentEdge } from "./agent-edge-signal";

// The GPU is the boundary: this loop records what it is told and goes dark only
// when a case says its fade is over.
const gpu = vi.hoisted(() => ({
  started: [] as {
    options: EdgeLoopOptions;
    lit: boolean[];
    registers: string[];
  }[],
}));
vi.mock("./agent-edge-loop", () => ({
  runEdgeLoop: (_: unknown, __: unknown, options: EdgeLoopOptions) => {
    const loop = {
      options,
      lit: [] as boolean[],
      registers: [] as string[],
    };
    gpu.started.push(loop);
    return {
      stop: () => undefined,
      setLit: (lit: boolean) => loop.lit.push(lit),
      setRegister: (register: string) => loop.registers.push(register),
    };
  },
}));

beforeEach(() => {
  gpu.started.length = 0;
  clearAgentEdge();
});
afterEach(() => {
  act(() => setEdgeLightShown(true));
  cleanup();
});

const reads = (reading: boolean, register: "agent" | "capture" = "agent") =>
  act(() => publishAgentEdge({ reading, register }));

async function runningLoop(container: HTMLElement) {
  await waitFor(() =>
    expect(container.querySelector(".agentedge-still")).toBeNull(),
  );
  const loop = gpu.started.at(-1);
  if (!loop) throw new Error("no loop was started");
  return loop;
}

it("fades out after work that was under way when the light was switched back on", async () => {
  const { container } = render(<AgentEdge />);
  reads(true);
  // Settled first: two imports of one mocked module at once hand back the real one.
  await runningLoop(container);
  act(() => setEdgeLightShown(false));
  act(() => setEdgeLightShown(true));
  const loop = await runningLoop(container);

  reads(false);
  expect(loop.lit.at(-1)).toBe(false);
  expect(container.querySelector("canvas")).not.toBeNull();

  act(() => loop.options.onDark?.());
  expect(container.querySelector("canvas")).toBeNull();
});

it("tells one loop of a new register and a second run, and never builds another", async () => {
  const { container } = render(<AgentEdge />);
  reads(true, "capture");
  const loop = await runningLoop(container);
  expect(loop.registers.at(-1)).toBe("capture");

  reads(true, "agent");
  expect(loop.registers.at(-1)).toBe("agent");
  reads(false);
  reads(true);
  expect(loop.lit.at(-1)).toBe(true);
  expect(gpu.started).toHaveLength(1);
});
