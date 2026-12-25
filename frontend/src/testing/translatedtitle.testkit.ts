// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { QueryClient } from "@tanstack/react-query";
import { vi } from "vitest";
import type { components } from "../api/schema";
import { meFixture } from "./mefixture";

type WorklistItem = components["schemas"]["WorklistItem"];

/** A task whose title a model wrote in German, filed on a deal. */
export const germanTask: WorklistItem = {
  id: "task-1",
  title: "Den Vertrag prüfen",
  source: "task",
  category: "tasks",
  level: 2,
  consequence: "task_slips",
  occurred_precision: "instant",
  because: [{ kind: "unassigned" }],
  actions: [],
  subject: { type: "deal", id: "deal-1", label: "Example Deal" },
  system_display: {
    locale: "en",
    source_version: 7,
    generated_parts: ["subject"],
    subject_by_system: true,
  },
};

/** Serves that title as "Review the contract" to an English reader who sees it. */
export function serveTranslatedTitle(client: QueryClient) {
  client.setQueryData(["me"], {
    ...meFixture(),
    reader_rendering_available: true,
  });
  vi.stubGlobal(
    "IntersectionObserver",
    class {
      constructor(
        private callback: (entries: Array<{ isIntersecting: boolean }>) => void,
      ) {}
      observe() {
        this.callback([{ isIntersecting: true }]);
      }
      disconnect() {}
    },
  );
  vi.stubGlobal(
    "fetch",
    vi.fn(
      async () =>
        new Response(
          JSON.stringify({
            activity_id: "task-1",
            source_version: 7,
            part: "subject",
            target_language: "en",
            subject: "Review the contract",
            unchanged: false,
            generated_at: "2026-11-09T00:00:00Z",
          }),
          { status: 200, headers: { "content-type": "application/json" } },
        ),
    ),
  );
}
