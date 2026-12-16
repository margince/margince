/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import { candidateVersion } from "../../testing/voice-candidate";
import {
  emptyPage,
  fileInput,
  jsonResponse,
  latestBuild,
  PROFILE,
  SOURCE,
  STATS,
  SUMMARY,
  VOICE_EDITOR,
} from "../../testing/voice-dna.testkit";
import { VoiceDnaCard } from "./voice-dna";
import { shownOutcome } from "./voice-dna.build";

// The Settings card is the only surface outside onboarding that starts a
// profile. Its first add must mint the one profile, never a second.

type VoiceProfile = components["schemas"]["VoiceProfile"];

// A stub that behaves like the server does across the whole mint: the profile
// list answers empty until POST /voice-profiles creates one, so a card that
// minted twice would be visible as two creates rather than hidden behind a
// canned response.
function stubApi(grants: GrantSpec = VOICE_EDITOR) {
  const calls: string[] = [];
  let profile: VoiceProfile | null = null;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname.replace(/^\/v1/, "");
      calls.push(`${request.method} ${path}`);
      if (path === "/me") {
        return jsonResponse(meFixture({ allow: grants }));
      }
      if (path === "/voice-profiles") {
        if (request.method === "POST") {
          profile = PROFILE;
          return jsonResponse(PROFILE, 201);
        }
        return jsonResponse({
          data: profile ? [profile] : [],
          page: emptyPage.page,
        });
      }
      // Every source is previewed before it is written, pasted text included:
      // the server is the one that says whether writing carries speakers.
      if (path === "/voice-profiles/vp-1/sources/preview") {
        return jsonResponse({
          detected_format: "txt",
          total_words: 420,
          speakers: [],
          unattributed_words: 420,
          ingestible_as_transcript: false,
        });
      }
      if (path === "/voice-profiles/vp-1/sources/sent-mail") {
        return jsonResponse({
          read: 0,
          added: 0,
          already_present: 0,
          no_own_words: 0,
          summary: SUMMARY,
        });
      }
      if (path === "/voice-profiles/vp-1/sources") {
        if (request.method === "POST") {
          return jsonResponse(
            { source: SOURCE, summary: SUMMARY, ingest_stats: STATS },
            201,
          );
        }
        return jsonResponse({ data: [SOURCE], summary: SUMMARY });
      }
      return jsonResponse(emptyPage);
    }),
  );
  return calls;
}

const sentMailButton = () =>
  screen.queryByRole("button", {
    name: englishCopy["settings.voice.sentMailButton"],
  });

function render(ui: ReactNode) {
  return rtlRender(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  globalThis.location.hash = "";
});

