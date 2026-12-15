/** @vitest-environment happy-dom */
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { jsonResponse, StoryProviders } from "../../testing/story-utils";
import { MeetingBriefDrawer } from "./drawer";
import { briefModel, briefReady } from "./fixtures";

// What the DRAWER owns, as against the view: which URL goes out, and what the
// reader's project choice does to it.
//
// Mounting the drawer proves only that a callback fires with an id — the
// component could still ask for a different meeting, which is exactly the bug
// this surface once had. So these assert the request that actually leaves.

afterEach(cleanup);

// The shared installFetchStub hands a handler the request BODY, so it cannot
// answer "which URL went out" — which is the whole question here. The local
// recorder is the pattern the other screen tests use for the same reason.
// The records-only read (`without_model=true`) goes out beside every full read.
// It is recorded apart and answered by its own route, or by a refusal the
// drawer ignores, so these tests stay about the full read.
function seen(
  routes: Record<string, () => Response | Promise<Response>>,
  drafts: string[] = [],
): string[] {
  const urls: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const url = new URL(request.url);
      const path = url.pathname.replace(/^\/v1/, "");
      if (url.searchParams.get("without_model") === "true") {
        drafts.push(path + url.search);
        const draft = routes[`${request.method} ${path} without model`];
        return draft
          ? draft()
          : jsonResponse({ status: 503, code: "assistant_unavailable" }, 503);
      }
      urls.push(path + url.search);
      const handler = routes[`${request.method} ${path}`];
      return handler ? handler() : jsonResponse({ data: [], page: {} });
    }),
  );
  return urls;
}

