// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import { ConnectivityError } from "./connectivity";
import { ProblemError } from "./problem";
import { LIST_READ_RETRY, serverMayRecover } from "./readretry";

function problem(status: number, code?: string): ProblemError {
  return new ProblemError({ type: "about:blank", status, code, detail: "x" });
}

describe("a record list's read retry", () => {
  it("asks a failing server once more, then shows the failure", () => {
    const internal = problem(500, "internal");
    expect(LIST_READ_RETRY.retry(0, internal)).toBe(true);
    expect(LIST_READ_RETRY.retry(1, internal)).toBe(false);
  });

  it("leaves a timed-out query for the reader to retry", () => {
    const timeout = problem(503, "request_timed_out");
    expect(LIST_READ_RETRY.retry(0, timeout)).toBe(false);
  });

  it("shows a refusal at once", () => {
    for (const status of [400, 403, 404, 422, 429]) {
      expect(LIST_READ_RETRY.retry(0, problem(status)), String(status)).toBe(
        false,
      );
    }
  });

  it("shows a settled server answer at once", () => {
    expect(LIST_READ_RETRY.retry(0, problem(501, "not_implemented"))).toBe(
      false,
    );
    expect(LIST_READ_RETRY.retry(0, problem(502, "calendar_unavailable"))).toBe(
      false,
    );
  });

  it("leaves a request the network refused to the connectivity banner", () => {
    const refused = new ConnectivityError(
      "unreachable",
      new Request("http://localhost/v1/contacts"),
      new TypeError("Failed to fetch"),
      false,
    );
    expect(serverMayRecover(refused)).toBe(false);
    expect(LIST_READ_RETRY.retry(0, refused)).toBe(false);
  });

  it("waits a moment, not the global backoff, before it asks again", () => {
    expect(LIST_READ_RETRY.retryDelay).toBeLessThanOrEqual(500);
  });
});
