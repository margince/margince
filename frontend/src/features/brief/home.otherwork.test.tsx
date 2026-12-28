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

it.each([
  ["a colleague typed", taskRow("t1", "Send the terms")],
  ["filed from a template", filed()],
  ["a model wrote", filed(["subject", "body"])],
])("gives a task %s the voice for its step and its reason", (_, item) => {
  show({ ...item, why });
  expect(voiceOf("Send the terms")).not.toBeNull();
  expect(voiceOf(why.text)).not.toBeNull();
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

it("shows the deadline of an introduction request", () => {
  show({
    ...taskRow("i1", "Introduce Ana to our finance team"),
    source: "introduction_request",
    due_at: new Date(Date.now() - 2 * 86_400_000).toISOString(),
    overdue: true,
  });
  expect(screen.getByText(/^2 days late, due/)).toBeTruthy();
});

it("quotes a promise's message and leaves a mail's subject plain", () => {
  show({
    ...taskRow("c1", "Send the referral list"),
    source: "conversation_claim",
    detail: "You get the list by Tuesday.",
  });
  expect(voiceOf("Send the referral list")).not.toBeNull();
  expect(voiceOf("“You get the list by Tuesday.”")).toBeNull();
  cleanup();
  show({
    ...taskRow("m1", "Prices for 25 licences"),
    source: "customer_waiting",
    category: "customer_waiting",
    why,
  });
  expect(voiceOf("Prices for 25 licences")).toBeNull();
  expect(voiceOf(why.text)).not.toBeNull();
});

it("gives the voice to an approval's reason", () => {
  show({
    ...taskRow("a1", "Move the deal"),
    source: "approval",
    category: "decisions",
    why,
  });
  expect(voiceOf(why.text)).not.toBeNull();
});
