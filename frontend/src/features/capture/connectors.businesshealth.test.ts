import { describe, expect, it } from "vitest";
import { translate, type useT } from "../../i18n";
import { en } from "../../i18n/en";
import {
  businessAccountProgress,
  businessAccountState,
  filingDelayed,
} from "./connectors.businesshealth";

describe("business connection evidence", () => {
  it("does not claim capture merely because credentials were saved", () => {
    expect(businessAccountState({ status: "connected" })).toEqual({
      tone: "default",
      label: "connectors.business.awaiting",
    });
  });

  it("reports event receipt without attesting complete capture", () => {
    expect(
      businessAccountState({
        status: "connected",
        lastReceivedAt: "2026-11-01T10:00:00Z",
      }),
    ).toEqual({ tone: "default", label: "connectors.business.receiving" });
  });

  it.each([
    { status: "reauth_required" },
    { status: "connected", lastErrorClass: "auth" },
    { status: "connected", lastErrorClass: "retained_events" },
    { status: "connected", lastErrorClass: "forbidden" },
    { status: "connected", canAskColleagues: false },
    { status: "unknown_future_status" },
  ])("does not let a recent event hide a fault: %o", (account) => {
    expect(
      businessAccountState({
        ...account,
        lastReceivedAt: "2026-11-01T10:00:00Z",
      }),
    ).toEqual({ tone: "warning", label: "connectors.business.attention" });
  });
});

it("requires approval before suggesting a customer capture test", () => {
  const say: ReturnType<typeof useT> = (key, params) =>
    translate("en", key, params);
  expect(
    businessAccountProgress(
      { status: "pending_approval" },
      say,
      () => "unused",
    ),
  ).toBe(en["connectors.tgbiz.approveBeforeTest"]);
  expect(
    businessAccountProgress({ status: "reauth_required" }, say, () => "unused"),
  ).toBe(en["connectors.business.reauthHelp"]);
});

it("explains missing messaging permission without asking for new credentials", () => {
  const say: ReturnType<typeof useT> = (key, params) =>
    translate("en", key, params);
  expect(
    businessAccountProgress(
      { status: "connected", lastErrorClass: "forbidden" },
      say,
      () => "unused",
    ),
  ).toBe(en["connectors.business.permissionHelp"]);
});

it("keeps credential guidance visible while capture is off", () => {
  const paused = { status: "reauth_required", captureEnabled: false };
  const say: ReturnType<typeof useT> = (key, params) =>
    translate("en", key, params);
  expect(businessAccountState(paused)).toEqual({
    tone: "warning",
    label: "connectors.business.attention",
  });
  expect(businessAccountProgress(paused, say, () => "unused")).toContain(
    en["connectors.business.reauthHelp"],
  );
  expect(businessAccountProgress(paused, say, () => "unused")).toContain(
    en["connectors.business.captureOffReason"],
  );
});

const minute = 60_000;
const now = Date.parse("2026-11-01T12:00:00Z");
const ago = (minutes: number) => new Date(now - minutes * minute).toISOString();

describe("a worker that stopped filing", () => {
  it.each([
    ["a message filed after it arrived", ago(30), ago(29), false],
    ["the newest message still in the worker's grace", ago(1), ago(40), false],
    [
      "a lone message after a quiet hour, unfiled for three minutes",
      ago(3),
      ago(60),
      true,
    ],
    ["a message never filed for eleven minutes", ago(11), undefined, true],
    ["a message never filed for five minutes", ago(5), undefined, false],
    ["nothing received yet", undefined, undefined, false],
  ])("%s: delayed is %s", (_case, received, processed, delayed) => {
    expect(
      filingDelayed(
        {
          status: "connected",
          lastReceivedAt: received,
          lastProcessedAt: processed,
        },
        now,
      ),
    ).toBe(delayed);
  });

  it("is not judged without a clock", () => {
    expect(
      filingDelayed(
        { status: "connected", lastReceivedAt: ago(60) },
        undefined,
      ),
    ).toBe(false);
  });

  it("reports Delayed and says what to check", () => {
    const say: ReturnType<typeof useT> = (key, params) =>
      translate("en", key, params);
    const stuck = {
      status: "connected",
      lastReceivedAt: ago(20),
      lastProcessedAt: ago(40),
    };
    expect(businessAccountState(stuck, { now })).toEqual({
      tone: "warning",
      label: "connectors.business.delayed",
    });
    expect(businessAccountProgress(stuck, say, () => "at", { now })).toContain(
      en["connectors.business.delayedHelp"],
    );
  });

  it("leaves an account whose capture is off alone", () => {
    const off = {
      status: "connected",
      captureEnabled: false,
      lastReceivedAt: ago(20),
    };
    expect(businessAccountState(off, { now }).label).toBe(
      "connectors.business.captureOff",
    );
  });
});

describe("a business account whose bot stopped", () => {
  const say: ReturnType<typeof useT> = (key, params) =>
    translate("en", key, params);

  it("is paused, and the reason points at the bot", () => {
    const account = { status: "connected", lastReceivedAt: ago(5) };
    expect(businessAccountState(account, { botStopped: true })).toEqual({
      tone: "warning",
      label: "connectors.tgbiz.statusPaused",
    });
    expect(
      businessAccountProgress(account, say, () => "at", { botStopped: true }),
    ).toContain(en["connectors.tgbiz.botStopped"]);
  });

  it("keeps the account's own error ahead of the bot", () => {
    const account = {
      status: "connected",
      lastReceivedAt: ago(5),
      lastErrorClass: "forbidden",
    };
    const progress = businessAccountProgress(account, say, () => "at", {
      botStopped: true,
    });
    expect(progress).toContain(en["connectors.business.permissionHelp"]);
    expect(progress).not.toContain(en["connectors.tgbiz.botStopped"]);
  });

  it("still waits for approval first", () => {
    expect(
      businessAccountState({ status: "pending_approval" }, { botStopped: true })
        .label,
    ).toBe("connectors.tgbiz.statusPending");
  });
});
