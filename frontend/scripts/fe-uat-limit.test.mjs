// The story count above which a diff run skips its plays.

import { describe, expect, it } from "vitest";
import { skipFor, storyLimit } from "./lib/uat-limit.mjs";
import { uatVerdict } from "./lib/uat-scope.mjs";

describe("storyLimit", () => {
  it("is no limit when the variable is unset or empty", () => {
    expect(storyLimit(undefined)).toBeNull();
    expect(storyLimit("")).toBeNull();
  });

  it("reads a positive integer", () => {
    expect(storyLimit("1200")).toBe(1200);
  });

  it.each(["0", "-5", "12.5", "many", " 7", "9".repeat(400), "9007199254740993"])("refuses %j", (value) => {
    expect(() => storyLimit(value)).toThrow(/FE_UAT_MAX_STORIES/);
  });
});

describe("skipFor", () => {
  it("skips a diff run that reaches more stories than the limit, naming both", () => {
    expect(skipFor({ scope: "diff", stories: 1201, limit: 1200 })).toEqual({
      stories: 1201,
      limit: 1200,
    });
  });

  it("renders a diff run exactly at the limit", () => {
    expect(skipFor({ scope: "diff", stories: 1200, limit: 1200 })).toBeNull();
  });

  it("renders any size when no limit is set", () => {
    expect(skipFor({ scope: "diff", stories: 9000, limit: null })).toBeNull();
  });

  it("never skips an every-story run", () => {
    expect(skipFor({ scope: "all", stories: 9000, limit: 1200 })).toBeNull();
  });
});

describe("a diff too wide to render", () => {
  const wide = { scope: "diff", results: [], missing: [], allowMissing: false };

  it("passes when every check that costs nothing passes", () => {
    expect(uatVerdict({ ...wide, unresolved: [] }).pass).toBe(true);
  });

  it("still fails on a story file the build did not register", () => {
    expect(
      uatVerdict({ ...wide, unresolved: ["frontend/src/a.stories.tsx"] }).pass,
    ).toBe(false);
  });

  it("still fails on a story file that renders nothing, and on a component with no story", () => {
    expect(
      uatVerdict({ ...wide, unresolved: [], unrendered: ["a.stories.tsx"] })
        .pass,
    ).toBe(false);
    expect(
      uatVerdict({ ...wide, unresolved: [], missing: [{ component: "a.tsx" }] })
        .pass,
    ).toBe(false);
  });
});
