// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { LocaleProvider, useT } from "../../i18n";
import { en } from "../../i18n/en";
import { CORE_LABELS, coreStateText } from "./onboarding-core-label";

function translator() {
  return renderHook(() => useT(), {
    wrapper: ({ children }) => (
      <LocaleProvider initial="en">{children}</LocaleProvider>
    ),
  }).result.current;
}

describe("coreStateText", () => {
  it("says nothing for a resting Core", () => {
    expect(coreStateText("idle", translator())).toBeUndefined();
  });

  it("words every state that is doing something", () => {
    const t = translator();
    expect(coreStateText("ingest", t)).toBe(en["ob.core.ingest"]);
    expect(coreStateText("working", t)).toBe(en["ob.core.working"]);
    expect(coreStateText("warning", t)).toBe(en["ob.core.warning"]);
    expect(coreStateText("error", t)).toBe(en["ob.core.error"]);
    expect(Object.values(CORE_LABELS).filter(Boolean)).toHaveLength(4);
  });
});
