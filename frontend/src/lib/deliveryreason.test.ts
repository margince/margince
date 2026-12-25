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

  it("tells a reply past the customer's window from a mailbox that cannot send", () => {
    expect(deliveryReasonSentence(en, "reply_window_closed")).toBe(
      translate("en", "deliveryReason.replyWindowClosed"),
    );
    expect(deliveryReasonSentence(en, "reply_window_closed")).not.toBe(
      translate("en", "deliveryReason.cannotSend"),
    );
  });

  it("sends a reply stopped at a colleague's chat back to the customer's own", () => {
    expect(deliveryReasonSentence(en, "chat_with_colleague", "whatsapp")).toBe(
      "This chat is with a colleague, so the reply was not sent. Write to the customer in their own chat.",
    );
  });

  it("tells a chat message the provider later could not deliver from a returned mail", () => {
    expect(deliveryReasonSentence(en, "undelivered", "whatsapp")).toBe(
      translate("en", "deliveryReason.undelivered"),
    );
    expect(deliveryReasonSentence(en, "undelivered")).not.toBe(
      translate("en", "deliveryReason.bounced"),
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
  it("names the action of the connection whose credential was refused", () => {
    for (const locale of ["en", "de", "vi"] as const) {
      const t = translatorFor(locale);
      const replaceToken = translate(locale, "connectors.telegramReplaceCta");
      const replaceCredentials = translate(
        locale,
        "connectors.business.replaceCredentials",
      );
      const mail = deliveryReasonSentence(t, "connection_rejected");
      const bot = deliveryReasonSentence(t, "connection_rejected", "telegram");
      const account = deliveryReasonSentence(
        t,
        "connection_rejected",
        "whatsapp",
      );
      expect(mail).toMatch(
        { en: /mailbox/, de: /Postfach/, vi: /hộp thư/ }[locale],
      );
      expect(mail).not.toMatch(
        { en: /channel/, de: /Kanal/, vi: /kênh/ }[locale],
      );
      expect(bot).toContain(replaceToken);
      expect(account).not.toContain(replaceToken);
      expect(account).toMatch(
        new RegExp(replaceCredentials.split(" ")[0] ?? "", "i"),
      );
    }
  });

  it("names the messaging account, never a mailbox, when a chat reply fails", () => {
    const codes = [
      "no_mailbox",
      "mailbox_cannot_send",
      "shared_mailbox_gone",
      "sender_inactive",
      "retries_exhausted",
    ];
    for (const locale of ["en", "de", "vi"] as const) {
      const t = translatorFor(locale);
      for (const code of codes) {
        const chat = deliveryReasonSentence(t, code, "zalo_oa");
        expect(chat).not.toBe(deliveryReasonSentence(t, code));
        expect(chat).not.toMatch(
          { en: /mail/i, de: /Postfach|Mail/, vi: /hộp thư|thư/ }[locale],
        );
      }
    }
  });

  // A channel message reaches the same sentence, so Vietnamese says "message" as English does.
  it("calls an unconfirmed message a message, not an email, in Vietnamese", () => {
    const vi = translatorFor("vi");
    expect(deliveryReasonSentence(vi, "outcome_unknown")).toContain("tin nhắn");
    expect(deliveryReasonSentence(vi, "outcome_unknown")).not.toMatch(/email/i);
    expect(vi("sched.noSendAgain")).toContain("tin nhắn");
  });

  // A scheduled reply can belong to Telegram or WhatsApp, so the sentence names no mail thread.
  it("asks to check the conversation, not a mail thread, for an unconfirmed send", () => {
    const sentences = (["en", "de", "vi"] as const).map((locale) =>
      deliveryReasonSentence(translatorFor(locale), "outcome_unknown"),
    );
    expect(sentences[0]).toContain("conversation");
    expect(sentences[1]).toContain("Unterhaltung");
    expect(sentences[2]).toContain("cuộc trò chuyện");
    for (const sentence of sentences) {
      expect(sentence).not.toMatch(/thread|chuỗi thư/i);
    }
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
