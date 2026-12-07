// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MessageCircle } from "lucide-react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { Button } from "../../design-system/atoms";
import { ProviderList } from "../../design-system/providerrow";
import { ToastProvider, ToastRegion } from "../../design-system/toast";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { ProblemError } from "../../lib/problem";
import { meFixture } from "../../testing/mefixture";
import {
  CaptureButton,
  ChannelSetUpRow,
  ChannelUnavailableRow,
  ChannelWithheldPanel,
  readerFields,
  useCaptureFocus,
  useCaptureToggle,
  useEventRetry,
} from "./connectors.channelrows";

const accountsKey = ["business-accounts", "whatsapp"] as const;
const refusal = "The provider is not answering right now.";

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

/** Answers /me at once, or when the returned `answerMe` is called; records
 *  every write and answers it with `write`. */
function installServer(
  options: { holdMe?: boolean; write?: () => Response } = {},
) {
  const writes: { method: string; path: string; body: unknown }[] = [];
  let answerMe: () => void = () => {};
  const me = new Promise<void>((resolve) => {
    answerMe = resolve;
  });
  if (!options.holdMe) answerMe();
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname;
      if (path.endsWith("/me")) {
        await me;
        return json(meFixture({ allow: { channel_connection: ["read"] } }));
      }
      const text = await request.text();
      writes.push({
        method: request.method,
        path,
        body: text ? JSON.parse(text) : undefined,
      });
      return options.write?.() ?? json({});
    }),
  );
  return { writes, answerMe };
}

function mount(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  client.setQueryData(accountsKey, { data: [] });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ToastProvider>
          {ui}
          <ToastRegion />
        </ToastProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return { client, user: userEvent.setup() };
}

function refused() {
  return json(
    {
      status: 502,
      code: "channel_provider_rejected",
      title: "Bad Gateway",
      detail: refusal,
    },
    502,
  );
}

