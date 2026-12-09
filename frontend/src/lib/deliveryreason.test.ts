import { describe, expect, it } from "vitest";
import { type Locale, translate } from "../i18n";
import type { MessageKey } from "../i18n/en";
import { deliveryReasonSentence, deliveryUnconfirmed } from "./deliveryreason";

const translatorFor =
  (locale: Locale) => (key: MessageKey, params?: Record<string, string>) =>
    translate(locale, key, params);
const en = translatorFor("en");

describe("deliveryReasonSentence", () => {
  it("says a missing footer detail is the sender's company's to fix", () => {
    expect(deliveryReasonSentence(en, "footer_incomplete")).toBe(
      "Your company’s mail footer is missing a required company detail. An admin adds it in the company details.",
    );
  });

  it("speaks the reader's language", () => {
    expect(
      deliveryReasonSentence(translatorFor("vi"), "footer_incomplete"),
    ).toBe(translate("vi", "deliveryReason.footer"));
    expect(translate("vi", "deliveryReason.footer")).not.toBe(
      translate("en", "deliveryReason.footer"),
    );
  });

  it("names the mailbox for a delivery the connection could not send", () => {
    expect(deliveryReasonSentence(en, "send_scope_missing")).toBe(
      translate("en", "deliveryReason.sendScope"),
    );
  });

  it("tells an unconfirmed double opt-in from a missing permission", () => {
    expect(deliveryReasonSentence(en, "unconfirmed_double_opt_in")).toBe(
      translate("en", "deliveryReason.unconfirmed"),
    );
  });

  it("tells a suppression by an earlier bounce from a bounce of this message", () => {
    expect(deliveryReasonSentence(en, "hard_bounce")).toBe(
      translate("en", "deliveryReason.bouncedBefore"),
    );
    expect(deliveryReasonSentence(en, "bounced")).toBe(
      translate("en", "deliveryReason.bounced"),
    );
  });

  it.each([
    ["connection_rejected", "deliveryReason.connectionRejected"],
    ["caption_too_long", "deliveryReason.captionTooLong"],
    ["outcome_unknown", "deliveryReason.outcomeUnknown"],
  ] as const)("gives the park code %s its own sentence", (code, key) => {
    expect(deliveryReasonSentence(en, code)).toBe(translate("en", key));
    expect(deliveryReasonSentence(en, code)).not.toBe(
      translate("en", "deliveryReason.other"),
    );
  });

  // The same code reaches it from a mailbox and from a channel connection.
  it("names no mailbox alone for a rejected connection", () => {
    for (const locale of ["en", "de", "vi"] as const) {
      const sentence = deliveryReasonSentence(
        translatorFor(locale),
        "connection_rejected",
      );
      expect(sentence).toMatch(
        {
          en: /mailbox or channel/,
          de: /Postfach oder diesen Kanal/,
          vi: /hộp thư hoặc kênh/,
        }[locale],
      );
    }
  });

  // A channel message reaches the same sentence, so Vietnamese says "message" as English does.
  it("calls an unconfirmed message a message, not an email, in Vietnamese", () => {
    const vi = translatorFor("vi");
    expect(deliveryReasonSentence(vi, "outcome_unknown")).toContain("tin nhắn");
    expect(deliveryReasonSentence(vi, "outcome_unknown")).not.toMatch(/email/i);
    expect(vi("sched.noSendAgain")).toContain("tin nhắn");
  });

  it("falls back to one neutral sentence for a code it does not know", () => {
    const neutral = translate("en", "deliveryReason.other");
    expect(deliveryReasonSentence(en, "a_code_from_a_newer_server")).toBe(
      neutral,
    );
    expect(deliveryReasonSentence(en, null)).toBe(neutral);
  });
});

describe("deliveryUnconfirmed", () => {
  it("holds only for a send whose outcome the provider never reported", () => {
    expect(deliveryUnconfirmed("outcome_unknown")).toBe(true);
    expect(deliveryUnconfirmed("bounced")).toBe(false);
    expect(deliveryUnconfirmed("retries_exhausted")).toBe(false);
    expect(deliveryUnconfirmed(null)).toBe(false);
  });
});
