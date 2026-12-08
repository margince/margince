// The pull request job's report of an fe-uat run, read off a manifest.

import { describe, expect, it } from "vitest";
import { slowestStories, summaryOf } from "./lib/uat-summary.mjs";

describe("summaryOf", () => {
  const story = (id, fields) => ({ id, pass: true, errors: [], ...fields });
  const manifest = (fields) => ({
    pass: true,
    workers: 4,
    fanOut: {
      "frontend/src/a.tsx": ["frontend/src/a.stories.tsx"],
      "frontend/src/b.tsx": [
        "frontend/src/a.stories.tsx",
        "frontend/src/b.stories.tsx",
      ],
    },
    seconds: { build: 61.04, capture: 12.5 },
    missing: [],
    unresolved: [],
    ...fields,
  });

  it("counts each reached story file once and only the stories that have a play", () => {
    const report = summaryOf(
      manifest({
        stories: [
          story("a--one", { hasPlay: true, ms: 900 }),
          story("a--two", { hasPlay: false, ms: 400 }),
          story("b--one", { hasPlay: true, ms: 700 }),
        ],
      }),
    );
    expect(report).toContain("### Story plays: pass");
    expect(report).toContain(
      "2 changed file(s) reach 2 story file(s) and 3 stories: 3 captured, 0 threw before a capture, 2 have a play.",
    );
    expect(report).toContain("Build 61.0 s, render 12.5 s on 4 worker(s).");
    expect(report).not.toContain("**Failed**");
  });

  it("counts a thrown capture apart, and never a missing component, on a failing run", () => {
    const report = summaryOf(
      manifest({
        pass: false,
        missing: [{ component: "frontend/src/d.tsx" }],
        stories: [
          story("a--one", {
            hasPlay: true,
            pass: false,
            errors: [
              "play() threw Error: no\n    at play (story.js:1:2)",
              "a second error",
            ],
          }),
          {
            id: "b--one",
            pass: false,
            png: null,
            errors: ["capture threw: gone"],
          },
        ],
      }),
    );
    expect(report).toContain("### Story plays: fail");
    expect(report).toContain(
      "2 changed file(s) reach 2 story file(s) and 2 stories: 1 captured, 1 threw before a capture, 1 have a play.",
    );
    expect(report).toContain("- `a--one`: play() threw Error: no");
    expect(report).not.toContain("a second error");
    expect(report).not.toContain("story.js");
    expect(report).toContain("- `b--one`: capture threw: gone");
  });

  it("lists what the build dropped, what rendered nothing and the components no story renders", () => {
    const report = summaryOf(
      manifest({
        pass: false,
        stories: [],
        unresolved: ["./src/c.stories.tsx"],
        unrendered: ["frontend/src/b.stories.tsx"],
        missing: [{ component: "frontend/src/d.tsx" }],
      }),
    );
    expect(report).toContain("- `./src/c.stories.tsx`");
    expect(report).toContain(
      "**Story files the diff reached that rendered no story**\n\n- `frontend/src/b.stories.tsx`",
    );
    expect(report).toContain("- `frontend/src/d.tsx`");
  });

  it("calls a run that reached no story skipped, and says why when configuration was held", () => {
    const held = summaryOf(manifest({ stories: [], heldToDiff: true }));
    expect(held).toContain("### Story plays: skipped, no story reached");
    expect(held).toContain("the daily every-story job renders the rest");
    expect(summaryOf(manifest({ stories: [] }))).not.toContain("daily");
  });

  it("reads a manifest cut short as a failure that rendered nothing", () => {
    const report = summaryOf({ pass: false });
    expect(report).toContain("### Story plays: fail");
    expect(report).toContain(
      "0 changed file(s) reach 0 story file(s) and 0 stories: 0 captured, 0 threw before a capture, 0 have a play.",
    );
  });
});

describe("summaryOf, a diff too wide", () => {
  const wide = { stories: [], skipped: { stories: 1500, limit: 1200 } };

  it("names the count and the limit, and claims no pass", () => {
    const report = summaryOf({ pass: true, ...wide });
    expect(report).toContain("### Story plays: skipped, diff too wide");
    expect(report).toContain("1500 stories, above the limit of 1200");
    expect(report).not.toContain("pass");
  });

  it("opens with the reached count and no capture count", () => {
    const report = summaryOf({
      pass: true,
      ...wide,
      fanOut: { "frontend/src/a.tsx": ["frontend/src/a.stories.tsx"] },
    });
    expect(report).toContain(
      "1 changed file(s) reach 1 story file(s) and 1500 stories: skipped, none captured.",
    );
    expect(report).not.toContain("0 captured");
  });

  it("still fails on a story file the build did not register", () => {
    const report = summaryOf({
      pass: false,
      ...wide,
      unresolved: ["frontend/src/a.stories.tsx"],
    });
    expect(report).toContain("### Story plays: fail");
    expect(report).toContain("`frontend/src/a.stories.tsx`");
    expect(report).toContain("1500 stories, above the limit of 1200");
  });
});

describe("slowestStories", () => {
  it("takes the slowest five, ties by id, and skips a capture with no time", () => {
    const stories = [
      { id: "f", ms: 100 },
      { id: "b", ms: 600 },
      { id: "a", ms: 600 },
      { id: "c", ms: 500 },
      { id: "d", ms: 400 },
      { id: "e", ms: 300 },
      { id: "thrown" },
    ];
    expect(slowestStories(stories).map((s) => s.id)).toEqual([
      "a",
      "b",
      "c",
      "d",
      "e",
    ]);
  });
});
