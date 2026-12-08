/** @vitest-environment happy-dom */
import { cleanup, render, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { leadRow } from "../../testing/brief.fixtures";
import { jsonResponse, StoryProviders } from "../../testing/story-utils";
import { meetingsToWarm, useWarmMeetingBriefs } from "./worklist.warmbriefs";

type WorklistItem = components["schemas"]["WorklistItem"];

afterEach(cleanup);

let rows = 0;

// A real Worklist row with the move under test.
function row(move?: WorklistItem["move"]): WorklistItem {
  rows += 1;
  return { ...leadRow(`row-${rows}`), move };
}

describe("warming meeting briefs from the Worklist", () => {
  it("takes the first three meetings a row opens the brief of, once each", () => {
    const queue = [
      row({ action: "draft_reply", activity_id: "mail-1" }),
      row({ action: "open_meeting_brief", activity_id: "m-1" }),
      row({ action: "open_meeting_brief", activity_id: "m-1" }),
      row({ action: "open_meeting_brief" }),
      row({ action: "open_meeting_brief", activity_id: "m-2" }),
      row({
        action: "open_meeting_brief",
        activity_id: "m-x",
        blocked_reason: "no_access",
      }),
      row(),
      row({ action: "open_meeting_brief", activity_id: "m-3" }),
      row({ action: "open_meeting_brief", activity_id: "m-4" }),
    ];
    expect(meetingsToWarm(queue)).toEqual(["m-1", "m-2", "m-3"]);
  });

  it("asks for each warmed meeting's full brief", async () => {
    const asked: string[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        const url = new URL(request.url);
        asked.push(url.pathname.replace(/^\/v1/, "") + url.search);
        return jsonResponse({ activity_id: "x", sections: [] });
      }),
    );
    function Warm({
      scope,
      ids,
    }: Readonly<{ scope: "mine" | "team"; ids: string[] }>) {
      useWarmMeetingBriefs(
        ids.map((id) => row({ action: "open_meeting_brief", activity_id: id })),
        scope,
        "",
      );
      return null;
    }
    render(
      <StoryProviders>
        <Warm scope="team" ids={["team-1"]} />
        <Warm scope="mine" ids={["m-1", "m-2"]} />
      </StoryProviders>,
    );
    await waitFor(() =>
      expect(new Set(asked)).toEqual(
        new Set([
          "/activities/m-1/meeting-brief",
          "/activities/m-2/meeting-brief",
        ]),
      ),
    );
    expect(asked).toHaveLength(2);
  });
});
