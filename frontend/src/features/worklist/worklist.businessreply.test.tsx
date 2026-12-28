/** @vitest-environment happy-dom */
import { cleanup, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { takesPress } from "../../design-system/pressable";
import { en as englishCopy } from "../../i18n/en";
import { render, stubRoutes } from "../../testing/compose.testkit";
import type { WorklistItem } from "./worklist.queries";
import { WorklistRow } from "./worklist.row";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type Offer = NonNullable<NonNullable<WorklistItem["business_reply"]>["reply"]>;

function replyTask(reply?: Offer): WorklistItem {
  return {
    occurred_precision: "instant",
    source: "task",
    id: "reply-task",
    title: "Reply to customer message",
    task_type: "reply",
    consequence: "buyer_waits",
    category: "tasks",
    level: 4,
    because: [],
    actions: ["open", "complete"],
    subject: { type: "contact", id: "p-1", label: "Dana Buyer" },
    business_reply: {
      provider: "telegram",
      account: "Sales desk",
      received_at: "2026-11-30T09:15:00Z",
      thread_key: "telegram:biz:880001:990001",
      preview: "Can we move the delivery to Thursday?",
      reply,
    },
  };
}

describe("the reply task of a linked business chat", () => {
  it("offers Reply where the server offers one", async () => {
    stubRoutes();
    render(<WorklistRow owner="" item={replyTask({ anchor_id: "a-chat" })} />);

    const reply = await screen.findByRole("button", { name: "Reply" });
    expect(takesPress(reply)).toBe(true);
  });

  it("keeps Reply, disabled with the reason, where the window has closed", async () => {
    stubRoutes();
    render(
      <WorklistRow
        owner=""
        item={replyTask({ anchor_id: "a-chat", refusal: "window_closed" })}
      />,
    );

    const reply = await screen.findByRole("button", { name: "Reply" });
    expect(reply.getAttribute("aria-disabled")).toBe("true");
    expect(
      screen.getByText(englishCopy["compose.businessReply.window_closed"]),
    ).toBeTruthy();
  });

  it("offers no Reply on an account the server offers none for", async () => {
    stubRoutes();
    // The offered row beside it settles the lazy Reply. Its absence on the
    // other row is then a fact, not a load still in flight.
    render(
      <>
        <WorklistRow owner="" item={replyTask({ anchor_id: "a-chat" })} />
        <WorklistRow owner="" item={{ ...replyTask(), id: "no-offer" }} />
      </>,
    );

    await screen.findByRole("button", { name: "Reply" });
    expect(screen.getAllByRole("button", { name: "Reply" })).toHaveLength(1);
  });
});
