// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { afterEach, expect, it, vi } from "vitest";
import { postMultipart } from "./multipart";
import { problemStatus, refusedForGood } from "./problem";

afterEach(() => {
  vi.unstubAllGlobals();
});

it.each([
  { status: 413, refused: true },
  { status: 502, refused: false },
])(
  "fails an upload answered with an empty $status, and names that status",
  async ({ status, refused }) => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(null, { status })),
    );

    const failure: unknown = await postMultipart("/v1/attachments", {}).catch(
      (error: unknown) => error,
    );

    expect(problemStatus(failure)).toBe(status);
    expect(refusedForGood(failure)).toBe(refused);
  },
);
