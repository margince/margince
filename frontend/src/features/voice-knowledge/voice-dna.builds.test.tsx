/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { takesPress } from "../../design-system/pressable";
import { en as englishCopy } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { renderWithQueryClient as render } from "../../testing/queryrender";
import { candidateVersion } from "../../testing/voice-candidate";
import {
  emptyPage,
  jsonResponse,
  latestBuild,
  PROFILE,
  SOURCE,
  SUMMARY,
  VOICE_EDITOR,
} from "../../testing/voice-dna.testkit";
import { VoiceDnaCard } from "./voice-dna";
import { shownOutcome } from "./voice-dna.build";

// The Writing style card's builds. These cover the button that starts one,
// what a build says, and the version it leaves for review.

type VoiceProfile = components["schemas"]["VoiceProfile"];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  globalThis.location.hash = "";
});

// A failed build is what a reader reports, so its sentence is the one quoted.
// The console side of a failure belongs to the client's mutation sink.
describe("a build that fails", () => {
  // `collecting` disables the build control. A provisional profile is the
  // smallest fixture whose build button can be pressed.
  const BUILDABLE: VoiceProfile = { ...PROFILE, maturity: "provisional" };

  function stubBuild(build: () => Response) {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        const path = new URL(request.url).pathname.replace(/^\/v1/, "");
        if (path === "/me") {
          return jsonResponse(meFixture({ allow: VOICE_EDITOR }));
        }
        if (path === "/voice-profiles") {
          return jsonResponse({ data: [BUILDABLE], page: emptyPage.page });
        }
        if (path === "/voice-profiles/vp-1/sources") {
          return jsonResponse({ data: [SOURCE], summary: SUMMARY });
        }
        if (path === "/voice-profiles/vp-1/builds") {
          return build();
        }
        return jsonResponse(emptyPage);
      }),
    );
  }

  async function pressRebuild() {
    render(<VoiceDnaCard />);
    await userEvent.click(
      await screen.findByRole("button", {
        name: new RegExp(englishCopy["settings.voice.buildFirst"]),
      }),
    );
  }

  it("shows the shared line and never our own internals", async () => {
    stubBuild(() => {
      throw new TypeError("Cannot read properties of undefined");
    });

    await pressRebuild();

    expect(
      await screen.findByText(englishCopy["common.errorNoCause"]),
    ).toBeTruthy();
    // Our own internals never become the reader's sentence.
    expect(screen.queryByText(/Cannot read properties/)).toBeNull();
  });

  it("shows the shared line when reading the answer breaks the card", async () => {
    // The server answers, and the card's own reading of the answer breaks.
    stubBuild(() => jsonResponse(null));

    await pressRebuild();

    expect(
      await screen.findByText(englishCopy["common.errorNoCause"]),
    ).toBeTruthy();
    // Our own internals never become the reader's sentence.
    expect(screen.queryByText(/Cannot read properties/)).toBeNull();
  });

  // The POST succeeds and the row comes back `failed` with the server's own
  // explanation. One fixed sentence cannot tell a spending cap from a broken
  // provider, and "try again" does not help with a cap.
  // A build runs for about a minute behind a poll. A spinner alone tells the
  // reader nothing, and a control that refuses input silently invites another press.
  it("says in words that a build is running, and starts only one", async () => {
    let started = 0;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        const path = new URL(request.url).pathname.replace(/^\/v1/, "");
        if (path === "/me") {
          return jsonResponse(meFixture({ allow: VOICE_EDITOR }));
        }
        if (path === "/voice-profiles") {
          return jsonResponse({ data: [BUILDABLE], page: emptyPage.page });
        }
        if (path === "/voice-profiles/vp-1/sources") {
          return jsonResponse({ data: [SOURCE], summary: SUMMARY });
        }
        if (path === "/voice-profiles/vp-1/builds") {
          started += 1;
          return jsonResponse({ id: "vb-1", status: "queued" }, 201);
        }
        if (path === "/voice-profiles/vp-1/builds/vb-1") {
          // Never terminal: the build is still running while the reader looks
          // at the page, which is the state under test.
          return jsonResponse({ id: "vb-1", status: "running" });
        }
        return jsonResponse(emptyPage);
      }),
    );

    await pressRebuild();

    expect(
      await screen.findByText(
        englishCopy["settings.voice.buildStatus.pending"],
      ),
    ).toBeTruthy();

    // The button stays in the tab order, so it is not natively disabled. It
    // announces itself busy and takes no second press.
    const button = screen.getByRole("button", {
      name: new RegExp(englishCopy["settings.voice.buildFirst"]),
    });
    expect(button.getAttribute("aria-busy")).toBe("true");
    expect(button.hasAttribute("disabled")).toBe(false);

    await userEvent.click(button);
    await userEvent.click(button);
    expect(started).toBe(1);
  });

  it("says what the finished build says, not a fixed sentence", async () => {
    const detail =
      "Our AI provider is out of budget, so the build never ran. Your previous version is unchanged.";
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        const path = new URL(request.url).pathname.replace(/^\/v1/, "");
        if (path === "/me") {
          return jsonResponse(meFixture({ allow: VOICE_EDITOR }));
        }
        if (path === "/voice-profiles") {
          return jsonResponse({ data: [BUILDABLE], page: emptyPage.page });
        }
        if (path === "/voice-profiles/vp-1/sources") {
          return jsonResponse({ data: [SOURCE], summary: SUMMARY });
        }
        if (path === "/voice-profiles/vp-1/builds") {
          return jsonResponse({ id: "vb-1", status: "queued" }, 201);
        }
        if (path === "/voice-profiles/vp-1/builds/vb-1") {
          return jsonResponse({
            id: "vb-1",
            status: "failed",
            status_code: "model_unavailable",
            status_detail: detail,
          });
        }
        return jsonResponse(emptyPage);
      }),
    );

    await pressRebuild();

    expect(await screen.findByText(detail)).toBeTruthy();
    // The old catch-all is gone, so a reader is never told to retry something
    // that cannot succeed until somebody raises a spending limit.
    expect(
      screen.queryByText(englishCopy["settings.voice.buildStatus.failed"]),
    ).toBeNull();
  });

  // An older server, or an outcome the server had nothing to add about, still
  // gets a sentence rather than an empty line.
  it("falls back to its own wording when the build carries no detail", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        const path = new URL(request.url).pathname.replace(/^\/v1/, "");
        if (path === "/me") {
          return jsonResponse(meFixture({ allow: VOICE_EDITOR }));
        }
        if (path === "/voice-profiles") {
          return jsonResponse({ data: [BUILDABLE], page: emptyPage.page });
        }
        if (path === "/voice-profiles/vp-1/sources") {
          return jsonResponse({ data: [SOURCE], summary: SUMMARY });
        }
        if (path === "/voice-profiles/vp-1/builds") {
          return jsonResponse({ id: "vb-1", status: "queued" }, 201);
        }
        if (path === "/voice-profiles/vp-1/builds/vb-1") {
          return jsonResponse({
            id: "vb-1",
            status: "failed",
            status_code: null,
            status_detail: null,
          });
        }
        return jsonResponse(emptyPage);
      }),
    );

    await pressRebuild();

    expect(
      await screen.findByText(englishCopy["settings.voice.buildStatus.failed"]),
    ).toBeTruthy();
  });

  it("shows the server's own cause when the server composed one", async () => {
    stubBuild(() =>
      jsonResponse(
        {
          code: "validation_error",
          detail: "at least 800 eligible own-authored words are required",
          details: { errors: [{ field: "corpus", code: "invalid" }] },
        },
        422,
      ),
    );

    await pressRebuild();

    expect(
      await screen.findByText(
        "at least 800 eligible own-authored words are required",
      ),
    ).toBeTruthy();
  });
});

