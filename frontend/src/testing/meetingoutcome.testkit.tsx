// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render } from "@testing-library/react";
import type { ReactNode } from "react";
import { vi } from "vitest";
import type { components } from "../api/schema";
import { ToastProvider, ToastRegion } from "../design-system/toast";
import { LocaleProvider } from "../i18n";
import { OpenSourceProvider } from "../lib/opensource";
import { ViewerZoneProvider } from "../lib/viewerzone";
import { meFixture } from "./mefixture";

export const MEETING_ID = "01a05500-0000-7000-8000-0000000000b1";

export const CAPTURED_MEETING: components["schemas"]["Activity"] = {
  id: MEETING_ID,
  kind: "meeting",
  offers_email: false,
  is_done: false,
  writable: true,
  subject: "Discovery call with Turbinenbau",
  body: "Organizer: greta@turbinenbau.example\nAttendees: lars@gradion.com",
  // 21:00 in Bangkok and 09:00 in New York, noon in neither zone. A save that
  // wrote the zone's noon cannot pass for one that kept the start.
  occurred_at: "2026-01-15T14:00:00Z",
  occurred_precision: "instant",
  meeting_status: "booked",
  version: 3,
  source: "gcal",
  captured_by: "connector:gcal",
  created_at: "2026-08-31T08:00:00Z",
  updated_at: "2026-08-31T08:00:00Z",
};

// The dialog loads the meeting before saving, so the stub serves both reads and records writes.
export function stubWithMeetingRead(
  sent: unknown[],
  patchStatus = 200,
  meeting: Record<string, unknown> = CAPTURED_MEETING,
  preconditions: (string | null)[] = [],
) {
  const passthrough = globalThis.fetch;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request =
        input instanceof Request ? input : new Request(input, init);
      if (new URL(request.url).pathname.endsWith("/me"))
        return Response.json(
          meFixture({ allow: { activity: ["read", "update"] } }),
        );
      if (!/\/activities\/[^/]+$/.test(new URL(request.url).pathname)) {
        return passthrough(input, init);
      }
      if (request.method !== "PATCH") return Response.json(meeting);
      const body = await request.clone().text();
      if (body !== "") sent.push(JSON.parse(body));
      const precondition = request.headers.get("If-Match");
      preconditions.push(precondition);
      if (precondition !== String(meeting.version)) {
        return Response.json(
          { title: "Conflict", status: 409, code: "version_skew" },
          {
            status: 409,
            headers: { "content-type": "application/problem+json" },
          },
        );
      }
      if (patchStatus !== 200) {
        return Response.json(
          { title: "no" },
          {
            status: patchStatus,
            headers: { "content-type": "application/problem+json" },
          },
        );
      }
      return Response.json({ ...meeting, version: 4 });
    }),
  );
}

export function renderMeetingContent(
  children: ReactNode,
  zone = "Asia/Bangkok",
  client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  }),
  openSource?: (id: string) => void,
) {
  return render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ViewerZoneProvider zone={zone}>
          <ToastProvider>
            {openSource ? (
              <OpenSourceProvider openSource={openSource}>
                {children}
              </OpenSourceProvider>
            ) : (
              children
            )}
            <ToastRegion />
          </ToastProvider>
        </ViewerZoneProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
}
