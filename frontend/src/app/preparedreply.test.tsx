// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { en } from "../i18n/en";
import { useChannelReply } from "../lib/channelreply";
import { jsonResponse, render, stubApi } from "../testing/brief.testkit";
import { meFixture, WRITES_RECORDS } from "../testing/mefixture";
import { ChannelReplyHost } from "./channelreplyhost";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const name = en["worklist.verb.draft_follow_up_now"];

function FollowUp() {
  const reply = useChannelReply();
  return reply?.({
    activityId: "proposal",
    entityType: "deal",
    entityId: "offer",
    kind: "email",
    prepared: { label: name, intent: "Ask about the proposal" },
  });
}

// Keep this in its own module so another reply cannot warm the lazy composer.
it("keeps the prepared action visible while the composer loads", async () => {
  const calls = stubApi({
    "GET /me": () => jsonResponse(meFixture({ allow: WRITES_RECORDS })),
  });
  render(
    <ChannelReplyHost>
      <FollowUp />
    </ChannelReplyHost>,
  );
  const action = () => screen.getByRole("button", { name });
  expect(action().getAttribute("aria-disabled")).toBe("true");
  await waitFor(
    () => expect(action().getAttribute("aria-disabled")).not.toBe("true"),
    { timeout: 10000 },
  );
  expect(calls.filter((call) => call.method !== "GET")).toEqual([]);
});
