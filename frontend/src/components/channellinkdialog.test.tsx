/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import {
  QueryClient,
  QueryClientProvider,
  useMutation,
} from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../api/schema";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { LinkExistingDialog } from "./channellinkdialog";

type LinkChannelRequest = components["schemas"]["LinkChannelRequest"];

const OFFERED = [
  { slug: "0190-uuid-one", name: "Deal-Example-One" },
  { slug: "0190-uuid-two", name: "Twin" },
  { slug: "0190-uuid-three", name: "Twin" },
  { slug: "C0123ABC", name: "sales" },
  { slug: "C999", name: "c0123abc" },
];

function Harness({
  send,
  provider,
}: Readonly<{
  send: (r: LinkChannelRequest) => void;
  provider?: components["schemas"]["MessengerProvider"];
}>) {
  const link = useMutation({
    mutationFn: async (request: LinkChannelRequest) => {
      send(request);
      return { state: "none" as const };
    },
  });
  return (
    <LinkExistingDialog
      provider={provider}
      open
      onClose={() => {}}
      link={link}
      channels={OFFERED}
    />
  );
}

async function typeAndLink(
  text: string,
  provider?: components["schemas"]["MessengerProvider"],
) {
  const send = vi.fn();
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial="en">
        <Harness send={send} provider={provider} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  const user = userEvent.setup();
  await user.type(
    screen.getByRole("combobox", {
      name: englishCopy["channelLink.channelField"],
    }),
    text,
  );
  await user.click(
    screen.getByRole("button", { name: englishCopy["channelLink.linkCta"] }),
  );
  await waitFor(() => expect(send).toHaveBeenCalled());
  return send.mock.calls[0][0];
}

afterEach(cleanup);

describe("LinkExistingDialog", () => {
  it("sends the offered channel's value when the typed text is its name", async () => {
    expect((await typeAndLink("#deal-example-one")).channel).toBe(
      "0190-uuid-one",
    );
  });

  it("sends other text as typed so the server can resolve it", async () => {
    expect(
      (await typeAndLink("https://chat.example.test/channels/x")).channel,
    ).toBe("https://chat.example.test/channels/x");
  });

  it("sends a name two offered channels share as typed", async () => {
    expect((await typeAndLink("twin")).channel).toBe("twin");
  });

  it("sends an offered channel's value as typed when another channel is named like it", async () => {
    expect((await typeAndLink("C0123ABC")).channel).toBe("C0123ABC");
  });

  it("sends an offered channel's value typed in other letter case when another channel is named like it", async () => {
    expect((await typeAndLink("c0123abc")).channel).toBe("C0123ABC");
  });

  it("links a Slack channel whole, with no conversation to choose", async () => {
    const request = await typeAndLink("#deal-example-one", "slack");
    expect(request).toEqual({
      mode: "existing",
      provider: "slack",
      channel: "0190-uuid-one",
      verbosity: "important",
      summarize_history: true,
    });
    expect(
      screen.queryByRole("combobox", {
        name: englishCopy["channelLink.chooseConversation"],
      }),
    ).toBeNull();
  });
});
