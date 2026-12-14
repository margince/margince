// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { describe, expect, it } from "vitest";
import {
  businessAccountProgress,
  retainsFailedWork,
} from "../features/capture/connectors.businesshealth";
import { findingNextStepKey } from "../features/settings/systemhealth.effect";
import { messagingFinding } from "../features/settings/systemhealth.fixtures";
import { translate, type useT } from "../i18n";
import { en as englishCopy } from "../i18n/en";

// System health and the account row are two features; only app/ reads both.
describe("System health and a messaging account's row", () => {
  it("send a refused credential or permission to the account's row, never to Retry", () => {
    for (const code of [
      "messaging_token_refused",
      "messaging_permission_missing",
    ]) {
      expect(findingNextStepKey({ ...messagingFinding, code })).toBe(
        "health.messagingNext",
      );
    }
    const say: ReturnType<typeof useT> = (key, params) =>
      translate("en", key, params);
    const zalo = { status: "connected", lastErrorClass: "auth" };
    expect(businessAccountProgress(zalo, say, () => "at")).toContain(
      englishCopy["connectors.business.authErrorReplace"],
    );
    expect(retainsFailedWork(zalo)).toBe(false);
  });
});
