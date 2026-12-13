/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode, RefObject } from "react";
import { createRef } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../../api/schema";
import { LocaleProvider } from "../../../i18n";
import { en } from "../../../i18n/en";
import { VOICE_MIN_WORDS } from "../../../lib/voice-intake-core";
import { BUILD_STEPS } from "./build-steps";
import {
  VoiceBuildScene,
  VoiceCollectScene,
  VoiceResultScene,
} from "./voice-scenes";

type CorpusSummary = components["schemas"]["VoiceCorpusSummary"];
type VoiceProfileVersion = components["schemas"]["VoiceProfileVersion"];
type CorpusManifestEntry = import("./voice-manifest").CorpusManifestEntry;

// A minimal but contract-complete VoiceProfileVersion; profileJSON carries
// only what the result board actually reads, `sample_drafts` swapped per
// test between the starter-corpus empty array and a real held-out draft.
function resultVersion(
  profileJSON: Record<string, unknown>,
): VoiceProfileVersion {
  return {
    id: "v-1",
    profile_id: "p-1",
    profile_version: 1,
    status: "active",
    voice_profile_md: "# Voice DNA",
    profile_json: profileJSON,
    stats_json: {
      word_count: 3994,
      mean_sentence_words: 18.93,
      sample_count: 1,
    },
    source_hash: "h",
    source_count: 1,
    reason: "onboarding",
    predecessor_version: null,
    activation_policy_version: "2",
    model_provider: "routed",
    model_name: "gemini-3.1-flash-lite",
    builder_version: "voicebuilder/1",
    source: "manual",
    captured_by: "agent:voice-builder",
    evaluation: {
      held_out_prompts: 5,
      repeats_per_prompt: 3,
      active_median_voice_score: null,
      candidate_median_voice_score: 0,
      anti_ai_hard_failures: 0,
      structured_output_valid: true,
      corpus_citations_valid: true,
      identity_word_jaccard: 1,
      signature_set_jaccard: 1,
      removed_avoid_rules: 0,
      removed_register_rules: 0,
      classification: "routine",
      passed: true,
    },
    review_reasons: [],
    version: 1,
    created_at: "2026-08-05T00:00:00Z",
    updated_at: "2026-08-05T00:00:00Z",
    archived_at: null,
    activated_at: "2026-08-05T00:00:00Z",
  };
}

function summaryOf(totalWords: number): CorpusSummary {
  return {
    total_words: totalWords,
    target_words: 30000,
    maturity: "collecting",
    quality_band: totalWords >= 800 ? "good" : "thin",
    source_count: 1,
    register_words: { general: totalWords },
  };
}

// VoiceCollectScene owns every way a source enters the corpus (browse, the
// window-wide drop, and now the pasted text this suite pins), so nothing
// upstream needs a composer of its own. VoiceBuildScene's ring is the other
// half: the percentage has to move on its own, honestly, and stop moving for
// readers who asked it to.

// One client for the test, so a rerender keeps the tree it replaces.
const client = new QueryClient({
  defaultOptions: { queries: { retry: false } },
});

function providers(ui: ReactNode) {
  return (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>
  );
}

function withLocale(ui: ReactNode) {
  return render(providers(ui));
}

// jsdom's own matchMedia always answers false; the reduced-motion arm needs
// it stubbed to answer true, listener included.
function stubReducedMotion(reduce: boolean) {
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: reduce && query.includes("prefers-reduced-motion"),
    media: query,
    onchange: null,
    addEventListener: () => undefined,
    removeEventListener: () => undefined,
    addListener: () => undefined,
    removeListener: () => undefined,
    dispatchEvent: () => false,
  }));
}

