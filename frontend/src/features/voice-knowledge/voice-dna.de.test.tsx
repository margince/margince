/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { de } from "../../i18n/de";
import { meFixture } from "../../testing/mefixture";
import { candidateVersion } from "../../testing/voice-candidate";
import {
  emptyPage,
  fileInput,
  jsonResponse,
  PROFILE,
  SOURCE,
  SUMMARY,
  VOICE_EDITOR,
} from "../../testing/voice-dna.testkit";
import { VoiceDnaCard } from "./voice-dna";

// The Voice DNA card in German, step by step. What it says at each step is
// what a member reads, so it is read in the catalog the app ships.

type Script = Readonly<{
  build?: Readonly<{ status: string; detail?: string }>;
  versions?: readonly unknown[];
}>;

// The voice endpoints as a lifecycle: what the card shows depends on what the
// step before it did. Every write is kept so a press is counted at the wire.
function stubVoice(script: Script) {
  const writes: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname.replace(/^\/v1/, "");
      if (request.method !== "GET") writes.push(`${request.method} ${path}`);
      if (path === "/me")
        return jsonResponse(meFixture({ allow: VOICE_EDITOR }));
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
        return jsonResponse({
          data: script.versions ?? [],
          page: emptyPage.page,
        });
      }
      if (path === "/voice-profiles/vp-1/builds") {
        return jsonResponse({ id: "vb-1", status: "queued" }, 201);
      }
      if (path === "/voice-profiles/vp-1/builds/vb-1") {
        const failed = script.build?.status === "failed";
        return jsonResponse({
          id: "vb-1",
          status: script.build?.status ?? "running",
          status_code: failed ? "model_unavailable" : null,
          status_detail: script.build?.detail ?? null,
        });
      }
      return jsonResponse(emptyPage);
    }),
  );
  return writes;
}

function renderCard() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="de">
        <VoiceDnaCard />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

const buildButton = () => screen.findByRole("button", { name: /Voice DNA/ });

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("the Voice DNA card, in German", () => {
  it("says what to hand over where the file control is", async () => {
    stubVoice({});
    renderCard();

    expect(await screen.findByText("Die besten Proben")).toBeVisible();
    expect(fileInput()).toHaveAttribute(
      "accept",
      ".txt,.md,.vtt,.srt,.json,.pdf,.docx",
    );
  });

  it("says in words that a build is running, and takes no second press", async () => {
    const user = userEvent.setup();
    const writes = stubVoice({ build: { status: "running" } });
    renderCard();

    const build = await buildButton();
    await user.click(build);

    expect(await screen.findByText(/wird aufgebaut/)).toBeVisible();
    expect(screen.getByText(/Seite verlässt/)).toBeVisible();
    expect(build).toHaveAttribute("aria-busy", "true");
    expect(build).not.toHaveAttribute("disabled");
    await user.click(build);
    await user.click(build);
    expect(writes.filter((write) => write.endsWith("/builds"))).toHaveLength(1);
  });

  it("names the cause a failed build carries, in the server's own sentence", async () => {
    const user = userEvent.setup();
    stubVoice({
      build: {
        status: "failed",
        detail:
          "Unser KI-Anbieter hat den Aufruf abgelehnt: Das Konto dahinter ist ohne Budget.",
      },
    });
    renderCard();

    await user.click(await buildButton());

    expect(await screen.findByText(/ohne Budget/)).toBeVisible();
  });

  it("applies the version a reader chooses, as a write against that version", async () => {
    const user = userEvent.setup();
    const writes = stubVoice({ versions: [candidateVersion([])] });
    renderCard();

    await user.click(
      await screen.findByRole("button", { name: de["voice.candidate.apply"] }),
    );

    await waitFor(() =>
      expect(writes).toContain("POST /voice-profiles/vp-1/versions/1/apply"),
    );
  });
});
