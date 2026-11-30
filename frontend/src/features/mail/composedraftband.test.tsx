/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import { RotateCcw } from "lucide-react";
import { afterEach, expect, it } from "vitest";
import { IconAction } from "../../design-system/iconaction";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { DraftBand, RewriteRow } from "./composedraftband";

afterEach(cleanup);

function inBand(node: React.ReactNode) {
  installFetchStub({ "GET /me": meRoute({}) });
  render(<StoryProviders>{node}</StoryProviders>);
}

it("says the server's template wrote a draft no model touched, and offers no rewrite", async () => {
  inBand(
    <DraftBand
      provenance={{
        ai_generated: false,
        ai_disclosure: null,
        voice_profile_version: null,
        voice_degraded: false,
        generated_by: "deterministic",
      }}
      maturity={undefined}
      reasons={[]}
    />,
  );
  expect(
    await screen.findByText(en["compose.templateDraftTitle"]),
  ).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Polish" })).toBeNull();
});

it("bars Polish while the body holds formatting a rewrite would flatten", () => {
  inBand(
    <RewriteRow
      onRewrite={() => {}}
      disabled={false}
      refusal="Rewrites work on plain text. Remove the formatting and links to use them."
    />,
  );
  expect(
    (screen.getByRole("button", { name: "Polish" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
});

it("keeps a long disclosure whole beside every verb", async () => {
  inBand(
    <DraftBand
      provenance={{
        ai_generated: true,
        ai_disclosure:
          "Drafted with AI assistance from the deal, the last three emails and your writing samples. Check every figure and date before sending.",
        voice_profile_version: 1234,
        voice_degraded: false,
      }}
      maturity="building"
      reasons={[]}
      actions={
        <>
          <RewriteRow onRewrite={() => {}} disabled={false} />
          <IconAction
            label="Discard draft"
            icon={<RotateCcw aria-hidden="true" />}
            onClick={() => {}}
          />
        </>
      }
    />,
  );
  expect(await screen.findByText(/Check every figure/)).toBeTruthy();
});
