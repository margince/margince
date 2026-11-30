/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { act, cleanup, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { closeAsk, openAsk } from "../lib/urlstate";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { AskFromAddress } from "./askfromaddress";

afterEach(() => {
  cleanup();
  window.location.hash = "";
});

const QUESTION = "How do we prepare a sales review?";

describe("the Ask dialog the address opens", () => {
  it("opens with the question the address carries, and not before", async () => {
    installFetchStub({
      "GET /me": meRoute({ knowledge_corpus: ["read"] }),
      "GET /knowledge/corpora": () => jsonResponse({ items: [] }),
    });
    render(
      <StoryProviders>
        <AskFromAddress />
      </StoryProviders>,
    );
    expect(screen.queryByRole("dialog")).toBeNull();

    act(() => openAsk(QUESTION));

    const dialog = await screen.findByRole("dialog");
    expect(await within(dialog).findByRole("textbox")).toHaveProperty(
      "value",
      QUESTION,
    );
    act(() => closeAsk());
  });
});
