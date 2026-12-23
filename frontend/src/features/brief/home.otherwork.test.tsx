/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { taskRow } from "../../testing/home.fixtures";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { OtherRow } from "./home.otherwork";

type Item = components["schemas"]["WorklistItem"];
type Parts = NonNullable<Item["system_display"]>["generated_parts"];

const why = { text: "Alice asked for the terms on Friday." };

beforeEach(() => {
  installFetchStub({ "GET /me": meRoute({ activity: ["read", "update"] }) });
});
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const show = (item: Item) =>
  render(
    <StoryProviders>
      <OtherRow item={item} onHold={() => {}} />
    </StoryProviders>,
  );
const filed = (generated_parts?: Parts): Item => ({
  ...taskRow("t1", "Send the terms"),
  why,
  system_display: { locale: "en", subject_by_system: true, generated_parts },
});
const voiceOf = (text: string) =>
  screen.getByText(text).closest("[data-voice]");

it("sets a task filed from a template as plain text", () => {
  show(filed());
  expect(voiceOf("Send the terms")).toBeNull();
  expect(voiceOf(why.text)).toBeNull();
});

it("gives the voice to the parts of a task a model wrote", () => {
  show(filed(["body"]));
  expect(voiceOf("Send the terms")).toBeNull();
  expect(voiceOf(why.text)).not.toBeNull();
  cleanup();
  show(filed(["subject"]));
  expect(voiceOf("Send the terms")).not.toBeNull();
  expect(voiceOf(why.text)).toBeNull();
});

it("gives the voice to the review's reason on a lead owed a reply", () => {
  show({
    ...taskRow("l1", "Weber GmbH"),
    source: "lead_response",
    category: "leads",
    detail: "The buyer asked for a quote.",
  });
  expect(voiceOf("The buyer asked for a quote.")).not.toBeNull();
});

it("keeps the voice on an approval's reason, whose writer the server does not name", () => {
  show({
    ...taskRow("a1", "Move the deal"),
    source: "approval",
    category: "decisions",
    why,
  });
  expect(voiceOf(why.text)).not.toBeNull();
});
