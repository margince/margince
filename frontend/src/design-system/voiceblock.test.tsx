// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { Voice } from "./voice";
import { VoiceBlock } from "./voiceblock";

afterEach(cleanup);

describe("VoiceBlock", () => {
  it("reads as label, bubble, then meta line", () => {
    const { container } = render(
      <VoiceBlock label="Why" meta="Email · 2 Dec">
        <Voice inline>Anna asked for the depot plan twice</Voice>
      </VoiceBlock>,
    );
    expect(
      [...(container.firstElementChild?.children ?? [])].map((part) =>
        part.textContent?.replace(/\s/g, " "),
      ),
    ).toEqual(["Why", "Anna asked for the depot plan twice", "Email · 2 Dec"]);
  });

  it("draws no empty part for a label or a meta line that is not there", () => {
    const { container } = render(
      <VoiceBlock>
        <Voice inline>Ask for the signed scope</Voice>
      </VoiceBlock>,
    );
    expect(container.firstElementChild?.children).toHaveLength(1);
  });

  it("holds spans alone when it is one, so it is valid in a link", () => {
    render(
      <a href="#deal">
        <VoiceBlock as="span" label="Northwind" meta="Due 4 Dec">
          <Voice inline>Ask for the signed scope</Voice>
        </VoiceBlock>
      </a>,
    );
    expect(screen.getByRole("link").querySelector("div, p")).toBeNull();
  });

  it("is a list of its items", () => {
    render(
      <VoiceBlock as="ul">
        <VoiceBlock as="li">
          <Voice inline>One</Voice>
        </VoiceBlock>
        <VoiceBlock as="li">
          <Voice inline>Two</Voice>
        </VoiceBlock>
      </VoiceBlock>,
    );
    expect(screen.getByRole("list").children).toHaveLength(2);
    expect(screen.getAllByRole("listitem")).toHaveLength(2);
  });
});