describe("the meeting brief drawer", () => {
  it("asks for the meeting it was opened on", async () => {
    const urls = seen({
      "GET /activities/a-1/meeting-brief": () => jsonResponse(briefReady),
    });
    render(
      <StoryProviders>
        <MeetingBriefDrawer activityId="a-1" open onClose={() => {}} />
      </StoryProviders>,
    );
    await waitFor(() => expect(urls).toHaveLength(1));
    expect(urls[0]).toBe("/activities/a-1/meeting-brief");
  });

  it("opens as a dialog headed by the meeting brief's title", async () => {
    seen({
      "GET /activities/a-1/meeting-brief": () => jsonResponse(briefReady),
    });
    render(
      <StoryProviders>
        <MeetingBriefDrawer activityId="a-1" open onClose={() => {}} />
      </StoryProviders>,
    );
    const dialog = within(await screen.findByRole("dialog"));
    expect(
      await dialog.findByRole("heading", {
        name: englishCopy["contact.meeting.title"],
      }),
    ).toBeTruthy();
  });

  it("opens with focus on the meeting's title and names the brief in a caption", async () => {
    seen({
      "GET /activities/a-1/meeting-brief": () => jsonResponse(briefReady),
    });
    render(
      <StoryProviders>
        <MeetingBriefDrawer
          activityId="a-1"
          open
          onClose={() => {}}
          meeting={{ subject: "APAC rollout planning" }}
        />
      </StoryProviders>,
    );
    const dialog = within(await screen.findByRole("dialog"));
    const title = await dialog.findByRole("heading", {
      name: "APAC rollout planning",
    });
    await waitFor(() => expect(document.activeElement).toBe(title));
    expect(dialog.getByText(englishCopy["contact.meeting.title"])).toBeTruthy();
  });

  it("asks for nothing while it is closed", () => {
    const urls = seen({
      "GET /activities/a-1/meeting-brief": () => jsonResponse(briefReady),
    });
    render(
      <StoryProviders>
        <MeetingBriefDrawer activityId="a-1" open={false} onClose={() => {}} />
      </StoryProviders>,
    );
    expect(urls).toHaveLength(0);
  });

  it("forgets a project chosen for one meeting when another opens", async () => {
    const urls = seen({
      "GET /activities/a-1/meeting-brief": () => jsonResponse(briefReady),
      "GET /activities/a-2/meeting-brief": () => jsonResponse(briefReady),
    });
    const projects = [
      {
        project_id: "p-erp",
        name: "ERP rollout",
        key: "ERP-27",
        phase: "delivering" as const,
      },
    ];
    const view = render(
      <StoryProviders>
        <MeetingBriefDrawer
          activityId="a-1"
          open
          onClose={() => {}}
          projects={projects}
        />
      </StoryProviders>,
    );
    await waitFor(() => expect(urls).toHaveLength(1));
    const user = userEvent.setup();
    await user.click(await screen.findByRole("combobox", { name: "Project" }));
    await user.click(screen.getByRole("option", { name: /ERP-27/ }));
    await waitFor(() => expect(urls).toHaveLength(2));
    expect(urls[1]).toBe("/activities/a-1/meeting-brief?project_id=p-erp");

    // A scope chosen for one room must not narrow the brief for the next: the
    // same drawer is reused for the next meeting on the page.
    view.rerender(
      <StoryProviders>
        <MeetingBriefDrawer
          activityId="a-2"
          open
          onClose={() => {}}
          projects={projects}
        />
      </StoryProviders>,
    );
    await waitFor(() => expect(urls).toHaveLength(3));
    expect(urls[2]).toBe("/activities/a-2/meeting-brief");
  });

  it("retries the read the reader asked to retry", async () => {
    let attempts = 0;
    const urls = seen({
      "GET /activities/a-1/meeting-brief": () => {
        attempts += 1;
        return attempts === 1
          ? jsonResponse({ status: 503, code: "assistant_unavailable" }, 503)
          : jsonResponse(briefReady);
      },
    });
    render(
      <StoryProviders>
        <MeetingBriefDrawer activityId="a-1" open onClose={() => {}} />
      </StoryProviders>,
    );
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Retry" }));
    await waitFor(() => expect(urls).toHaveLength(2));
    expect(
      await screen.findByText(englishCopy["contact.meeting.goal"]),
    ).toBeTruthy();
  });

  it("keeps the server's reason when a named project is not the meeting's", async () => {
    let reads = 0;
    const urls = seen({
      "GET /activities/a-1/meeting-brief": () => {
        reads += 1;
        return reads === 1
          ? jsonResponse(briefReady)
          : jsonResponse(
              {
                status: 404,
                code: "not_found",
                detail: "That meeting is filed under a different engagement.",
              },
              404,
            );
      },
    });
    const projects = [
      {
        project_id: "p-erp",
        name: "ERP rollout",
        key: "ERP-27",
        phase: "delivering" as const,
      },
    ];
    render(
      <StoryProviders>
        <MeetingBriefDrawer
          activityId="a-1"
          open
          onClose={() => {}}
          projects={projects}
        />
      </StoryProviders>,
    );
    const user = userEvent.setup();
    await user.click(await screen.findByRole("combobox", { name: "Project" }));
    await user.click(screen.getByRole("option", { name: /ERP-27/ }));
    expect(
      await screen.findByText(
        "That meeting is filed under a different engagement.",
      ),
    ).toBeTruthy();
    expect(urls[1]).toBe("/activities/a-1/meeting-brief?project_id=p-erp");
    expect(screen.queryByText(englishCopy["state.withheld"])).toBeNull();
    expect(screen.queryByRole("button", { name: "Retry" })).toBeNull();
  });

  it.each([
    [403, "permission_denied"],
    [404, "not_found"],
  ])(
    "says a %i for no named project is withheld, and offers no retry",
    async (status, code) => {
      let attempts = 0;
      seen({
        "GET /activities/a-1/meeting-brief": () => {
          attempts += 1;
          return jsonResponse({ status, code }, status);
        },
      });
      render(
        <StoryProviders>
          <MeetingBriefDrawer activityId="a-1" open onClose={() => {}} />
        </StoryProviders>,
      );
      expect(
        await screen.findByText(englishCopy["state.withheld"]),
      ).toBeTruthy();
      expect(screen.queryByRole("button", { name: "Retry" })).toBeNull();
      expect(attempts).toBe(1);
    },
  );

  it("shows the records-only brief at once, then the full one when it lands", async () => {
    let finish: (response: Response) => void = () => {};
    const drafts: string[] = [];
    seen(
      {
        "GET /activities/a-1/meeting-brief": () =>
          new Promise<Response>((resolve) => {
            finish = resolve;
          }),
        "GET /activities/a-1/meeting-brief without model": () =>
          jsonResponse(briefReady),
      },
      drafts,
    );
    render(
      <StoryProviders>
        <MeetingBriefDrawer activityId="a-1" open onClose={() => {}} />
      </StoryProviders>,
    );
    expect(
      await screen.findByText(englishCopy["contact.meeting.writing"]),
    ).toBeTruthy();
    expect(screen.getByText(englishCopy["contact.meeting.goal"])).toBeTruthy();
    expect(drafts).toEqual([
      "/activities/a-1/meeting-brief?without_model=true",
    ]);
    finish(jsonResponse(briefModel));
    await waitFor(() =>
      expect(
        screen.queryByText(englishCopy["contact.meeting.writing"]),
      ).toBeNull(),
    );
    expect(screen.getByText(englishCopy["co.brief.by.model"])).toBeTruthy();
  });
});