// "Rebuild" names a build that has happened. The verb is the first build until
// a version exists, and a rebuild from then on.
describe("what the build button is called", () => {
  function stubWith(profile: VoiceProfile) {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        const path = new URL(request.url).pathname.replace(/^\/v1/, "");
        if (path === "/me") {
          return jsonResponse(meFixture({ allow: VOICE_EDITOR }));
        }
        if (path === "/voice-profiles") {
          return jsonResponse({ data: [profile], page: emptyPage.page });
        }
        if (path === "/voice-profiles/vp-1/sources") {
          return jsonResponse({ data: [SOURCE], summary: SUMMARY });
        }
        return jsonResponse(emptyPage);
      }),
    );
  }

  it.each([
    ["queued", "Queued"],
    ["running", englishCopy["settings.voice.buildStatus.pending"]],
    ["failed", englishCopy["settings.voice.buildStatus.failed"]],
  ] as const)("says what a reopened %s build is", async (status, line) => {
    stubWith({
      ...PROFILE,
      profile_version: 1,
      latest_build: latestBuild(status),
    });
    render(<VoiceDnaCard tab="builds" />);
    expect(await screen.findByText(line)).toBeTruthy();
  });

  it("asks for the first build while no version exists", async () => {
    stubWith({ ...PROFILE, maturity: "provisional" });
    render(<VoiceDnaCard />);
    expect(
      await screen.findByRole("button", {
        name: new RegExp(englishCopy["settings.voice.buildFirst"]),
      }),
    ).toBeTruthy();
  });

  // The hero walks the writer to the first build, so it is drawn there only.
  // The Builds card takes over once a version exists.
  it("offers the first build in the hero, not at the foot of the page", async () => {
    stubWith({ ...PROFILE, maturity: "provisional" });
    render(<VoiceDnaCard />);
    const hero = await screen.findByRole("region", {
      name: englishCopy["settings.voice.heroLabel"],
    });
    const build = await within(hero).findByRole("button", {
      name: new RegExp(englishCopy["settings.voice.buildFirst"]),
    });
    expect(takesPress(build)).toBe(true);
    expect(
      screen.getAllByRole("button", {
        name: new RegExp(englishCopy["settings.voice.buildFirst"]),
      }),
    ).toEqual([build]);
    expect(
      screen.queryByText(englishCopy["settings.voice.buildRowLabel"]),
    ).toBeNull();
  });

  // Below the floor the next step is more writing: the hero leads with adding
  // and says how far the build still is.
  it("leads with adding writing while the corpus is too thin to build", async () => {
    stubWith(PROFILE);
    render(<VoiceDnaCard />);
    const hero = await screen.findByRole("region", {
      name: englishCopy["settings.voice.heroLabel"],
    });
    expect(
      await within(hero).findByText("About 380 more words needed"),
    ).toBeTruthy();
    const steps = within(hero).getByRole("list", {
      name: englishCopy["settings.voice.start.stepsLabel"],
    });
    expect(within(steps).getAllByRole("listitem")).toHaveLength(2);
    expect(
      within(hero)
        .getByRole("button", {
          name: new RegExp(englishCopy["settings.voice.buildFirst"]),
        })
        .getAttribute("aria-disabled"),
    ).toBe("true");
    expect(
      within(hero).getByRole("button", { name: /Add writing/ }),
    ).toBeTruthy();
  });

  it("offers a rebuild once a version exists", async () => {
    stubWith({
      ...PROFILE,
      maturity: "provisional",
      status: "ready",
      profile_version: 2,
    });
    render(<VoiceDnaCard tab="builds" />);
    expect(
      await screen.findByRole("button", {
        name: new RegExp(englishCopy["settings.voice.rebuild"]),
      }),
    ).toBeTruthy();
  });

  // A finished first build refetches the profile, so the hero stops offering
  // the first build; the Builds tab offers the rebuild from then on.
  it("stops offering the first build in the hero once it succeeds", async () => {
    let profile: VoiceProfile = { ...PROFILE, maturity: "provisional" };
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        const path = new URL(request.url).pathname.replace(/^\/v1/, "");
        if (path === "/me") {
          return jsonResponse(meFixture({ allow: VOICE_EDITOR }));
        }
        if (path === "/voice-profiles") {
          return jsonResponse({ data: [profile], page: emptyPage.page });
        }
        if (path === "/voice-profiles/vp-1/sources") {
          return jsonResponse({ data: [SOURCE], summary: SUMMARY });
        }
        if (
          path === "/voice-profiles/vp-1/builds" &&
          request.method === "POST"
        ) {
          return jsonResponse({ id: "vb-1", status: "queued" }, 201);
        }
        if (path === "/voice-profiles/vp-1/builds/vb-1") {
          profile = { ...profile, status: "ready", profile_version: 1 };
          return jsonResponse({ id: "vb-1", status: "succeeded" });
        }
        return jsonResponse(emptyPage);
      }),
    );
    render(<VoiceDnaCard />);
    const hero = await screen.findByRole("region", {
      name: englishCopy["settings.voice.heroLabel"],
    });

    await userEvent.click(
      await within(hero).findByRole("button", {
        name: new RegExp(englishCopy["settings.voice.buildFirst"]),
      }),
    );

    await waitFor(() =>
      expect(
        within(hero).queryByRole("button", {
          name: new RegExp(englishCopy["settings.voice.buildFirst"]),
        }),
      ).toBeNull(),
    );
  });
});

