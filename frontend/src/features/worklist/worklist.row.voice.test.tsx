/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { en } from "../../i18n/en";
import { render } from "../../testing/brief.testkit";
import { row } from "./worklist.fixtures";
import type { WorklistItem } from "./worklist.queries";
import { WorklistRow } from "./worklist.row";

afterEach(cleanup);

const promise = row({
  source: "conversation_claim",
  title: "Send the referral list",
  detail: "You get the list by Tuesday.",
});
const QUOTE = "“You get the list by Tuesday.”";

const voiceOf = (text: string) =>
  screen.getByText(text).closest("[data-voice]");

describe("the bubble in a worklist row", () => {
  it("leaves a promise's quoted message out of it at both densities", async () => {
    render(<WorklistRow item={promise} position={1} owner="" />);
    expect(voiceOf("Send the referral list")).not.toBeNull();
    expect(voiceOf(QUOTE)).toBeNull();
    cleanup();

    render(<WorklistRow item={promise} density="compact" owner="" />);
    await userEvent
      .setup()
      .click(screen.getByRole("button", { name: en["brief.row.details"] }));
    await screen.findByRole("region");
    expect(voiceOf(QUOTE)).toBeNull();
  });

  const named: [string, WorklistItem][] = [
    ["Quarterly review", row({ source: "meeting", title: "Quarterly review" })],
    [
      "Prices for 25 licences",
      row({ source: "recipient_suggestion", title: "Prices for 25 licences" }),
    ],
    [
      "Fleet retrofit",
      row({
        source: "brief_item",
        subject: { type: "deal", id: "d-1", label: "Fleet retrofit" },
      }),
    ],
  ];
  it.each(named)(
    "leaves the name or typed subject %s out of it",
    (text, item) => {
      render(<WorklistRow item={item} position={1} owner="" />);
      expect(voiceOf(text)).toBeNull();
    },
  );

  it("keeps a task's typed title in it", () => {
    render(
      <WorklistRow item={row({ title: "Call Ana" })} position={1} owner="" />,
    );
    expect(voiceOf("Call Ana")).not.toBeNull();
  });
});
