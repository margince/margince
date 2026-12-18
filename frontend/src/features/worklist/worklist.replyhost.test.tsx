// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// The worklist's reply controls against a hosted composer that only records
// what it is handed. A send must refresh the queue, which the composer does not
// poll, and closing the follow-up composer must put it away.

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import {
  type ChannelReplyProps,
  ChannelReplyProvider,
  type HostedComposeProps,
} from "../../lib/channelreply";
import { worklistKey } from "../../lib/workkeys";
import { row } from "./worklist.fixtures";
import { WaitingReply } from "./worklist.reply";

afterEach(cleanup);

const CONTACT = "01a05500-0000-7000-8000-0000000000d2";

function host() {
  const replies: ChannelReplyProps[] = [];
  const composes: HostedComposeProps[] = [];
  const composer = {
    reply: (props: ChannelReplyProps) => {
      replies.push(props);
      return <span>hosted reply</span>;
    },
    relink: () => null,
    compose: (props: HostedComposeProps) => {
      composes.push(props);
      return <span>hosted composer</span>;
    },
  };
  return { composer, replies, composes };
}

function renderReply(item: ReturnType<typeof row>) {
  const { composer, replies, composes } = host();
  const client = new QueryClient();
  const invalidate = vi.spyOn(client, "invalidateQueries");
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ChannelReplyProvider composer={composer}>
          <WaitingReply item={item} to={{ type: "contact", id: CONTACT }} />
        </ChannelReplyProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return { replies, composes, invalidate };
}

describe("the worklist's hosted reply", () => {
  it("refreshes the queue once the reply went", () => {
    const { replies, invalidate } = renderReply(
      row({
        id: "01a05500-0000-7000-8000-0000000000d1",
        source: "customer_waiting",
        actions: ["open", "reply"],
        subject: { type: "contact", id: CONTACT },
      }),
    );

    const reply = replies.at(-1);
    expect(reply?.activityId).toBe("01a05500-0000-7000-8000-0000000000d1");
    act(() => reply?.onSent?.());
    expect(invalidate).toHaveBeenCalledWith({ queryKey: worklistKey });
  });

  it("opens a meeting follow-up, refreshes on send and closes", async () => {
    const user = userEvent.setup();
    const { composes, invalidate } = renderReply(
      row({
        id: "01a05500-0000-7000-8000-0000000000d3",
        source: "meeting_follow_up",
        move: { action: "draft_email", intent: "new_email" },
        title: "Pricing review",
        contact: { id: CONTACT, label: "A buyer" },
      }),
    );

    await user.click(
      screen.getByRole("button", {
        name: en["compose.newEmail"],
      }),
    );
    const opened = composes.at(-1);
    expect(opened?.entityId).toBe(CONTACT);
    expect(screen.getByText("hosted composer")).not.toBeNull();

    act(() => opened?.onSent?.("sent"));
    expect(invalidate).toHaveBeenCalledWith({ queryKey: worklistKey });

    act(() => opened?.onClose());
    expect(screen.queryByText("hosted composer")).toBeNull();
  });
});