async function expectDangerToast(text: string) {
  const said = await screen.findByText(text);
  expect(said.closest("output")?.querySelector(".toast-dot-danger")).not.toBe(
    null,
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("a channel with nothing connected", () => {
  const name = "WhatsApp number";
  const setUpLabel = en["connectors.channel.setUpLabel"].replace(
    "{channel}",
    name,
  );

  function mountRow(props: { onSetUp?: () => void; lockedBy?: string }) {
    installServer();
    return mount(
      <ProviderList>
        <ChannelSetUpRow
          mark={<MessageCircle />}
          name={name}
          facts="Connect the number customers write to."
          {...props}
        />
      </ProviderList>,
    );
  }

  it("says it is not set up and opens its setup from Set up", async () => {
    const onSetUp = vi.fn();
    const { user } = mountRow({ onSetUp });
    expect(screen.getByRole("heading", { name })).toBeVisible();
    expect(screen.getByText(en["connectors.tile.notSetUp"])).toBeVisible();
    const setUp = screen.getByRole("button", { name: setUpLabel });
    expect(setUp).toHaveTextContent(en["connectors.channel.setUp"]);
    expect(setUp).toHaveAttribute("aria-haspopup", "dialog");
    await user.click(setUp);
    expect(onSetUp).toHaveBeenCalledTimes(1);
  });

  it("holds Set up and says why while an earlier step is missing", () => {
    const why = en["connectors.channel.businessLocked"];
    mountRow({ lockedBy: why });
    const setUp = screen.getByRole("button", { name: setUpLabel });
    expect(setUp).toBeDisabled();
    expect(setUp).toHaveAccessibleDescription(why);
  });

  it("says why Set up is held on the row too, where no hover is needed", () => {
    const why = en["connectors.channel.businessLocked"];
    mountRow({ lockedBy: why });
    const row = screen.getByRole("heading", { name }).closest(".provider-row");
    expect(row?.querySelector(".provider-row-reason")).toHaveTextContent(why);
  });

  it("draws no reason line on a row whose Set up is open", () => {
    mountRow({ onSetUp: vi.fn() });
    const row = screen.getByRole("heading", { name }).closest(".provider-row");
    expect(row?.querySelector(".provider-row-reason")).toBeNull();
  });

  it("offers no Set up to a reader who may look but not add", () => {
    mountRow({});
    expect(screen.getByText(en["connectors.tile.notSetUp"])).toBeVisible();
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });
});

it("says a channel the installation does not serve is not available, with no verb", () => {
  installServer();
  mount(
    <ProviderList>
      <ChannelUnavailableRow mark={<MessageCircle />} name="Official Account" />
    </ProviderList>,
  );
  expect(
    screen.getByRole("heading", { name: "Official Account" }),
  ).toBeVisible();
  expect(screen.getByText(en["connectors.channel.unavailable"])).toBeVisible();
  expect(
    screen.getByText(en["connectors.channel.unavailableReason"]),
  ).toBeVisible();
  expect(screen.queryByRole("button")).not.toBeInTheDocument();
});

it("keeps the rows a withheld channel holds under their own gate", async () => {
  installServer();
  mount(
    <ChannelWithheldPanel
      title="WhatsApp Business"
      intro="Customers write to your WhatsApp number."
    >
      <ChannelUnavailableRow mark={<MessageCircle />} name="Meta app" />
    </ChannelWithheldPanel>,
  );
  expect(
    await screen.findByText(en["connectors.channel.withheld"]),
  ).toBeVisible();
  expect(screen.getByRole("heading", { name: "Meta app" })).toBeVisible();
});

it("names who sees a withheld channel only once the session has loaded", async () => {
  const server = installServer({ holdMe: true });
  mount(
    <ChannelWithheldPanel
      title="WhatsApp Business"
      intro="Customers write to your WhatsApp number."
    />,
  );
  expect(
    screen.getByRole("heading", { name: "WhatsApp Business" }),
  ).toBeVisible();
  expect(screen.getByRole("status")).toHaveAttribute("aria-busy", "true");
  expect(
    screen.getByText("Customers write to your WhatsApp number."),
  ).toBeVisible();
  expect(
    screen.queryByText(en["connectors.channel.withheld"]),
  ).not.toBeInTheDocument();
  server.answerMe();
  expect(
    await screen.findByText(en["connectors.channel.withheld"]),
  ).toBeVisible();
});

function CaptureHarness({ id }: Readonly<{ id: string }>) {
  const toggle = useCaptureToggle(accountsKey);
  return (
    <>
      <CaptureButton toggle={toggle} id={id} enabled />
      <CaptureButton toggle={toggle} id={id} enabled={false} />
    </>
  );
}

describe("pausing and resuming capture", () => {
  it.each([
    [en["connectors.capture.resume"], true, en["connectors.capture.resumed"]],
    [en["connectors.capture.pause"], false, en["connectors.capture.paused"]],
  ])("%s sends enabled %s and confirms it", async (verb, enabled, toast) => {
    const server = installServer();
    const { client, user } = mount(<CaptureHarness id="wa-demo" />);
    await user.click(screen.getByRole("button", { name: verb }));
    expect(await screen.findByText(toast)).toBeVisible();
    expect(server.writes).toEqual([
      {
        method: "PATCH",
        path: "/v1/channel-connections/wa-demo/capture",
        body: { enabled },
      },
    ]);
    expect(client.getQueryState(accountsKey)?.isInvalidated).toBe(true);
  });

  it("shows a refused change as a danger message", async () => {
    installServer({ write: refused });
    const { user } = mount(<CaptureHarness id="wa-demo" />);
    await user.click(
      screen.getByRole("button", { name: en["connectors.capture.pause"] }),
    );
    await expectDangerToast(refusal);
    expect(
      screen.queryByText(en["connectors.capture.paused"]),
    ).not.toBeInTheDocument();
  });
});

describe("a confirmed capture change in the cached list", () => {
  function seed(client: QueryClient, refusedRead: boolean) {
    client.setQueryData(accountsKey, {
      data: [{ id: "wa-demo", captureEnabled: true }],
    });
    if (refusedRead)
      client
        .getQueryCache()
        .find({ queryKey: accountsKey })
        ?.setState({
          status: "error",
          error: new ProblemError({ status: 403, title: "Forbidden" }),
        });
  }

  it("writes the change the server confirmed into its row", async () => {
    installServer();
    const { client, user } = mount(<CaptureHarness id="wa-demo" />);
    seed(client, false);
    await user.click(
      screen.getByRole("button", { name: en["connectors.capture.pause"] }),
    );
    await waitFor(() =>
      expect(client.getQueryData(accountsKey)).toEqual({
        data: [{ id: "wa-demo", captureEnabled: false }],
      }),
    );
  });

  it("leaves a list the server refused as refused", async () => {
    installServer();
    const { client, user } = mount(<CaptureHarness id="wa-demo" />);
    seed(client, true);
    await user.click(
      screen.getByRole("button", { name: en["connectors.capture.pause"] }),
    );
    // The write ends by marking the list stale, refused or not.
    await waitFor(() =>
      expect(client.getQueryState(accountsKey)?.isInvalidated).toBe(true),
    );
    expect(client.getQueryState(accountsKey)?.status).toBe("error");
    expect(client.getQueryData(accountsKey)).toEqual({
      data: [{ id: "wa-demo", captureEnabled: true }],
    });
  });
});

function TwoRowsHarness({ failed }: Readonly<{ failed: () => void }>) {
  const toggle = useCaptureToggle(accountsKey);
  const focus = {
    resume: { current: null },
    pressed: () => {},
    failed,
  };
  return (
    <>
      <span>
        <CaptureButton
          toggle={toggle}
          id="wa-a"
          enabled={false}
          focus={focus}
        />
      </span>
      <span>
        <CaptureButton toggle={toggle} id="wa-b" enabled={false} />
      </span>
    </>
  );
}

it("runs a refused press's own failure handler after a later press started", async () => {
  let refuseA: () => void = () => {};
  const heldA = new Promise<void>((resolve) => {
    refuseA = resolve;
  });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname;
      if (path.endsWith("/me"))
        return json(meFixture({ allow: { channel_connection: ["read"] } }));
      if (path.includes("wa-a")) {
        await heldA;
        return refused();
      }
      return json({});
    }),
  );
  const failed = vi.fn();
  const { user } = mount(<TwoRowsHarness failed={failed} />);
  const [pauseA, pauseB] = screen.getAllByRole("button", {
    name: en["connectors.capture.pause"],
  });
  await user.click(pauseA);
  await user.click(pauseB);
  refuseA();
  await expectDangerToast(refusal);
  expect(failed).toHaveBeenCalledTimes(1);
});

