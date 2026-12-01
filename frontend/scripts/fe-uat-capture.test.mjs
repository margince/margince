// How one story's capture is judged, through the capture itself. The browser
// is the boundary: the fake page runs each evaluated function against the
// Storybook globals a test sets, and fires the console lines it holds.

import {
  PLAY_FUNCTION_THREW_EXCEPTION,
  STORY_RENDERED,
} from "storybook/internal/core-events";
import { afterEach, describe, expect, it } from "vitest";
import { captureStory } from "./lib/uat-capture.mjs";
import { EXPECTED_ERROR_TAG } from "./lib/uat-page.mjs";

function fakePage(consoleErrors) {
  const handlers = new Map();
  return {
    removeAllListeners: (event) => handlers.delete(event),
    on: (event, handler) => handlers.set(event, handler),
    setViewportSize: async () => {},
    goto: async () => {
      for (const text of consoleErrors) {
        handlers.get("console")({ type: () => "error", text: () => text });
      }
    },
    waitForFunction: async (fn, arg) => {
      if (!fn(arg)) throw new Error("Storybook reported nothing");
    },
    evaluate: async (fn, arg) => fn(arg),
    waitForSelector: async () => {},
    waitForTimeout: async () => {},
    screenshot: async () => {},
    getAttribute: async () => "light",
  };
}

function storybookReports(events, playFunction) {
  globalThis.__STORYBOOK_ADDONS_CHANNEL__ = { last: (event) => events[event] };
  globalThis.__STORYBOOK_PREVIEW__ = {
    currentRender: { phase: "completed", story: { playFunction } },
  };
}

afterEach(() => {
  delete globalThis.__STORYBOOK_ADDONS_CHANNEL__;
  delete globalThis.__STORYBOOK_PREVIEW__;
});

const capture = (tags, consoleErrors) =>
  captureStory(fakePage(consoleErrors), {
    port: 0,
    story: { id: "x--one", tags },
    outDir: "/out",
    theme: "light",
    repoRoot: "/",
  });

const play = async () => {};

describe("captureStory", () => {
  it("fails a story tagged to expect console errors when its play threw", async () => {
    storybookReports(
      {
        [PLAY_FUNCTION_THREW_EXCEPTION]: [
          { name: "Error", message: "planted" },
        ],
      },
      play,
    );
    const result = await capture(
      [EXPECTED_ERROR_TAG],
      ["caught by a boundary"],
    );
    expect(result.pass).toBe(false);
    expect(result.errors).toContain("play() threw Error: planted");
    expect(result.errors).not.toContain("caught by a boundary");
    expect(result.hasPlay).toBe(true);
  });

  it("lets the tag excuse a console error when the play passed", async () => {
    storybookReports({ [STORY_RENDERED]: [] }, play);
    const result = await capture(
      [EXPECTED_ERROR_TAG],
      ["caught by a boundary"],
    );
    expect(result).toMatchObject({ pass: true, errors: [], hasPlay: true });
  });

  it("fails a console error in an untagged story, and reads a story with no play", async () => {
    storybookReports({ [STORY_RENDERED]: [] }, undefined);
    const result = await capture([], ["boom"]);
    expect(result).toMatchObject({ pass: false, hasPlay: false });
    expect(result.errors).toContain("boom");
  });
});
