import { describe, expect, it } from "vitest";
import { translate, translatePlural, type useT } from "../../i18n";
import { en } from "../../i18n/en";
import {
  awaitingFirstPoll,
  businessAccountProgress,
  businessAccountState,
  credentialRefusal,
  deliveriesRefused,
  filingDelayed,
  mediaFailureReason,
  notPolledReason,
  polledRecently,
  pollStopped,
  reapprovalReason,
  refusalReason,
  retainsFailedWork,
} from "./connectors.businesshealth";

describe("business connection evidence", () => {
  it("does not claim capture merely because credentials were saved", () => {
    expect(businessAccountState({ status: "connected" })).toEqual({
      tone: "default",
      label: "connectors.business.awaiting",
    });
  });

  it("reports a received message as capturing", () => {
    expect(
      businessAccountState({
        status: "connected",
        lastReceivedAt: "2026-11-01T10:00:00Z",
      }),
    ).toEqual({ tone: "success", label: "connectors.business.receiving" });
  });

  it("names refused credentials as a Telegram bot does, whatever came in", () => {
    expect(
      businessAccountState({
        status: "reauth_required",
        lastReceivedAt: "2026-11-01T10:00:00Z",
        lastErrorClass: "auth",
      }),
    ).toEqual({ tone: "warning", label: "connectors.business.attention" });
  });

  it.each([
    { status: "connected", lastErrorClass: "auth" },
    {
      status: "connected",
      lastErrorClass: "retained_events",
      failedEvents: true,
    },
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

it("says why the provider refused the credentials, in the provider's words", () => {
  const say: ReturnType<typeof useT> = (key, params) =>
    translate("en", key, params);
  const meta = "connectors.whatsapp.tokenRefused" as const;
  expect(credentialRefusal({ status: "reauth_required" }, say, meta)).toBe(
    en[meta],
  );
  expect(credentialRefusal({ status: "connected" }, say, meta)).toBeNull();
  expect(
    credentialRefusal({ status: "reauth_required" }, say, undefined),
  ).toBeNull();
  expect(
    credentialRefusal(
      { status: "reauth_required", tokenRenewalRefusal: "grant_refused" },
      say,
      meta,
    ),
  ).toBe(en["connectors.zalo.renewal.grantRefused"]);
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
  ])("%s", (_case, received, processed, delayed) => {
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

  it.each([
    ["internal", "connectors.business.delayedHelp"],
    ["rate_limited", "connectors.errRateLimited"],
  ] as const)(
    "explains a delayed row whose %s work is still retried with %s",
    (cls, key) => {
      const delayed = {
        status: "connected",
        lastReceivedAt: ago(11),
        lastErrorClass: cls,
        failedEvents: false,
      };
      const say: ReturnType<typeof useT> = (key, params) =>
        translate("en", key, params);
      const progress = businessAccountProgress(delayed, say, () => "at", {
        now,
      });
      expect(progress).toContain(en[key]);
    },
  );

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

  it.each([
    ["auth", false, "connectors.business.authErrorReplace"],
    ["rate_limited", false, "connectors.errRateLimited"],
    ["unreachable", false, "connectors.errUnreachable"],
    ["internal", false, "connectors.business.retrying"],
    ["history_gone", false, "connectors.business.retrying"],
    ["retained_events", true, "connectors.business.processingError"],
  ] as const)(
    "names a %s failure by its own cause",
    (cls, failedEvents, key) => {
      const progress = businessAccountProgress(
        {
          status: "connected",
          lastReceivedAt: ago(5),
          lastErrorClass: cls,
          failedEvents,
        },
        say,
        () => "at",
      );
      expect(progress).toContain(en[key]);
    },
  );

  it("sends a Telegram Business row's refused token to its bot", () => {
    const progress = businessAccountProgress(
      { status: "connected", lastReceivedAt: ago(5), lastErrorClass: "auth" },
      say,
      () => "at",
      { credentialsOnBot: true },
    );
    expect(progress).toContain(en["connectors.tgbiz.botTokenRefused"]);
    expect(progress).not.toContain(en["connectors.business.authError"]);
  });

  it("sends a Telegram Business row's refused permission to Telegram, not to a Retry it hides", () => {
    const account = {
      status: "connected",
      lastReceivedAt: ago(5),
      lastErrorClass: "forbidden",
    };
    const progress = businessAccountProgress(account, say, () => "at", {
      credentialsOnBot: true,
    });
    expect(retainsFailedWork(account)).toBe(false);
    expect(progress).toContain(en["connectors.tgbiz.permissionRefused"]);
    expect(progress).not.toContain(en["connectors.tgbiz.processingError"]);
  });

  it("keeps Retry for a Telegram Business row whose refused permission left failed work", () => {
    const account = {
      status: "connected",
      lastReceivedAt: ago(5),
      lastErrorClass: "forbidden",
      failedEvents: true,
    };
    const progress = businessAccountProgress(account, say, () => "at", {
      credentialsOnBot: true,
    });
    expect(retainsFailedWork(account)).toBe(true);
    expect(progress).toContain(en["connectors.tgbiz.processingError"]);
  });

  it("sends a paused row to Retry only after Resume capture", () => {
    const account = {
      status: "connected",
      captureEnabled: false,
      lastReceivedAt: ago(5),
      lastErrorClass: "retained_events",
      failedEvents: true,
    };
    const progress = businessAccountProgress(account, say, () => "at");
    expect(progress).toContain(en["connectors.business.processingErrorPaused"]);
    expect(progress.indexOf(en["connectors.capture.resume"])).toBeLessThan(
      progress.indexOf(en["connectors.business.retryEvents"]),
    );
    expect(progress).not.toContain(en["connectors.business.processingError"]);
  });

  it("asks a paused row with refused credentials for new ones and warns that its failed work stays unfiled", () => {
    const progress = businessAccountProgress(
      {
        status: "connected",
        captureEnabled: false,
        lastErrorClass: "auth",
        failedEvents: true,
      },
      say,
      () => "at",
    );
    expect(progress).toContain(en["connectors.business.authErrorPaused"]);
    expect(progress).not.toContain(en["connectors.business.authError"]);
  });

  it("sends a row with refused credentials to Retry only when work failed", () => {
    const refused = {
      status: "connected",
      lastReceivedAt: ago(5),
      lastErrorClass: "auth",
    };
    expect(businessAccountProgress(refused, say, () => "at")).toContain(
      en["connectors.business.authErrorReplace"],
    );
    expect(retainsFailedWork(refused)).toBe(false);
    const failed = { ...refused, failedEvents: true };
    expect(businessAccountProgress(failed, say, () => "at")).toContain(
      en["connectors.business.authError"],
    );
    expect(retainsFailedWork(failed)).toBe(true);
  });

  it.each(["rate_limited", "unreachable"])(
    "keeps a %s row with no failed work receiving, with no Retry",
    (cls) => {
      const limited = {
        status: "connected",
        lastReceivedAt: ago(5),
        lastProcessedAt: ago(5),
        lastErrorClass: cls,
        failedEvents: false,
      };
      expect(businessAccountState(limited)).toEqual({
        tone: "success",
        label: "connectors.business.receiving",
      });
      expect(retainsFailedWork(limited)).toBe(false);
      expect(businessAccountProgress(limited, say, () => "at")).not.toContain(
        en["connectors.business.processingError"],
      );
    },
  );

  it("keeps a row whose message is still retried receiving, with no Retry", () => {
    const retrying = {
      status: "connected",
      lastReceivedAt: ago(5),
      lastProcessedAt: ago(10),
      lastErrorClass: "internal",
      failedEvents: false,
    };
    expect(businessAccountState(retrying)).toEqual({
      tone: "success",
      label: "connectors.business.receiving",
    });
    expect(retainsFailedWork(retrying)).toBe(false);
    const progress = businessAccountProgress(retrying, say, () => "at");
    expect(progress).toContain(en["connectors.business.retrying"]);
    expect(progress).not.toContain(en["connectors.business.processingError"]);
  });

  it("offers Retry once a message's own retries ran out, as System health counts it", () => {
    const failed = {
      status: "connected",
      lastReceivedAt: ago(5),
      lastErrorClass: "retained_events",
      failedEvents: true,
    };
    expect(businessAccountState(failed).label).toBe(
      "connectors.business.attention",
    );
    expect(retainsFailedWork(failed)).toBe(true);
    expect(businessAccountProgress(failed, say, () => "at")).toContain(
      en["connectors.business.processingError"],
    );
    expect(retainsFailedWork({ ...failed, captureEnabled: false })).toBe(false);
  });

  it("still waits for approval first", () => {
    expect(
      businessAccountState({ status: "pending_approval" }, { botStopped: true })
        .label,
    ).toBe("connectors.tgbiz.statusPending");
  });
});

describe("an account whose deliveries fail their signature check", () => {
  const say: ReturnType<typeof useT> = (key, params) =>
    translate("en", key, params);
  const plural = (
    base: Parameters<typeof translatePlural>[1],
    count: number,
    params?: Record<string, string>,
  ) => translatePlural("en", base, count, params);
  const refused = {
    status: "connected",
    lastReceivedAt: "2026-11-01T10:00:00Z",
    refusedDeliveries: 12,
    refusedSince: "2026-11-02T09:00:00Z",
  };
  type RefusalCopy = Parameters<typeof refusalReason>[1];
  const reason = (
    account: typeof refused,
    base: RefusalCopy = "connectors.business.refusedWhatsApp",
  ) => refusalReason(account, base, plural, String, (instant) => instant);

  it("warns instead of reporting events received", () => {
    expect(businessAccountState(refused)).toEqual({
      tone: "warning",
      label: "connectors.business.refused",
    });
  });

  it("says how many were refused since when, and names the secret to replace", () => {
    const sentence = reason(refused);
    expect(sentence).toBe(
      "Since 2026-11-02T09:00:00Z, 12 deliveries naming this number were refused: their signature could not be verified with the saved app secret. If the app secret changed in Meta, choose Replace credentials.",
    );
    expect(
      businessAccountProgress(refused, say, (instant) => instant, {
        refusal: sentence,
      }),
    ).toBe(`${sentence} Last event received 2026-11-01T10:00:00Z`);
  });

  it("counts one refusal in the singular, and a Zalo one names its key", () => {
    expect(
      reason(
        { ...refused, refusedDeliveries: 1 },
        "connectors.business.refusedZalo",
      ),
    ).toBe(
      "Since 2026-11-02T09:00:00Z, 1 event naming this account was refused: its signature could not be verified with the saved Official Account secret key. If the key changed in Zalo, choose Replace credentials.",
    );
  });

  it("is quiet once a stored message set the count back to zero", () => {
    const cleared = { ...refused, refusedDeliveries: 0, refusedSince: null };
    expect(deliveriesRefused(cleared)).toBe(false);
    expect(
      reason({ ...cleared, refusedSince: "2026-11-02T09:00:00Z" }),
    ).toBeNull();
    expect(businessAccountState(cleared).label).toBe(
      "connectors.business.receiving",
    );
  });

  it("keeps a fault the server reported ahead of the refusals", () => {
    expect(
      businessAccountState({ ...refused, lastErrorClass: "auth" }).label,
    ).toBe("connectors.business.attention");
  });

  it("still warns while capture is off, since the secret is wrong either way", () => {
    expect(
      businessAccountState({ ...refused, captureEnabled: false }).label,
    ).toBe("connectors.business.refused");
  });
});

describe("bot poll health", () => {
  it("reads the server's verdict, not the browser clock", () => {
    const bot = { lastPolledAt: "2020-01-01T00:00:00Z" };
    expect(pollStopped({ ...bot, pollingStopped: false })).toBe(false);
    expect(polledRecently({ ...bot, pollingStopped: false })).toBe(true);
    expect(pollStopped({ ...bot, pollingStopped: true })).toBe(true);
    expect(polledRecently({ ...bot, pollingStopped: true })).toBe(false);
  });

  it("never calls a bot polled that has no poll on record", () => {
    expect(polledRecently({ pollingStopped: false })).toBe(false);
    expect(pollStopped({})).toBe(false);
  });
  it("waits for a first poll only while the bot is connected and the server calls the wait normal", () => {
    const fresh = { status: "connected", lastPolledAt: null };
    expect(awaitingFirstPoll({ ...fresh, pollingStopped: false })).toBe(true);
    expect(awaitingFirstPoll({ ...fresh, pollingStopped: true })).toBe(false);
    expect(awaitingFirstPoll({ ...fresh, status: "reauth_required" })).toBe(
      false,
    );
    expect(
      awaitingFirstPoll({ ...fresh, lastPolledAt: "2026-01-01T00:00:00Z" }),
    ).toBe(false);
  });

  it("says why a bot is silent: its last poll, a first poll on its way, or none", () => {
    const say: ReturnType<typeof useT> = (key, params) =>
      translate("en", key, params);
    expect(
      notPolledReason(
        { lastPolledAt: "then", pollingStopped: true },
        say,
        String,
      ),
    ).toBe(en["connectors.telegramNotPolled"].replace("{date}", "then"));
    expect(notPolledReason({ pollingStopped: false }, say, String)).toBe(
      en["connectors.telegramFirstPoll"],
    );
    expect(notPolledReason({ pollingStopped: true }, say, String)).toBe(
      en["connectors.telegramNeverPolled"],
    );
  });
});

describe("the reason line of a capturing account", () => {
  const say: ReturnType<typeof useT> = (key, params) =>
    translate("en", key, params);
  const lastMessage = (date: string) =>
    en["connectors.business.lastReceived"].replace("{date}", date);
  const lastFiled = (date: string) =>
    en["connectors.business.lastProcessed"].replace("{date}", date);

  it("offers the test hint before a first message", () => {
    expect(
      businessAccountProgress({ status: "connected" }, say, String, { now }),
    ).toBe(en["connectors.business.testSetup"]);
  });

  it("drops the test hint and says when the last message came once one arrived", () => {
    const filed = {
      status: "connected",
      lastReceivedAt: ago(30),
      lastProcessedAt: ago(29),
    };
    expect(businessAccountProgress(filed, say, String, { now })).toBe(
      lastMessage(ago(30)),
    );
  });

  it("adds the filed time only while filing lags, after the explanation", () => {
    const lagging = {
      status: "connected",
      lastReceivedAt: ago(20),
      lastProcessedAt: ago(40),
    };
    expect(businessAccountProgress(lagging, say, String, { now })).toBe(
      `${en["connectors.business.delayedHelp"]} ${lastMessage(ago(20))} · ${lastFiled(ago(40))}`,
    );
  });

  it("joins the pause sentence and the last message with a space", () => {
    const paused = {
      status: "connected",
      captureEnabled: false,
      lastReceivedAt: ago(30),
    };
    expect(businessAccountProgress(paused, say, String, { now })).toBe(
      `${en["connectors.business.captureOffReason"]} ${lastMessage(ago(30))}`,
    );
  });
});

describe("the status word of an account", () => {
  it.each([
    [{ status: "connected" }, "default", "Waiting for first message"],
    [
      {
        status: "connected",
        lastReceivedAt: ago(30),
        lastProcessedAt: ago(29),
      },
      "success",
      "Capturing",
    ],
    [
      { status: "connected", captureEnabled: false, lastReceivedAt: ago(30) },
      "default",
      "Paused",
    ],
  ])("%o reads %s %s", (account, tone, word) => {
    const state = businessAccountState(account, { now });
    expect(state.tone).toBe(tone);
    expect(en[state.label]).toBe(word);
  });
});

describe("an account approved before that waits for approval again", () => {
  const t: ReturnType<typeof useT> = (key, params) =>
    translate("en", key, params);
  const plural = (
    base: Parameters<typeof translatePlural>[1],
    count: number,
    params?: Record<string, string>,
  ) => translatePlural("en", base, count, params);
  const waiting = {
    status: "pending_approval",
    readerTeamId: "018f3a1b-0000-7000-8000-0000000000e1",
    linkChangedAt: "2026-11-03T08:00:00Z",
  };
  const reason = (account: Parameters<typeof reapprovalReason>[0]) =>
    reapprovalReason(account, { t, plural }, String, (instant) => instant);

  it("says when the link changed and how many new messages were not kept", () => {
    expect(reason({ ...waiting, heldForApproval: 4 })).toBe(
      "Waiting for approval again since 2026-11-03T08:00:00Z: Telegram reported a change to this link, such as the chats the bot may see, its rights, or a new link. Since then, 4 new messages were not kept. Messages are not kept until you approve the account again.",
    );
  });

  it("gives the date alone when the count is not known", () => {
    expect(reason({ ...waiting, heldForApproval: null })).toBe(
      t("connectors.tgbiz.changedOn", { date: waiting.linkChangedAt }),
    );
  });

  it("gives the date alone while nothing was lost", () => {
    expect(reason({ ...waiting, heldForApproval: 0 })).toBe(
      t("connectors.tgbiz.changedOn", { date: waiting.linkChangedAt }),
    );
  });

  it.each([
    { ...waiting, status: "connected" },
    { ...waiting, linkChangedAt: null },
  ])("leaves the undated sentence in place: %o", (account) => {
    expect(reason(account)).toBeNull();
  });

  it("replaces the undated sentence on the row, and only that one", () => {
    const dated = reason({ ...waiting, heldForApproval: 1 });
    const row = businessAccountProgress(
      { ...waiting, heldForApproval: 1 },
      t,
      (instant) => instant,
      { reapproval: dated },
    );
    expect(row).toBe(dated);
    expect(row).not.toContain(en["connectors.tgbiz.approveAgain"]);
  });

  it("dates a member's own account, which has no reader team", () => {
    const member = { ...waiting, readerTeamId: null, heldForApproval: 2 };
    const dated = reason(member);
    expect(dated).toContain("2 new messages were not kept");
    expect(
      businessAccountProgress(member, t, (instant) => instant, {
        reapproval: dated,
      }),
    ).toBe(dated);
  });

  it("keeps the reply warning first and still dates the wait", () => {
    const dated = reason({ ...waiting, heldForApproval: 1 });
    expect(
      businessAccountProgress(
        { ...waiting, canAskColleagues: false },
        t,
        (instant) => instant,
        { reapproval: dated },
      ),
    ).toBe(`${en["connectors.tgbiz.replyPermissionMissing"]} ${dated}`);
  });

  it("ignores a dated sentence once the account is approved", () => {
    expect(
      businessAccountProgress(
        {
          ...waiting,
          status: "connected",
          lastReceivedAt: "2026-11-04T08:00:00Z",
        },
        t,
        (instant) => instant,
        { reapproval: "stale" },
      ),
    ).not.toContain("stale");
  });
});

describe("an account whose messages lost files to failed downloads", () => {
  const plural = (
    base: Parameters<typeof translatePlural>[1],
    count: number,
    params?: Record<string, string>,
  ) => translatePlural("en", base, count, params);
  const lost = {
    status: "connected",
    lastReceivedAt: "2026-11-01T10:00:00Z",
    failedMediaDownloads: 3,
    failedMediaSince: "2026-11-02T09:00:00Z",
  };
  const reason = (account: Parameters<typeof mediaFailureReason>[0]) =>
    mediaFailureReason(account, plural, String, (instant) => instant);

  it("counts the lost files since when, and says their messages were filed", () => {
    expect(reason(lost)).toBe(
      "Since 2026-11-02T09:00:00Z, 3 files in messages could not be downloaded. Their messages were filed without them.",
    );
    expect(reason({ ...lost, failedMediaDownloads: 1 })).toBe(
      "Since 2026-11-02T09:00:00Z, 1 file in messages could not be downloaded. Its message was filed without it.",
    );
  });

  it("is quiet once a kept file set the count back to zero, and keeps the row's state", () => {
    expect(
      reason({ ...lost, failedMediaDownloads: 0, failedMediaSince: null }),
    ).toBeNull();
    expect(reason({ ...lost, failedMediaSince: null })).toBeNull();
    expect(businessAccountState(lost).label).toBe(
      "connectors.business.receiving",
    );
  });
});
