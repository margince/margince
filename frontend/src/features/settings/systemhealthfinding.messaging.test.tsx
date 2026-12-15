// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { composeStories } from "@storybook/react-vite";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import * as stories from "./systemhealthfinding.stories";

const { MessagingTokenRefused, MessagingTokenExpiring, MessagingFilingFailed } =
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

  it("says an ending number still works until Meta ends its access", async () => {
    render(<MessagingTokenExpiring />);
    expect(
      await screen.findByText(
        englishCopy["health.code.messaging_token_expiring"],
      ),
    ).toBeTruthy();
    expect(
      screen.getByText(englishCopy["health.effect.messagingExpiring"]),
    ).toBeTruthy();
  });

  it("sends unfiled messages to Retry on the account's row", async () => {
    render(<MessagingFilingFailed />);
    expect(
      await screen.findByText(englishCopy["health.messagingFilingNext"]),
    ).toBeTruthy();
    expect(screen.queryByText(englishCopy["health.messagingNext"])).toBeNull();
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
