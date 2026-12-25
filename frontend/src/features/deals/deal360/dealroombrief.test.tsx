/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { RoomBrief } from "./dealroombrief";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const none = () => jsonResponse({ data: [], page: { next_cursor: null } });

function show(brief: () => Response | Promise<Response>) {
  installFetchStub({
    "GET /me": meRoute({ deal_room: ["read"] }),
    "GET /deal-rooms/room-1/participants": none,
    "GET /deal-rooms/room-1/documents": none,
    "GET /deal-rooms/room-1/threads": none,
    "GET /deal-rooms/room-1/brief": brief,
  });
  render(
    <StoryProviders>
      <RoomBrief roomId="room-1" dealId="deal-1" />
    </StoryProviders>,
  );
}

const violetHead = async () =>
  (await screen.findByText(en["roomtab.brief.title"])).closest(".panel-ai") !==
  null;

it("claims no model in its head while the brief is on its way", async () => {
  show(() => new Promise<Response>(() => undefined));
  expect(await violetHead()).toBe(false);
});

it.each(["model", "deterministic"] as const)(
  "turns violet and arrives as AI only for a model, given a %s brief",
  async (writer) => {
    const words = `Dana waits for your answer, ${writer}.`;
    show(() =>
      jsonResponse({
        room_id: "room-1",
        generated_at: "2026-08-24T14:02:00Z",
        generated_by: writer,
        sentences: [{ text: words, nature: "fact", evidence: [] }],
      }),
    );
    const said = await screen.findByText(words);
    expect(said.closest("[data-voice]")).not.toBeNull();
    expect(await violetHead()).toBe(writer === "model");
    expect(said.closest("[data-ai-reveal]") !== null).toBe(writer === "model");
    // One mark: the model's chip, or the foot that names the rule.
    expect(document.querySelectorAll(".badge")).toHaveLength(1);
    expect(document.querySelector(".voice-name") !== null).toBe(
      writer === "model",
    );
  },
);
