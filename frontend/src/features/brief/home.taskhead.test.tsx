/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen } from "@testing-library/react";
import { afterEach, beforeAll, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { wholeEnd } from "../../design-system/voiceend";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { meFixture } from "../../testing/mefixture";
import { HomeTaskPane, loadTaskPanes } from "./home.focus";

type WorklistItem = components["schemas"]["WorklistItem"];

beforeAll(async () => {
  await loadTaskPanes();
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const task = (over: Partial<WorklistItem>): WorklistItem => ({
  id: "t1",
  source: "task",
  category: "tasks",
  level: 2,
  consequence: "task_slips",
  occurred_precision: "instant",
  because: [],
  actions: ["complete"],
  title: "Send the offer",
  ...over,
});

it.each([
  {
    about: "a deal",
    item: task({
      subject: { type: "deal", id: "d1", label: "Phase 2" },
      deal_company: { id: "co1", name: "Arvato" },
    }),
    records: "ArvatoPhase 2",
    links: [{ entity_type: "deal", entity_id: "d1" }],
  },
  {
    about: "a contact the row names beside an unnamed record",
    item: task({
      subject: { type: "deal", id: "d1" },
      contact: {
        id: "c1",
        label: "Ana Kessler",
        employer: { company_id: "co1", company_name: "Arvato" },
      },
    }),
    records: "ArvatoAna Kessler",
    links: [
      { entity_type: "deal", entity_id: "d1" },
      { entity_type: "contact", entity_id: "c1" },
    ],
  },
])(
  "heads a task about $about with its words, under its records, before and after it loads",
  async ({ item, records, links }) => {
    let answer = (_: Response) => {};
    const read = new Promise<Response>((resolve) => {
      answer = resolve;
    });
    stubApi({
      "GET /me": () =>
        jsonResponse(meFixture({ allow: { activity: ["read"] } })),
      "GET /activities/t1": () => read,
      "GET /contacts/c1": () => jsonResponse({}, 404),
    });
    render(
      <HomeTaskPane
        activityId="t1"
        entry={{ kind: "other", key: "task:t1", item }}
      />,
    );
    const drawn = () => [
      screen.getByRole("heading", { level: 2 }).textContent,
      document.querySelector(".work-detail-above")?.textContent,
    ];
    const words = wholeEnd("Send the offer");
    const title = await screen.findByRole("heading", { level: 2, name: words });
    expect(drawn()).toEqual([words, records]);
    title.focus();

    answer(
      jsonResponse({
        id: "t1",
        kind: "task",
        subject: "Send the offer",
        task_type: "do",
        version: 1,
        occurred_at: "2026-09-06T13:42:00Z",
        is_done: false,
        links: links.map((link, at) => ({
          id: `l${at}`,
          activity_id: "t1",
          ...link,
        })),
      }),
    );
    await vi.waitFor(() =>
      expect(document.querySelector(".work-detail-facts")).not.toBeNull(),
    );
    expect(drawn()).toEqual([words, records]);
    // The heading takes the focus when the row opens, and keeps it.
    expect(document.activeElement).toBe(title);
  },
);