describe("the Settings Voice DNA card with no profile yet", () => {
  it("offers the first-sample zone and says what it is for", async () => {
    stubApi();
    render(<VoiceDnaCard />);
    // The row names the sample; the zone under it is the control.
    expect(
      await screen.findByLabelText(englishCopy["settings.voice.addFirstLabel"]),
    ).toBe(fileInput());
    // What to add and how much, as onboarding says it.
    expect(
      screen.getByText(englishCopy["settings.voice.worksTitle"]),
    ).toBeTruthy();
    expect(screen.getByText("At least 800 words")).toBeTruthy();
    expect(
      screen.getByText(englishCopy["settings.voice.emptyBody"]),
    ).toBeTruthy();
    // A paste box beside the files, for text whose file will not open.
    expect(screen.getByRole("textbox", { name: /^Paste text/ })).toBeTruthy();
  });

  it("mints exactly one profile on the first add and then shows the build control", async () => {
    const calls = stubApi();
    render(<VoiceDnaCard />);
    await screen.findByLabelText(englishCopy["settings.voice.addFirstLabel"]);
    await userEvent.upload(
      fileInput(),
      new File(["Short sentences. Concrete nouns."], "letter.txt", {
        type: "text/plain",
      }),
    );

    // The build control only exists inside the body that requires a profile,
    // so its appearance is the proof the card left the dead end. Before any
    // build it is named for the first build, not a rebuild.
    expect(
      await screen.findByRole("button", {
        name: new RegExp(englishCopy["settings.voice.buildFirst"]),
      }),
    ).toBeTruthy();
    expect(calls.filter((c) => c === "POST /voice-profiles")).toHaveLength(1);
    expect(calls).toContain("POST /voice-profiles/vp-1/sources");
  });

  // The first sample mints the profile and swaps the first-sample card for the
  // full one. A file still being read at that moment belongs to the card that
  // remains, so its notice still shows.
  it("reports a sample still in flight when the first one creates the profile", async () => {
    stubApi();
    const server = globalThis.fetch;
    let release: () => void = () => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    vi.stubGlobal("fetch", async (request: Request) => {
      const preview = new URL(request.url).pathname.endsWith(
        "/sources/preview",
      );
      if (preview && (await request.clone().text()).includes("Second")) {
        await held;
      }
      return server(request);
    });
    const user = userEvent.setup();
    render(<VoiceDnaCard />);
    await screen.findByLabelText(englishCopy["settings.voice.addFirstLabel"]);
    await user.upload(fileInput(), [
      new File(["First sample, plain sentences."], "first.txt", {
        type: "text/plain",
      }),
      new File(["Second sample, plain sentences."], "second.txt", {
        type: "text/plain",
      }),
    ]);

    await screen.findByRole("button", {
      name: new RegExp(englishCopy["settings.voice.buildFirst"]),
    });
    release();
    expect(
      await screen.findByText(/^second\.txt: .* words added\.$/),
    ).toBeTruthy();
  });

  // A seat missing the create or the update grant is offered no control the
  // server would refuse; the card says so once.
  it.each<[string, GrantSpec]>([
    ["create", { voice_profile: ["read"] }],
    ["update", { voice_profile: ["read", "create"], activity: ["read"] }],
  ])(
    "withholds the first-sample controls from a seat that cannot %s",
    async (_missing, grants) => {
      stubApi(grants);
      render(<VoiceDnaCard />);
      expect(
        await screen.findByText(/Your role cannot change the writing profile/i),
      ).toBeTruthy();
      expect(
        screen.queryByLabelText(englishCopy["settings.voice.addFirstLabel"]),
      ).toBeNull();
      expect(document.querySelector('input[type="file"]')).toBeNull();
      expect(sentMailButton()).toBeNull();
    },
  );

  // The first sample input precedes the optional import, whose consent shows
  // before its button.
  it("puts the first sample input before the mailbox import and shows its consent", async () => {
    stubApi();
    render(<VoiceDnaCard />);
    const input = await screen.findByLabelText(
      englishCopy["settings.voice.addFirstLabel"],
    );
    const importButton = screen.getByRole("button", {
      name: englishCopy["settings.voice.sentMailButton"],
    });
    expect(
      input.compareDocumentPosition(importButton) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    const consent = screen.getByText(
      englishCopy["settings.voice.sentMailConsent"],
    );
    expect(
      consent.compareDocumentPosition(importButton) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(
      screen.queryByRole("region", {
        name: englishCopy["settings.voice.heroLabel"],
      }),
    ).toBeNull();
    expect(
      screen.queryByRole("list", {
        name: englishCopy["settings.voice.start.stepsLabel"],
      }),
    ).toBeNull();
    expect(
      screen.getByRole("heading", {
        name: englishCopy["settings.voice.start.addTitle"],
      }),
    ).toBeTruthy();
    expect(
      screen.getByRole("list", { name: englishCopy["voice.kinds.label"] }),
    ).toBeTruthy();
    for (const absent of ["Writing samples", "Builds"]) {
      expect(screen.queryByRole("heading", { name: absent })).toBeNull();
    }
    // The preferences and the derived text are rows inside the voice card once
    // there is a profile; with none, neither is named at all.
    for (const absent of ["Preferences", "Derived voice"]) {
      expect(screen.queryByText(absent)).toBeNull();
    }
  });

  it("offers the upload but not the import to a seat without activity read", async () => {
    stubApi({ voice_profile: ["read", "create", "update"] });
    render(<VoiceDnaCard />);
    await screen.findByLabelText(englishCopy["settings.voice.addFirstLabel"]);
    expect(sentMailButton()).toBeNull();
  });

  const firstAdds: ReadonlyArray<
    readonly [string, (user: UserEvent) => Promise<void>]
  > = [
    [
      "upload",
      async (user) => {
        await user.upload(
          fileInput(),
          new File(["Short sentences. Concrete nouns."], "letter.txt", {
            type: "text/plain",
          }),
        );
      },
    ],
    [
      "sent-mail import",
      async (user) => {
        await user.click(
          await screen.findByRole("button", {
            name: englishCopy["settings.voice.sentMailButton"],
          }),
        );
      },
    ],
  ];

  it.each(firstAdds)(
    "moves focus to the samples section after the first %s creates the profile",
    async (_name, act) => {
      const user = userEvent.setup();
      stubApi();
      render(<VoiceDnaCard />);
      await screen.findByLabelText(englishCopy["settings.voice.addFirstLabel"]);
      await act(user);
      await screen.findByRole("button", {
        name: new RegExp(englishCopy["settings.voice.buildFirst"]),
      });
      await waitFor(() =>
        expect(document.activeElement?.id).toBe("vdna-sharpen"),
      );
    },
  );

  it.each(firstAdds)(
    "opens the samples tab when the first %s creates the profile on the rules tab",
    async (_name, act) => {
      const user = userEvent.setup();
      stubApi();
      render(<VoiceDnaCard tab="rules" />);
      await screen.findByLabelText(englishCopy["settings.voice.addFirstLabel"]);
      await act(user);
      await waitFor(() =>
        expect(globalThis.location.hash).toMatch(
          /^#\/settings\/voice\/samples\b/,
        ),
      );
    },
  );
});

// A profile that exists answers three questions — what the voice IS, what it is
// built FROM, and what its builds have DONE — so it is three cards, and every
// decision inside one is a row with its own label. A reader looking for the
// rebuild button finds a heading that says which card it is in, and then a row
// that names it.
describe("the Settings Voice DNA card with a profile", () => {
  function stubProfile(
    profile: typeof PROFILE = PROFILE,
    grants: GrantSpec = VOICE_EDITOR,
  ) {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        const path = new URL(request.url).pathname.replace(/^\/v1/, "");
        if (path === "/me") {
          return jsonResponse(meFixture({ allow: grants }));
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

  it("offers uploads but no sent-mail import on the samples tab without activity read", async () => {
    stubProfile(PROFILE, { voice_profile: ["read", "update"] });
    render(<VoiceDnaCard tab="samples" />);
    await screen.findByRole("heading", {
      name: englishCopy["settings.voice.sharpenTitle"],
    });
    await screen.findByLabelText(englishCopy["settings.voice.addSource"]);
    expect(sentMailButton()).toBeNull();
  });

  it.each([
    ["samples", "Make it sharper"],
    ["rules", "Your rules"],
    ["builds", "Builds"],
  ])("gives the %s tab its own named card", async (tab, heading) => {
    stubProfile();
    render(<VoiceDnaCard tab={tab} />);
    expect(await screen.findByRole("heading", { name: heading })).toBeTruthy();
    expect(
      screen.getByText(englishCopy["settings.voice.privacy"]),
    ).toBeTruthy();
  });

  // Settings remounts a tab on every switch; the host above the tabs is what
  // keeps a speaker question that is still waiting for its answer.
  it("sends an owner with no build yet from the builds tab to the first build", async () => {
    const user = userEvent.setup();
    stubProfile();
    globalThis.location.hash = "#/settings/voice/builds";
    render(<VoiceDnaCard tab="builds" />);
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["settings.voice.firstBuildGo"],
      }),
    );
    expect(globalThis.location.hash).toMatch(/^#\/settings\/voice(?![/\w])/);
  });

  it("opens no derived-voice row while the profile has no derived text", async () => {
    stubProfile();
    render(<VoiceDnaCard tab="rules" />);
    await screen.findByRole("heading", { name: "Your rules" });
    expect(
      screen.queryByText(englishCopy["settings.voice.derivedLabel"]),
    ).toBeNull();
  });

  it("keeps the rules the writer sets as rows of the rules card", async () => {
    stubProfile({ ...PROFILE, voice_profile_md: "Short sentences." });
    render(<VoiceDnaCard tab="rules" />);
    // The preferences and the derived text are the rules the writer sets, as
    // rows inside that card rather than as two more header bands. "Derived
    // voice" is there only while the profile is not ready: a ready one is
    // described by the portrait above instead.
    const rules = (
      await screen.findByRole("heading", { name: "Your rules" })
    ).closest("section");
    if (!rules) {
      throw new Error("the rules heading is not inside a card");
    }
    expect(within(rules).getByText("Preferences")).toBeTruthy();
    expect(
      within(rules).getByText(englishCopy["settings.voice.derivedLabel"]),
    ).toBeTruthy();
  });

  it("keeps the corpus and the way to add to it in one card", async () => {
    stubProfile();
    render(<VoiceDnaCard />);

    // The manifest is the subject of the card and stays in it at full width;
    // the box that adds to it is a form, so the card carries the verb. Both
    // are here, so the reader who just read "420 of 30,000 words" can act on
    // it without moving.
    const corpus = (
      await screen.findByRole("heading", {
        name: englishCopy["settings.voice.sharpenTitle"],
      })
    ).closest("section");
    if (!corpus) {
      throw new Error("the corpus heading is not inside a card");
    }
    expect(await within(corpus).findByText(/420 of 30,000 words/)).toBeTruthy();
    expect(
      within(corpus).getByLabelText(englishCopy["settings.voice.addSource"]),
    ).toBe(fileInput());
  });

  // Every box on this card is a real form control with a real name. A
  // placeholder is not one: it is gone the moment a character is typed, so the
  // field a screen reader was told about loses its name exactly when its
  // content starts to matter.
  it("names every writing box without relying on its placeholder", async () => {
    stubProfile();
    render(<VoiceDnaCard tab="rules" />);
    // The preferences box takes its name from the row that names the decision,
    // so the words on screen and the name it announces are one string.
    expect(
      await screen.findByRole("textbox", { name: "Preferences" }),
    ).toBeTruthy();
  });

  it("names the file control from the row above the zone", async () => {
    stubProfile();
    render(<VoiceDnaCard tab="samples" />);
    expect(
      await screen.findByLabelText(englishCopy["settings.voice.addSource"]),
    ).toBe(fileInput());
  });
});

// A build is the longest-running act on this card and the one a reader is
// likeliest to report as broken, so what the card says about a failed one is
// the sentence that gets quoted. Keeping the failure itself readable on the
// console belongs to the client's mutation sink (app/queryclient.test).
describe("a build that fails", () => {
  // `collecting` is the server's "too thin to build" verdict and disables the
  // control; a provisional profile is the smallest fixture whose build button
  // can actually be pressed.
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

  // The build the reader actually hits: the POST succeeds, the job runs, and
  // the row comes back `failed` carrying the server's own explanation. That
  // detail used to be dropped on the floor, leaving one fixed sentence to
  // stand for a spending cap, an unreadable model answer and a broken
  // provider alike — and it told the reader to "try again", which could not
  // work for the first of those.
  // A build runs for about a minute behind a poll, and the button carries only
  // a spinner and a visually-hidden label. A reader looking at the page was
  // told nothing, so they pressed again — the press is swallowed, but a
  // control that refuses input without saying why invites the next one.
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

    // The button is not natively disabled — that would drop it out of the tab
    // order mid-wait — but it announces itself busy and takes no second press.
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
    expect(build.hasAttribute("disabled")).toBe(false);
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
        .hasAttribute("disabled"),
    ).toBe(true);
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
