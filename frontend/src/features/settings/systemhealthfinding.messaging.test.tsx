// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { composeStories } from "@storybook/react-vite";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { translate, type useT } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import {
  businessAccountProgress,
  retainsFailedWork,
} from "../capture/connectors.businesshealth";
import { findingNextStepKey } from "./systemhealth.effect";
import { messagingFinding } from "./systemhealth.fixtures";
import * as stories from "./systemhealthfinding.stories";

const { MessagingTokenRefused, MessagingFilingFailed } =
  composeStories(stories);

afterEach(() => {
  cleanup();
  window.location.hash = "";
});

describe("a messaging account finding", () => {
  it("says what the account lost and who fixes it, in messaging words", async () => {
    render(<MessagingTokenRefused />);
    expect(
      await screen.findByText(
        englishCopy["health.code.messaging_token_refused"],
      ),
    ).toBeTruthy();
    expect(
      screen.getByText(englishCopy["health.effect.messaging"]),
    ).toBeTruthy();
    expect(screen.getByText(englishCopy["health.messagingNext"])).toBeTruthy();
    expect(screen.queryByText(englishCopy["health.inspectMail"])).toBeNull();
  });

  it("sends unfiled messages to Retry on the account's row", async () => {
    render(<MessagingFilingFailed />);
    expect(
      await screen.findByText(englishCopy["health.messagingFilingNext"]),
    ).toBeTruthy();
    expect(screen.queryByText(englishCopy["health.messagingNext"])).toBeNull();
  });

  it("sends a refused credential or permission to the account's row, never to Retry, as the row does", () => {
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

  it("opens the Messaging accounts part of Integrations", async () => {
    const user = userEvent.setup();
    render(<MessagingTokenRefused />);
    await user.click(
      await screen.findByRole("button", {
        name: englishCopy["health.openMessagingAccounts"],
      }),
    );
    expect(window.location.hash).toBe("#/settings/integrations/telegram");
  });
});
