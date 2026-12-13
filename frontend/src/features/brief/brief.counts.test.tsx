/** @vitest-environment happy-dom */
import { cleanup } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { meetingRow, readingsDay } from "../../testing/brief.fixtures";
import { render, stubApi } from "../../testing/brief.testkit";
import { BriefFeed } from "./brief.feed";

// The idle preload imports several chunks after the last case ends. A worker
// that closes mid-import fails the shard, and no case here depends on it.
vi.mock("./brief.deferred", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./brief.deferred")>()),
  warmWhenIdle: () => {},
}));

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

// Every number on Home says what it counts, so a reader never guesses whether
// the cards, the Worklist or the urgent work is meant.
describe("Home's counts", () => {
  it("says nothing beside the head when every card of the day is drawn", () => {
    stubApi({});
    const { container } = render(
      <BriefFeed
        day={readingsDay({}, [meetingRow("m1", false)])}
        state="ready"
      />,
    );
    expect(container.querySelector(".brief-first-count")).toBeNull();
  });
});
