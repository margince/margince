/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// That a test DOM never goes idle.
//
// vitest.setup.ts replaces `requestIdleCallback` with a no-op so idle work, such
// as Home's preload, cannot still be importing chunks as a short file's worker
// tears down. It fails a CI shard only now and then, and never locally, so this
// is what fails if the setup stops arming it.

import { afterEach, expect, it, vi } from "vitest";

afterEach(() => {
  vi.useRealTimers();
});

it("never runs an idle callback, however far the clock advances", () => {
  // Faking requestIdleCallback too would replace the stub under test.
  vi.useFakeTimers({ toFake: ["setTimeout", "setInterval", "queueMicrotask"] });
  const idle = vi.fn();

  requestIdleCallback(idle);
  vi.advanceTimersByTime(60_000);
  vi.runAllTimers();

  expect(idle).not.toHaveBeenCalled();
});

it("accepts a cancel for a callback that was never scheduled", () => {
  expect(typeof cancelIdleCallback).toBe("function");
  expect(() => cancelIdleCallback(requestIdleCallback(() => {}))).not.toThrow();
});
