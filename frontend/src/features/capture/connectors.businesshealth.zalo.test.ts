import { describe, expect, it } from "vitest";
import { translate, translatePlural, type useT } from "../../i18n";
import { en } from "../../i18n/en";
import type { ZaloHealth } from "./connectors.businessapi";
import {
  businessAccountProgress,
  colleagueBatchReasons,
  renewalRefusalReason,
  tokenRenewalTimes,
} from "./connectors.businesshealth";

const say: ReturnType<typeof useT> = (key, params) =>
  translate("en", key, params);
const plural = (
  base: Parameters<typeof translatePlural>[1],
  count: number,
  params?: Record<string, string>,
) => translatePlural("en", base, count, params);

describe("a Zalo OA whose last token renewal failed", () => {
  it.each([
    ["grant_refused", "connectors.zalo.renewal.grantRefused"],
    ["renewal_lost", "connectors.zalo.renewal.renewalLost"],
    ["unreachable", "connectors.zalo.renewal.unreachable"],
    ["rate_limited", "connectors.zalo.renewal.rateLimited"],
    ["renewal_failed", "connectors.zalo.renewal.renewalFailed"],
  ] as const)("says why for %s, with the next step", (refusal, key) => {
    expect(renewalRefusalReason({ tokenRenewalRefusal: refusal }, say)).toBe(
      en[key],
    );
  });

  it("says nothing after a renewal that kept a pair, or for a class it does not know", () => {
    expect(renewalRefusalReason({ tokenRenewalRefusal: null }, say)).toBeNull();
    const newer: Partial<ZaloHealth> = JSON.parse(
      '{"tokenRenewalRefusal":"a_class_of_a_newer_server"}',
    );
    expect(renewalRefusalReason(newer, say)).toBeNull();
  });

  it("puts the refusal in place of the plain advice to renew access", () => {
    const parked = { status: "reauth_required" };
    const renewal = en["connectors.zalo.renewal.grantRefused"];
    expect(businessAccountProgress(parked, say, String, { renewal })).toBe(
      renewal,
    );
    expect(businessAccountProgress(parked, say, String)).toBe(
      en["connectors.business.reauthHelp"],
    );
  });
});

describe("the colleague batches of a Zalo OA", () => {
  it("counts waiting batches first, then those it can no longer ask about", () => {
    expect(
      colleagueBatchReasons(
        { heldColleagueBatches: 1, expiredColleagueBatches: 3 },
        plural,
        String,
      ),
    ).toEqual([
      "1 batch of colleague forwards waits for the colleague to name the customer.",
      "3 batches of colleague forwards can no longer be asked about: Zalo’s reply window closed, or Zalo refused the question. The colleague can file them by hand for 7 days after they arrived.",
    ]);
  });

  it("says nothing while no batch waits", () => {
    expect(
      colleagueBatchReasons({ heldColleagueBatches: 0 }, plural, String),
    ).toEqual([]);
    expect(colleagueBatchReasons({}, plural, String)).toEqual([]);
  });

  it("follows the explanation on the row", () => {
    const after = ["2 batches wait."];
    expect(
      businessAccountProgress(
        { status: "connected", lastReceivedAt: "2026-11-01T10:00:00Z" },
        say,
        String,
        { after },
      ),
    ).toBe("2 batches wait. Last event received 2026-11-01T10:00:00Z");
  });
});

describe("the token times of a Zalo OA", () => {
  const now = Date.parse("2026-11-01T12:00:00Z");
  const times = (account: Parameters<typeof tokenRenewalTimes>[0]) =>
    tokenRenewalTimes(
      account,
      say,
      (at) => `on ${at}`,
      () => "in 6 hours",
      now,
    );

  it("says when the token renews and when it was last renewed", () => {
    expect(
      times({
        status: "connected",
        tokenRenewsAt: "2026-11-01T18:00:00Z",
        lastRenewedAt: "2026-11-01T05:00:00Z",
      }),
    ).toEqual([
      "Token renews in 6 hours",
      "Token last renewed on 2026-11-01T05:00:00Z",
    ]);
  });

  it("calls a renewal past its time due, since the next pass renews it", () => {
    expect(
      times({ status: "connected", tokenRenewsAt: "2026-11-01T11:00:00Z" }),
    ).toEqual([en["connectors.zalo.renewalDue"]]);
  });

  it("promises no renewal for an account that needs new credentials", () => {
    expect(
      times({
        status: "reauth_required",
        tokenRenewsAt: "2026-11-01T18:00:00Z",
        lastRenewedAt: "2026-11-01T05:00:00Z",
      }),
    ).toEqual(["Token last renewed on 2026-11-01T05:00:00Z"]);
  });

  it("joins the times after the receipt time", () => {
    expect(
      businessAccountProgress(
        { status: "connected", lastReceivedAt: "2026-11-01T10:00:00Z" },
        say,
        String,
        { times: ["Token renews in 6 hours"] },
      ),
    ).toBe(
      "Last event received 2026-11-01T10:00:00Z · Token renews in 6 hours",
    );
  });
});
