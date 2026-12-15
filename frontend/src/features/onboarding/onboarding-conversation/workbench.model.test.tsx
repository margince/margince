// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it } from "vitest";
import { LocaleProvider } from "../../../i18n";
import { meFixture } from "../../../testing/mefixture";
import { useConfiguredModel } from "./workbench";

const PROFILE = {
  name: "Margince",
  kind: "ai",
  state: "configured",
  inference_mode: "cloud",
  providers: ["gemini"],
  configured_models: [
    { tier: "cheap_cloud", provider: "gemini", model: "gemini-3.5-flash" },
  ],
};

function modelFor(
  allow: NonNullable<Parameters<typeof meFixture>[0]>["allow"],
) {
  const client = new QueryClient();
  client.setQueryData(["me"], meFixture({ roles: ["rep"], allow }));
  client.setQueryData(["ai-profile"], PROFILE);
  const wrapper = ({ children }: Readonly<{ children: ReactNode }>) => (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{children}</LocaleProvider>
    </QueryClientProvider>
  );
  return renderHook(() => useConfiguredModel(), { wrapper }).result.current;
}

describe("useConfiguredModel", () => {
  it("names no model for a reader without automation update, even from a cached profile", () => {
    expect(modelFor({})).toBe("");
  });

  it("names the cached model for a reader who may read the profile", () => {
    expect(modelFor({ automation: ["update"] })).toContain(
      "gemini/gemini-3.5-flash",
    );
  });
});
