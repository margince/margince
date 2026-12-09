/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { act, cleanup, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { hashWithParams } from "../../lib/urlstate";
import { AddChannelDialog } from "./connectors.addchannel";
import { ECHO_WAIT_MS } from "./connectors.addchannel.model";
import {
  CHANNELS_PAGE,
  type FakeServer,
  fakeServer,
  metaNumber,
  mountWith,
  nextButton,
  updateAccount,
} from "./connectors.addchannel.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const EARLIER_REPLY = "2026-03-04T08:00:00Z";
const RECEIVED = "2026-03-04T09:30:00Z";
const FILED = "2026-03-04T09:30:05Z";
const REPLY_RECEIVED = "2026-03-04T09:31:00Z";
const REPLY_SENT = "2026-03-04T09:30:50Z";
// Filed after the step opened, but sent before the test message arrived.
const ECHO_BEFORE_TEST = "2026-03-04T09:29:00Z";
const ARRIVED = new RegExp(
  `^${en["addChannel.echo.arrived"].replace("{time}", ".*")}$`,
);

const number = {
  id: "wa-1",
  displayPhoneNumber: metaNumber.displayPhoneNumber,
  lastEchoAt: EARLIER_REPLY,
};
const oa = { id: "oa-1", displayName: "Demo OA" };

/** The flow resumed on the test message of the account `server` holds. */
function mountOnTestMessage(
  server: FakeServer,
  channel: "whatsapp" | "zalo",
  account: string,
  fakeTimers = false,
) {
  const dials = {
    add_from: "button",
    add_channel: channel,
    add_step: "message",
    add_account: account,
  };
  return mountWith(
    server,
    <AddChannelDialog />,
    fakeTimers ? { advanceTimers: vi.advanceTimersByTime } : undefined,
    hashWithParams(CHANNELS_PAGE, new Map(Object.entries(dials))),
  );
}

/** The test message's list, once the listening has read its baseline. */
async function testMessageList() {
  await screen.findByText(en["addChannel.testTitle"]);
  return screen.getByRole("list", { name: en["addChannel.step.firstMessage"] });
}

async function fileTheTestMessage(
  server: FakeServer,
  provider: "whatsapp" | "zalo",
  poll: () => Promise<unknown>,
) {
  updateAccount(server, provider, {
    lastReceivedAt: RECEIVED,
    lastProcessedAt: FILED,
  });
  await poll();
  await screen.findByText(/^Received .* and filed$/);
}

describe("the reply from the provider's app", () => {
  it("is asked for only once the test message is filed", async () => {
    const server = fakeServer({ whatsapp: [number] });
    const { poll } = mountOnTestMessage(server, "whatsapp", "wa-1");
    const list = await testMessageList();
    expect(
      within(list).queryByText(en["addChannel.echo.title"]),
    ).not.toBeInTheDocument();
    await fileTheTestMessage(server, "whatsapp", poll);
    expect(within(list).getByText(en["addChannel.echo.title"])).toBeVisible();
    expect(
      within(list).getByText(en["addChannel.whatsapp.echoAsk"]),
    ).toBeVisible();
    // An echo older than the step is not the reply it asks for.
    expect(
      within(list).queryByText(/^Reply sent .* and filed$/),
    ).not.toBeInTheDocument();
    // The customer's side is proved, so the reply does not hold the way on.
    expect(nextButton()).toBeEnabled();
  });

  it("is filed once the account reports a newer echo, and the test message keeps its line", async () => {
    const server = fakeServer({ whatsapp: [number] });
    const { poll } = mountOnTestMessage(server, "whatsapp", "wa-1");
    const list = await testMessageList();
    await fileTheTestMessage(server, "whatsapp", poll);
    const testLine = within(list).getByText(/^Received .* and filed$/);
    const testTitle = testLine.textContent;
    // The reply is a delivery of its own, received after the test message.
    updateAccount(server, "whatsapp", {
      lastReceivedAt: REPLY_RECEIVED,
      lastEchoAt: REPLY_SENT,
    });
    await poll();
    expect(
      await within(list).findByText(/^Reply sent .* and filed$/),
    ).toBeVisible();
    expect(
      within(list).getByText(en["addChannel.echo.filedHelp"]),
    ).toBeVisible();
    expect(within(list).getByText(/^Received .* and filed$/).textContent).toBe(
      testTitle,
    );
    expect(within(list).queryByText(en["addChannel.filing"])).toBeNull();
  });

  it("says why no reply came once the wait runs out, and still listens", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const server = fakeServer({ whatsapp: [number] });
    const { poll } = mountOnTestMessage(server, "whatsapp", "wa-1", true);
    const list = await testMessageList();
    await fileTheTestMessage(server, "whatsapp", poll);
    await act(() => vi.advanceTimersByTimeAsync(ECHO_WAIT_MS - 20_000));
    expect(
      within(list).queryByText(en["addChannel.echo.notFiled"]),
    ).not.toBeInTheDocument();
    await act(() => vi.advanceTimersByTimeAsync(20_000));
    expect(
      await within(list).findByText(en["addChannel.echo.notFiled"]),
    ).toBeVisible();
    expect(
      within(list).getByText(en["addChannel.whatsapp.echoMissing"], {
        exact: false,
      }),
    ).toBeVisible();
    expect(nextButton()).toBeEnabled();
    updateAccount(server, "whatsapp", { lastEchoAt: REPLY_SENT });
    await poll();
    expect(
      await within(list).findByText(/^Reply sent .* and filed$/),
    ).toBeVisible();
  });

  it("never takes an echo sent before the test message for the reply", async () => {
    const server = fakeServer({ whatsapp: [number] });
    const { poll } = mountOnTestMessage(server, "whatsapp", "wa-1");
    const list = await testMessageList();
    updateAccount(server, "whatsapp", { lastEchoAt: ECHO_BEFORE_TEST });
    await poll();
    await fileTheTestMessage(server, "whatsapp", poll);
    expect(within(list).getByText(en["addChannel.echo.title"])).toBeVisible();
    expect(
      within(list).queryByText(/^Reply sent .* and filed$/),
    ).not.toBeInTheDocument();
  });

  it("says a message arrived and why it was not filed, without calling it the reply", async () => {
    const server = fakeServer({ whatsapp: [number] });
    const { poll } = mountOnTestMessage(server, "whatsapp", "wa-1");
    const list = await testMessageList();
    await fileTheTestMessage(server, "whatsapp", poll);
    updateAccount(server, "whatsapp", {
      lastReceivedAt: REPLY_RECEIVED,
      lastErrorClass: "provider_error",
    });
    await poll();
    expect(await within(list).findAllByText(ARRIVED)).toHaveLength(1);
    expect(
      within(list).getByText(en["connectors.business.processingError"], {
        exact: false,
      }),
    ).toBeVisible();
    // The test message keeps its own line, filed.
    expect(within(list).getByText(/^Received .* and filed$/)).toBeVisible();
  });

  it("says a message that arrived is still being filed once the wait runs out, not what to turn on", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const server = fakeServer({ whatsapp: [number] });
    const { poll } = mountOnTestMessage(server, "whatsapp", "wa-1", true);
    const list = await testMessageList();
    await fileTheTestMessage(server, "whatsapp", poll);
    updateAccount(server, "whatsapp", { lastReceivedAt: REPLY_RECEIVED });
    await poll();
    await act(() => vi.advanceTimersByTimeAsync(ECHO_WAIT_MS));
    expect(await within(list).findByText(ARRIVED)).toBeVisible();
    expect(within(list).getByText(en["addChannel.filingHelp"])).toBeVisible();
    expect(
      within(list).queryByText(en["addChannel.whatsapp.echoMissing"], {
        exact: false,
      }),
    ).not.toBeInTheDocument();
    updateAccount(server, "whatsapp", {
      lastProcessedAt: REPLY_RECEIVED,
      lastEchoAt: REPLY_SENT,
    });
    await poll();
    expect(
      await within(list).findByText(/^Reply sent .* and filed$/),
    ).toBeVisible();
  });

  it("asks a Zalo OA for its reply in OA Admin and names Zalo's events", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    const server = fakeServer({ zalo: [oa] });
    const { poll } = mountOnTestMessage(server, "zalo", "oa-1", true);
    const list = await testMessageList();
    await fileTheTestMessage(server, "zalo", poll);
    expect(within(list).getByText(en["addChannel.zalo.echoAsk"])).toBeVisible();
    await act(() => vi.advanceTimersByTimeAsync(ECHO_WAIT_MS));
    expect(
      await within(list).findByText(en["addChannel.zalo.echoMissing"], {
        exact: false,
      }),
    ).toBeVisible();
  });
});
