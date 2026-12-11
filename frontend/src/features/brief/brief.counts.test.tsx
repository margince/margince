/** @vitest-environment happy-dom */
import { cleanup, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { meetingRow, readingsDay } from "../../testing/brief.fixtures";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { BriefScreen } from "./brief";
import { BriefFeed } from "./brief.feed";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

// Every number on Home says what it counts, so a reader never guesses whether
// the cards, the Worklist or the urgent work is meant.
describe("Home's counts", () => {
  it("says the Worklist's count once, on the orb, not on the switch", async () => {
    const day = readingsDay({}, [
      meetingRow("m1", false),
      meetingRow("m2", true),
    ]);
    stubApi({ "GET /worklist": () => jsonResponse(day) });
    render(<BriefScreen />);
    await screen.findByRole("button", {
      name: en["brief.queue.count_other"].replace("{count}", "2"),
    });
    const toggle = screen.getByRole("button", {
      name: en["brief.queue.show"],
    });
    expect(toggle.querySelector(".optioncount")).toBeNull();
  });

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
