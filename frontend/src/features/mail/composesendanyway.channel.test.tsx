// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { en } from "../../i18n/en";
import { render } from "../../testing/compose.testkit";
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
      en["compose.sendAnyway.channelFinding.unknownPurpose"],
    );
    expect(
      screen.getByText(en["compose.sendAnyway.editChannel"]),
    ).toBeInTheDocument();
    expect(
      screen.queryByText(en["compose.sendAnyway.editOnly"]),
    ).not.toBeInTheDocument();
  });

  it("names the contact for a refusal about the contact", () => {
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
      en["compose.sendAnyway.channelFinding.objected"],
    );
  });
});
