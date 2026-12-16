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
import {
  emptyPage,
  fileInput,
  jsonResponse,
  PROFILE,
  SOURCE,
  STATS,
  SUMMARY,
  VOICE_EDITOR,
} from "../../testing/voice-dna.testkit";
import { VoiceDnaCard } from "./voice-dna";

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
