// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { vi } from "vitest";
import { meFixture } from "../../testing/mefixture";
import type { DataSubjectRequest } from "./privacy.requests";

// The requests and the API stub the subject-request tests share.

export const NAMED: DataSubjectRequest = {
  id: "d1",
  kind: "erasure",
  subject_ref: "3fa85f64-5717-4562-b3fc-2c963f66afa6",
  subject_label: "Lena Hoffmann",
  subject_kind: "contact",
  status: "in_progress",
  due_at: "2026-08-01T00:00:00Z",
  due_overridden: false,
  dispute_open: false,
  subject_erased: false,
  resolution_removed: false,
  created_at: "2026-07-01T00:00:00Z",
  updated_at: "2026-07-02T09:00:00.123456Z",
};

// A newer copy of a request, after a colleague's save.
export const LATER = "2026-07-02T09:05:00.654321Z";

export const HIDDEN: DataSubjectRequest = {
  ...NAMED,
  id: "d2",
  subject_ref: "9c1e8a10-0000-4000-8000-00000000c0de",
  subject_label: null,
  subject_kind: null,
  status: "open",
};

export const EXTERNAL: DataSubjectRequest = {
  ...NAMED,
  id: "d3",
  kind: "rectify",
  subject_ref: "partner-ref-0042@acme.test",
  subject_label: null,
  subject_kind: null,
  status: "rejected",
};

export function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

export type Patched = { path: string; body: unknown };

// readAnswer is the stub's reply to anything but a PATCH.
function readAnswer(
  url: URL,
  method: string,
  create?: () => Response,
): Response {
  const path = url.pathname;
  if (path.endsWith("/users")) {
    return json({
      data: [
        {
          id: "u-1",
          email: "anna@acme.test",
          display_name: "Anna Weber",
          status: "active",
          is_agent: false,
        },
      ],
      page: { next_cursor: null, has_more: false },
    });
  }
  if (path.endsWith("/me")) {
    return json(
      meFixture({
        roles: ["admin"],
        allow: {
          privacy_request: ["read", "update"],
          contact: ["read", "update"],
          lead: ["read"],
        },
      }),
    );
  }
  if (path.endsWith("/data-subject-requests/deadline")) {
    return json({ due_at: "2026-10-30T12:00:00Z", rule: "gdpr" });
  }
  if (path.endsWith("/data-subject-requests")) {
    if (method === "POST" && create) return create();
    return json({
      data: [NAMED, HIDDEN, EXTERNAL],
      page: { next_cursor: null, has_more: false },
    });
  }
  return json({ data: [], page: { next_cursor: null, has_more: false } });
}

export function stub(
  create?: () => Response,
  patched: Patched[] = [],
  answer: () => Response | Promise<Response> = () => json(NAMED),
) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request = input instanceof Request ? input : null;
      const url = new URL(
        request ? request.url : String(input),
        "http://localhost",
      );
      const method = request?.method ?? init?.method ?? "GET";
      if (method !== "PATCH") return readAnswer(url, method, create);
      const body: unknown = request
        ? await request.json()
        : JSON.parse(String(init?.body));
      patched.push({ path: url.pathname, body });
      return answer();
    }),
  );
}
