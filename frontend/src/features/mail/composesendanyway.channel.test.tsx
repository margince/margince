// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { render } from "./compose.testkit";
import type { InlineReview } from "./composeinlinereview";
import { SendAnywayRows } from "./composesendanyway";

// A refused channel reply names no address and has no recipient field, so its
// warning names the contact and asks only for an edit.

type CommunicationReview = components["schemas"]["CommunicationReview"];

const channelReview: CommunicationReview = {
  id: "r-1",
  state: "needs_repair",
  reason_code: "unknown_purpose",
  refusals: [{ address: "", reason_code: "unknown_purpose" }],
  warning: { version: "override-v2", text: "The send check still blocks it." },
};

const shown: InlineReview = {
  refusal: null,
  shown: true,
  review: channelReview,
  unreviewed: false,
  loading: false,
  loadFailed: false,
  retryLoad: () => {},
  canSendAnyway: false,
  confirm: () => {},
  pending: false,
  sending: false,
  changed: false,
  failed: false,
};

afterEach(cleanup);

describe("a refused channel reply", () => {
  it("names the contact, not an empty address, and asks for an edit only", () => {
    render(
      <SendAnywayRows
        isChannelReply
        state={shown}
        explanation=""
        onExplanationChange={() => {}}
      />,
    );

    expect(document.querySelector(".callout-title")).toHaveTextContent(
      "This message names no purpose the check knows for this contact.",
    );
    expect(
      screen.getByText("Edit the message to send it."),
    ).toBeInTheDocument();
    expect(screen.queryByText(/remove this recipient/)).not.toBeInTheDocument();
  });

  it("starts a sentence that leads with the contact with a capital", () => {
    render(
      <SendAnywayRows
        isChannelReply
        state={{
          ...shown,
          review: {
            ...channelReview,
            refusals: [{ address: "", reason_code: "marketing_objection" }],
          },
        }}
        explanation=""
        onExplanationChange={() => {}}
      />,
    );

    expect(document.querySelector(".callout-title")).toHaveTextContent(
      "This contact objected to marketing.",
    );
  });
});
