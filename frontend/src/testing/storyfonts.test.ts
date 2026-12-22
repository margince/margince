/** @vitest-environment jsdom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { composeStory } from "@storybook/react-vite";
import { createElement } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import preview from "../../.storybook/preview";
import { stubFontSet } from "../design-system/fontsloaded-testing";
import { FONT_WAIT_MS, loadStoryFonts } from "./storyfonts";

class FaceStandIn {
  readonly #settled = Promise.withResolvers<void>();
  readonly weight = "400";
  status = "unloaded";

  constructor(readonly family: string) {}

  load() {
    if (this.status === "unloaded") this.status = "loading";
    return this.#settled.promise;
  }

  land() {
    this.status = "loaded";
    this.#settled.resolve();
  }

  fail() {
    this.status = "error";
    this.#settled.reject(new Error("no such file"));
  }
}

function stubFaces(...families: string[]) {
  const faces = families.map((family) => new FaceStandIn(family));
  stubFontSet(faces);
  return faces;
}

const reported = vi.fn();

beforeEach(() => {
  vi.useFakeTimers();
  vi.spyOn(console, "error").mockImplementation(reported);
});

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
  reported.mockReset();
});

it("holds a story under the shared preview until every face has landed", async () => {
  const faces = stubFaces("Geist", "Outfit");
  const Story = composeStory(
    { render: () => createElement("div") },
    {},
    preview,
  );
  const loaded = vi.fn();
  const loading = Story.load().then(loaded);

  await vi.advanceTimersByTimeAsync(FONT_WAIT_MS / 2);
  expect(faces.map((face) => face.status)).toEqual(["loading", "loading"]);
  expect(loaded).not.toHaveBeenCalled();

  for (const face of faces) face.land();
  await loading;
  expect(loaded).toHaveBeenCalledOnce();
  expect(reported).not.toHaveBeenCalled();
});

it("names a face that fails and lets the story render", async () => {
  const [geist, outfit] = stubFaces("Geist", "Outfit");
  const loading = loadStoryFonts();
  geist?.land();
  outfit?.fail();
  await loading;

  expect(reported).toHaveBeenCalledExactlyOnceWith(
    "the story renders with a fallback font; not loaded: Outfit 400",
  );
});

it("names a face that never answers and lets the story render", async () => {
  stubFaces("Geist");
  const loading = loadStoryFonts();
  await vi.advanceTimersByTimeAsync(FONT_WAIT_MS);
  await loading;

  expect(reported).toHaveBeenCalledExactlyOnceWith(
    "the story renders with a fallback font; not loaded: Geist 400",
  );
});
