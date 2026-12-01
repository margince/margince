import { describe, expect, it } from "vitest";
import { translate, type useT } from "../../i18n";
import { en } from "../../i18n/en";
import {
  businessAccountProgress,
  businessAccountState,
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
