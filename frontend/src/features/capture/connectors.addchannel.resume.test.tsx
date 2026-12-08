/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { cleanup, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { hashWithParams } from "../../lib/urlstate";
import { AddChannelDialog } from "./connectors.addchannel";
import { useFlowAddress } from "./connectors.addchannel.address";
import {
  button,
  CHANNELS_PAGE,
  copy,
  type FakeServer,
  fakeServer,
  findButton,
  metaNumber,
  mountWith,
  updateAccount,
  WEBHOOK,
} from "./connectors.addchannel.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const number = {
  id: "wa-1",
  displayPhoneNumber: metaNumber.displayPhoneNumber,
  webhookUrl: `${WEBHOOK}/whatsapp`,
};

function pageAt(dials: Record<string, string>) {
  return hashWithParams(CHANNELS_PAGE, new Map(Object.entries(dials)));
}

/** The page's own Add customer channel button, beside the flow it opens. */
function Page() {
  const flow = useFlowAddress();
  return (
    <>
      <button type="button" onClick={() => flow.open("button")}>
        {en["addChannel.open"]}
      </button>
      <AddChannelDialog />
    </>
  );
}

function mountAt(server: FakeServer, dials: Record<string, string>) {
  return mountWith(server, <Page />, undefined, pageAt(dials));
}

function trailState(title: string) {
  const trail = screen.getByRole("list", { name: en["addChannel.progress"] });
  const step = within(trail)
    .getAllByRole("listitem")
    .find((item) => item.textContent?.includes(title));
  if (step?.getAttribute("aria-current") === "step") return "current";
  return step?.textContent?.includes(en["checklist.stepDone"])
    ? "done"
    : "open";
}

const ON_WEBHOOK = {
  add_from: "button",
  add_channel: "whatsapp",
  add_step: "webhook",
  add_account: "wa-1",
};

describe("a flow the address names", () => {
  it("opens a reload on the webhook of the number it connected, and ticks Meta's check", async () => {
    const server = fakeServer({ whatsapp: [number] });
    const { user, poll } = mountAt(server, ON_WEBHOOK);
    expect(
      await screen.findByRole("textbox", {
        name: en["connectors.business.callbackUrl"],
      }),
    ).toHaveTextContent(`${WEBHOOK}/whatsapp`);
    // The connect's answer is gone after a reload, so the token is asked for.
    await user.click(button("connectors.business.showVerifyToken"));
    expect(
      await screen.findByRole("textbox", {
        name: en["connectors.business.verifyToken"],
      }),
    ).toHaveTextContent("demo-verification-again");
    expect(
      screen.getByText(en["addChannel.whatsapp.waitVerify"]),
    ).toBeVisible();
    updateAccount(server, "whatsapp", {
      webhookVerifiedAt: "2026-03-04T09:30:00Z",
    });
    await poll();
    expect(
      await screen.findByText(/^Meta verified the Callback URL /),
    ).toBeVisible();
    expect(
      screen.queryByText(en["addChannel.whatsapp.waitVerify"]),
    ).not.toBeInTheDocument();
  });

  it("keeps its place on a close, so opening it again resumes the number", async () => {
    const { user } = mountAt(fakeServer({ whatsapp: [number] }), ON_WEBHOOK);
    await findButton("connectors.business.showVerifyToken");
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: en["common.close"],
      }),
    );
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
    expect(globalThis.location.hash).not.toContain("add_from");
    await user.click(button("addChannel.open"));
    expect(
      await findButton("connectors.business.showVerifyToken"),
    ).toBeVisible();
    expect(trailState(en["addChannel.step.webhook"])).toBe("current");
  });

  it("resumes a number Meta connected on its test message, past the webhook", async () => {
    const { user } = mountAt(fakeServer({ whatsapp: [number] }), {
      ...ON_WEBHOOK,
      add_step: "message",
      add_via: "meta",
    });
    expect(
      await screen.findByText(
        copy("addChannel.whatsapp.signupDone", {
          number: metaNumber.displayPhoneNumber,
        }),
      ),
    ).toBeVisible();
    expect(trailState(en["addChannel.step.webhook"])).toBe("done");
    await user.click(button("addChannel.back"));
    expect(trailState(en["addChannel.step.connect"])).toBe("current");
    expect(
      screen.queryByRole("textbox", {
        name: en["connectors.business.callbackUrl"],
      }),
    ).not.toBeInTheDocument();
  });

  it("starts the connect again when the number it names is gone", async () => {
    mountAt(fakeServer({ meta: { configured: true, config_id: "cfg" } }), {
      ...ON_WEBHOOK,
    });
    expect(await findButton("connectors.whatsapp.signup")).toBeVisible();
  });
});

describe("Zalo's webhook check", () => {
  const ON_ZALO_WEBHOOK = {
    add_from: "button",
    add_channel: "zalo",
    add_step: "webhook",
  };

  it("ticks only a check newer than the step's opening", async () => {
    const server = fakeServer({ zaloReachedAt: "2026-03-04T09:00:00Z" });
    const { poll } = mountAt(server, ON_ZALO_WEBHOOK);
    // The URL comes with the first read, which sets the step's baseline.
    expect(await screen.findByText(`${WEBHOOK}/zalo-oa`)).toBeVisible();
    expect(screen.getByText(en["addChannel.zalo.waitReach"])).toBeVisible();
    server.zaloReachedAt = "2026-03-04T09:30:00Z";
    await poll();
    expect(await screen.findByText(/^Zalo reached the webhook /)).toBeVisible();
  });

  it("waits while no check has reached it at all", async () => {
    const { poll } = mountAt(fakeServer(), ON_ZALO_WEBHOOK);
    expect(await screen.findByText(`${WEBHOOK}/zalo-oa`)).toBeVisible();
    await poll();
    expect(screen.getByText(en["addChannel.zalo.waitReach"])).toBeVisible();
    expect(screen.queryByText(/^Zalo reached the webhook /)).toBeNull();
  });
});