afterEach(() => {
  client.clear();
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

function collectScene(overrides: {
  onAddPaste?: (text: string) => void;
  fileRef?: RefObject<HTMLInputElement | null>;
  summary?: CorpusSummary | null;
  canBuild?: boolean;
  onBuild?: () => void;
  manifest?: CorpusManifestEntry[];
}) {
  return withLocale(
    <VoiceCollectScene
      summary={overrides.summary ?? null}
      manifest={overrides.manifest ?? []}
      failures={[]}
      fileRef={overrides.fileRef ?? createRef<HTMLInputElement>()}
      onFiles={() => undefined}
      onAddPaste={overrides.onAddPaste ?? (() => undefined)}
      onRemove={() => undefined}
      removing={null}
      onBuild={overrides.onBuild ?? (() => undefined)}
      onSkip={() => undefined}
      canBuild={overrides.canBuild ?? false}
      startPending={false}
      startError={null}
    />,
  );
}

describe("VoiceCollectScene", () => {
  it("adds pasted text to the corpus only once the field holds something", async () => {
    const onAddPaste = vi.fn();
    collectScene({ onAddPaste });

    await userEvent.click(
      screen.getByRole("button", { name: en["ob.conv.voice.pasteInstead"] }),
    );
    const add = screen.getByRole("button", {
      name: en["ob.conv.voice.pasteAdd"],
    });
    expect(add).toBeDisabled();

    await userEvent.type(
      screen.getByLabelText(en["ob.conv.voice.composer"]),
      "  A paragraph I actually wrote.  ",
    );
    expect(add).not.toBeDisabled();
    await userEvent.click(add);

    expect(onAddPaste).toHaveBeenCalledWith("A paragraph I actually wrote.");
    // The field closes after adding, so a second click cannot resubmit it.
    expect(screen.queryByLabelText(en["ob.conv.voice.composer"])).toBeNull();
  });

  it("discards the draft without ever calling onAddPaste", async () => {
    const onAddPaste = vi.fn();
    collectScene({ onAddPaste });

    await userEvent.click(
      screen.getByRole("button", { name: en["ob.conv.voice.pasteInstead"] }),
    );
    await userEvent.type(
      screen.getByLabelText(en["ob.conv.voice.composer"]),
      "Something",
    );
    await userEvent.click(screen.getByRole("button", { name: "Discard" }));

    expect(onAddPaste).not.toHaveBeenCalled();
    expect(screen.queryByLabelText(en["ob.conv.voice.composer"])).toBeNull();
  });

  it("puts the cursor in the paste box when it opens, and Escape hands focus back", async () => {
    const user = userEvent.setup();
    collectScene({});
    const opener = screen.getByRole("button", {
      name: en["ob.conv.voice.pasteInstead"],
    });

    await user.click(opener);
    const field = screen.getByLabelText(en["ob.conv.voice.composer"]);
    expect(document.activeElement).toBe(field);

    await user.keyboard("{Escape}");
    expect(screen.queryByLabelText(en["ob.conv.voice.composer"])).toBeNull();
    expect(document.activeElement).toBe(opener);
  });

  it("hands focus back to the opener once a paste is added", async () => {
    const user = userEvent.setup();
    collectScene({});
    const opener = screen.getByRole("button", {
      name: en["ob.conv.voice.pasteInstead"],
    });

    await user.click(opener);
    await user.keyboard("A paragraph I wrote.");
    await user.click(
      screen.getByRole("button", { name: en["ob.conv.voice.pasteAdd"] }),
    );
    expect(document.activeElement).toBe(opener);
  });

  // Why the step is worth doing is available on the scene, behind its own
  // control rather than above the drop target. The control has to name what it
  // opens, and what it opens has to be the rationale — a disclosure whose body
  // never arrived would look identical from the outside.
  it("offers the payoff copy behind a control that names it", () => {
    collectScene({});

    expect(screen.getByText(en["ob.conv.voice.whyToggle"])).toBeInTheDocument();
    expect(screen.getByText(en["ob.conv.voice.heroBody"])).toBeInTheDocument();
  });

  it("wires the browse button to the same hidden input the scene renders", async () => {
    const fileRef = createRef<HTMLInputElement>();
    collectScene({ fileRef });
    const input = fileRef.current;
    expect(input).not.toBeNull();
    const click = vi.spyOn(input as HTMLInputElement, "click");

    await userEvent.click(
      screen.getByRole("button", { name: en["ob.conv.voice.browse"] }),
    );

    expect(click).toHaveBeenCalledTimes(1);
  });
});

describe("the collect scene's copy", () => {
  it("answers an early Build with the words still missing, not the floor sentence again", async () => {
    collectScene({ summary: summaryOf(799) });

    await userEvent.click(
      screen.getByRole("button", { name: /Build my voice profile/ }),
    );

    expect(screen.getByRole("alert").textContent).toBe(
      "Add 1 more word to build.",
    );
    expect(screen.getAllByText("At least 800 words")).toHaveLength(1);
  });

  it("counts a one-word sample as one word", () => {
    collectScene({
      manifest: [
        {
          ref: "p1",
          id: "p1",
          version: 1,
          label: "Pasted text – extra",
          keptWords: 1,
          inputWords: 1,
          transcript: false,
          lines: [],
        },
      ],
    });

    expect(screen.getByText("1 word")).toBeTruthy();
  });

  it("offers the skip as a short button with no period", () => {
    collectScene({});

    expect(
      screen.getByRole("button", { name: en["ob.conv.voice.skipped"] }),
    ).toBeTruthy();
  });
});

describe("the collect scene's distilling panel", () => {
  it("reads the reader's own lines back beside the intake, with the server's readings between them", () => {
    collectScene({
      summary: summaryOf(1200),
      manifest: [
        {
          ref: "u1",
          id: "u1",
          version: 1,
          label: "notes.md",
          keptWords: 1200,
          inputWords: 1200,
          transcript: false,
          lines: [
            "We should move the kickoff to Thursday so the data team can join.",
            "I have attached the revised offer with the two changes we discussed.",
          ],
        },
      ],
    });
    const panel = document.querySelector(".ob-distill");
    expect(panel).not.toBeNull();
    // Decorative: the same numbers stand in the meter as real text.
    expect(panel?.getAttribute("aria-hidden")).toBe("true");
    expect(panel?.textContent).toContain("Analyzing");
    expect(panel?.textContent).toContain(
      "We should move the kickoff to Thursday",
    );
    // A server fact, never a client inference: the corpus total and band.
    expect(panel?.textContent).toContain("1,200 of your own words");
    expect(panel?.querySelectorAll("mark").length).toBeGreaterThan(0);
  });

  it("shows nothing until there is material to read back", () => {
    collectScene({});
    expect(document.querySelector(".ob-distill")).toBeNull();
  });
});

describe("the collect scene's corpus floor meter", () => {
  it("reflects the real corpus count, never a derived or estimated one", () => {
    collectScene({ summary: summaryOf(342) });

    const bar = screen.getByRole("meter");
    expect(bar.getAttribute("aria-valuenow")).toBe("342");
    expect(bar.getAttribute("aria-valuemax")).toBe(String(VOICE_MIN_WORDS));
    expect(document.querySelector(".ob-voice-meter-line")?.textContent).toBe(
      `342 of ${VOICE_MIN_WORDS} words`,
    );
  });

  it("shows the same floor the Build action gates on, below and at it", async () => {
    // Below the floor: Build presses and names how far the corpus is from
    // VOICE_MIN_WORDS. The meter reads the same floor and still says "not yet".
    const onBuild = vi.fn();
    collectScene({ summary: summaryOf(200), canBuild: false, onBuild });
    await userEvent.click(
      screen.getByRole("button", { name: en["ob.conv.voice.buildChip"] }),
    );
    expect(onBuild).not.toHaveBeenCalled();
    expect((await screen.findByRole("alert")).textContent).toBe(
      `Add ${VOICE_MIN_WORDS - 200} more words to build.`,
    );
    expect(
      document.querySelector(".ob-voice-meter-line")?.textContent,
    ).toContain(`of ${VOICE_MIN_WORDS} words`);
    cleanup();

    // At the floor: Build enables and the written progress line goes, because
    // both read the same VOICE_MIN_WORDS constant.
    collectScene({ summary: summaryOf(VOICE_MIN_WORDS), canBuild: true });
    expect(
      screen.getByRole("button", { name: en["ob.conv.voice.buildChip"] }),
    ).toBeEnabled();
    expect(document.querySelector(".ob-voice-meter-line")).toBeNull();
  });

  it("drops its written line, and announces once, the moment the count crosses the floor", () => {
    const { rerender } = collectScene({ summary: summaryOf(500) });
    expect(document.querySelector(".ob-voice-meter-line")?.textContent).toBe(
      `500 of ${VOICE_MIN_WORDS} words`,
    );
    expect(document.querySelector('[role="status"]')?.textContent).toBe("");

    rerender(
      providers(
        <VoiceCollectScene
          summary={summaryOf(VOICE_MIN_WORDS)}
          manifest={[]}
          failures={[]}
          fileRef={createRef<HTMLInputElement>()}
          onFiles={() => undefined}
          onAddPaste={() => undefined}
          onRemove={() => undefined}
          removing={null}
          onBuild={() => undefined}
          onSkip={() => undefined}
          canBuild
          startPending={false}
          startError={null}
        />,
      ),
    );

    const ready = `${VOICE_MIN_WORDS} words: enough to build. More words improve it.`;
    expect(document.querySelector(".ob-voice-meter-line")).toBeNull();
    // The floor-reached announcement fires exactly once, in the visually
    // hidden status region — not on every word the corpus already had.
    expect(document.querySelector('[role="status"]')?.textContent).toBe(ready);
    expect(document.querySelectorAll('[role="status"]')).toHaveLength(1);
    expect(
      screen.getByRole("button", { name: en["ob.conv.voice.buildChip"] }),
    ).toBeEnabled();
  });
});

describe("VoiceBuildScene", () => {
  // The ring is shared out over the checklist steps plus the finish.
  const STEP_PERCENT = 100 / (BUILD_STEPS.length + 1);

  function buildScene(stage: "snapshot" | "extract" | null) {
    return withLocale(
      <VoiceBuildScene stage={stage} summary={null} sources={1} />,
    );
  }

  function pct(): number {
    return Number(
      (screen.getByText("%").parentElement?.textContent ?? "0%").replace(
        "%",
        "",
      ),
    );
  }

  it("does not carry the collect scene's payoff band", () => {
    buildScene(null);

    expect(screen.queryByText("Why this step matters")).toBeNull();
  });

  it("counts a single source in the singular", () => {
    withLocale(
      <VoiceBuildScene stage="extract" summary={summaryOf(4216)} sources={1} />,
    );

    expect(screen.getByText("4,216 words, 1 source")).toBeTruthy();
  });

  it("creeps toward the reported stage's ceiling instead of jumping to it, and never passes it", () => {
    stubReducedMotion(false);
    vi.useFakeTimers();
    buildScene("snapshot");

    // snapshot's ceiling is one share of the ring; the crawl starts below it and only
    // approaches, tick by tick, rather than rendering the ceiling on the first frame.
    const first = pct();
    expect(first).toBeLessThan(STEP_PERCENT);

    act(() => {
      vi.advanceTimersByTime(2000);
    });
    const settled = pct();
    expect(settled).toBeGreaterThan(first);
    expect(settled).toBeLessThanOrEqual(STEP_PERCENT);
  });

  it("keeps easing toward a higher ceiling when the server reports the next stage, never snapping", () => {
    stubReducedMotion(false);
    vi.useFakeTimers();
    const { rerender } = buildScene("snapshot");

    act(() => {
      vi.advanceTimersByTime(2000);
    });
    const beforeStage = pct();

    rerender(
      providers(<VoiceBuildScene stage="extract" summary={null} sources={1} />),
    );
    // extract's ceiling is two shares; the very next frame must not already
    // read it — the display keeps closing the gap, it does not teleport.
    const justAfter = pct();
    expect(justAfter).toBeGreaterThanOrEqual(beforeStage);
    expect(justAfter).toBeLessThan(2 * STEP_PERCENT);
  });

  it("reads the stage's ceiling directly under prefers-reduced-motion, with no crawl", () => {
    stubReducedMotion(true);
    vi.useFakeTimers();
    buildScene("snapshot");

    expect(pct()).toBe(STEP_PERCENT);
    act(() => {
      vi.advanceTimersByTime(5000);
    });
    // No further motion: the ceiling did not change, so the reading must not
    // have either.
    expect(pct()).toBe(STEP_PERCENT);
  });
});

describe("VoiceResultScene", () => {
  it("renders the sample the build reserved, and points the reader at it", () => {
    const version = resultVersion({
      inference: { signature_moves: [] },
      sample_drafts: [
        { subject: "Re: kickoff", body: "The plan holds.", voice_score: 0.9 },
      ],
      guidance: {},
    });
    withLocale(
      <VoiceResultScene
        loading={false}
        version={version}
        onContinue={() => undefined}
        onRevise={() => undefined}
      />,
    );

    // The scene's own pointer to the sample is the eyebrow that labels its card.
    expect(
      screen.getByText(en["ob.conv.voice.sampleEyebrow"]),
    ).toBeInTheDocument();
    expect(screen.getByText("The plan holds.")).toBeInTheDocument();
  });

  it("never tells the reader to read a sample the starter corpus could not reserve", () => {
    const version = resultVersion({
      inference: { signature_moves: [] },
      sample_drafts: [],
      guidance: {},
    });
    withLocale(
      <VoiceResultScene
        loading={false}
        version={version}
        onContinue={() => undefined}
        onRevise={() => undefined}
      />,
    );

    // No sample card at all — its eyebrow is the scene's own pointer to a
    // sample, and there is none to point at. (The prose naming why —
    // ob.conv.voice.resultSubNoSample — is the room's sub-heading now, set
    // by voice-act.tsx's boardHeading, not by this scene.)
    expect(screen.queryByText(en["ob.conv.voice.sampleEyebrow"])).toBeNull();
    expect(document.querySelector(".ob-voice-sample")).toBeNull();
    expect(
      document.querySelector(".ob-voice-board-single"),
    ).toBeInTheDocument();
  });

  it("offers the two answers: that is me, or not quite me and back to collecting", async () => {
    const version = resultVersion({
      inference: { signature_moves: [] },
      sample_drafts: [
        { subject: "Re: kickoff", body: "The plan holds.", voice_score: 0.9 },
      ],
      guidance: {},
    });
    const onContinue = vi.fn();
    const onRevise = vi.fn();
    withLocale(
      <VoiceResultScene
        loading={false}
        version={version}
        onContinue={onContinue}
        onRevise={onRevise}
      />,
    );

    await userEvent.click(
      screen.getByRole("button", { name: en["ob.conv.voice.revise"] }),
    );
    expect(onRevise).toHaveBeenCalledTimes(1);
    await userEvent.click(screen.getByRole("button", { name: "That is me" }));
    expect(onContinue).toHaveBeenCalledTimes(1);
  });
});

describe("VoiceCollectScene with no AI connected", () => {
  it("says Connect an AI first with the settings link and holds the build press", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(
        async () =>
          new Response(
            JSON.stringify({
              complete: false,
              steps: [
                { step: "ai_models", configured: false, blocking: false },
              ],
            }),
            { status: 200, headers: { "content-type": "application/json" } },
          ),
      ),
    );
    const onBuild = vi.fn();
    collectScene({ canBuild: true, onBuild });

    expect(
      await screen.findByRole("link", { name: en["connectAi.link"] }),
    ).toBeTruthy();
    await userEvent
      .setup()
      .click(
        screen.getByRole("button", { name: en["ob.conv.voice.buildChip"] }),
      );
    expect(onBuild).not.toHaveBeenCalled();
  });
});