// A build lands as a candidate a human accepts. The hero stays the head of the
// page through that review rather than giving way to a plain card above it.
describe("a version awaiting review", () => {
  type Version = components["schemas"]["VoiceProfileVersion"];

  function stubWith(versions: Version[]) {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        const path = new URL(request.url).pathname.replace(/^\/v1/, "");
        if (path === "/me") {
          return jsonResponse(meFixture({ allow: VOICE_EDITOR }));
        }
        if (path === "/voice-profiles") {
          return jsonResponse({
            data: [{ ...PROFILE, maturity: "provisional" }],
            page: emptyPage.page,
          });
        }
        if (path === "/voice-profiles/vp-1/sources") {
          return jsonResponse({ data: [SOURCE], summary: SUMMARY });
        }
        if (path === "/voice-profiles/vp-1/versions") {
          return jsonResponse({ data: versions, page: emptyPage.page });
        }
        return jsonResponse(emptyPage);
      }),
    );
  }

  it("asks about a first version from the hero, with its portrait drawn", async () => {
    stubWith([candidateVersion([])]);
    render(<VoiceDnaCard />);
    const hero = await screen.findByRole("region", {
      name: englishCopy["settings.voice.heroLabel"],
    });
    expect(
      await within(hero).findByText("Direct, concrete, few adjectives."),
    ).toBeTruthy();
    expect(within(hero).getByText("Voice v1 ready for review")).toBeTruthy();
    expect(
      within(hero).getByRole("button", {
        name: englishCopy["voice.candidate.apply"],
      }),
    ).toBeTruthy();
    expect(
      within(hero).getByRole("button", {
        name: englishCopy["voice.candidate.discard"],
      }),
    ).toBeTruthy();
    expect(
      within(hero).queryByRole("button", {
        name: new RegExp(englishCopy["settings.voice.buildFirst"]),
      }),
    ).toBeNull();
  });

  it("offers the comparison of builds only once a second version exists", async () => {
    const active: Version = {
      ...candidateVersion([]),
      id: "v-1",
      status: "active",
    };
    stubWith([active]);
    const first = render(<VoiceDnaCard tab="builds" />);
    await screen.findByRole("heading", { name: "Builds" });
    expect(
      screen.queryByText(englishCopy["voice.history.deltasLabel"]),
    ).toBeNull();
    first.unmount();

    stubWith([
      active,
      { ...candidateVersion([]), id: "v-2", profile_version: 2 },
    ]);
    render(<VoiceDnaCard tab="builds" />);
    expect(
      await screen.findByText(englishCopy["voice.history.deltasLabel"]),
    ).toBeTruthy();
  });

  it("opens the rules tab from the hero once a voice is learned", async () => {
    const user = userEvent.setup();
    stubWith([{ ...candidateVersion([]), id: "v-1", status: "active" }]);
    globalThis.location.hash = "#/settings/voice";
    render(<VoiceDnaCard />);
    const hero = await screen.findByRole("region", {
      name: englishCopy["settings.voice.heroLabel"],
    });
    await user.click(
      await within(hero).findByRole("button", {
        name: englishCopy["settings.voice.editRules"],
      }),
    );
    expect(globalThis.location.hash).toMatch(/^#\/settings\/voice\/rules\b/);
  });

  it("keeps the active voice on top and reviews a newer one under it", async () => {
    const active: Version = {
      ...candidateVersion([]),
      id: "v-1",
      status: "active",
      profile_json: {
        inference: { identity_summary: "The active voice." },
      },
    };
    const next: Version = {
      ...candidateVersion([]),
      id: "v-2",
      profile_version: 2,
    };
    stubWith([next, active]);
    render(<VoiceDnaCard />);
    const hero = await screen.findByRole("region", {
      name: englishCopy["settings.voice.heroLabel"],
    });
    expect(await within(hero).findByText("The active voice.")).toBeTruthy();
    const title = await screen.findByText("Voice v2 ready for review");
    expect(hero.contains(title)).toBe(false);
    expect(
      hero.compareDocumentPosition(title) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      screen.getByRole("button", {
        name: englishCopy["voice.candidate.reject"],
      }),
    ).toBeTruthy();
  });
});

describe("the outcome shown beside Build", () => {
  const failed = { status: "failed", buildId: "b1" } as const;

  it("gives way to a newer build that is still running", () => {
    const running = { status: "pending", buildId: "b2" } as const;
    expect(shownOutcome(failed, running)).toBe(running);
    expect(shownOutcome(failed, { status: "queued", buildId: "b2" })).toEqual({
      status: "queued",
      buildId: "b2",
    });
  });

  it("keeps a build's own result while the profile read still calls it running", () => {
    expect(shownOutcome(failed, { status: "pending", buildId: "b1" })).toBe(
      failed,
    );
  });

  it("falls back to the recorded build with no result of its own", () => {
    expect(shownOutcome(null, failed)).toBe(failed);
  });
});