it("writes a reader change's team only when the change sent one", () => {
  const changed = { mailVisibility: "shared", readerTeamId: "team-a" };
  expect(readerFields(changed, undefined)).toStrictEqual({
    mailVisibility: "shared",
  });
  expect(readerFields(changed, "team-a")).toStrictEqual(changed);
});

function FocusHarness({
  capturing,
  label,
}: Readonly<{ capturing: boolean; label: string }>) {
  const { row, focus } = useCaptureFocus(capturing, label);
  return (
    <div ref={row}>
      {!capturing && (
        <button type="button" ref={focus.resume} onClick={focus.pressed}>
          Resume
        </button>
      )}
      <button type="button" aria-label={label} />
    </div>
  );
}

it("hands focus to the menu after Resume even when a poll renamed the row first", async () => {
  const user = userEvent.setup();
  const view = render(<FocusHarness capturing={false} label="Actions for A" />);
  await user.click(screen.getByRole("button", { name: "Resume" }));
  view.rerender(<FocusHarness capturing={false} label="Actions for B" />);
  view.rerender(<FocusHarness capturing label="Actions for B" />);
  expect(screen.getByRole("button", { name: "Actions for B" })).toHaveFocus();
});

function RetryHarness({ id }: Readonly<{ id: string }>) {
  const retry = useEventRetry(accountsKey);
  return (
    <Button onClick={() => retry.mutate(id)}>
      {en["connectors.business.retryEvents"]}
    </Button>
  );
}

describe("retrying failed events", () => {
  it.each([
    { count: 1, message: /^Queued 1 retained event for another attempt\./ },
    { count: 2, message: /^Queued 2 retained events for another attempt\./ },
  ])(
    "posts the retry and says $count with the right word",
    async ({ count, message }) => {
      const server = installServer({
        write: () => json({ retried: count }),
      });
      const { client, user } = mount(<RetryHarness id="oa-demo" />);
      await user.click(
        screen.getByRole("button", {
          name: en["connectors.business.retryEvents"],
        }),
      );
      expect(await screen.findByText(message)).toBeVisible();
      expect(server.writes).toEqual([
        {
          method: "POST",
          path: "/v1/channel-connections/oa-demo/retry",
          body: undefined,
        },
      ]);
      await waitFor(() =>
        expect(client.getQueryState(accountsKey)?.isInvalidated).toBe(true),
      );
    },
  );

  it("shows a refused retry as a danger message", async () => {
    installServer({ write: refused });
    const { user } = mount(<RetryHarness id="oa-demo" />);
    await user.click(
      screen.getByRole("button", {
        name: en["connectors.business.retryEvents"],
      }),
    );
    await expectDangerToast(refusal);
  });
});
