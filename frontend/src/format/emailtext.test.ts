import { describe, expect, it } from "vitest";
import { emailSummaryText, splitEmailBody } from "./emailtext";

describe("splitEmailBody", () => {
  it.each(["*", "**"])(
    "folds an Outlook quote with %s bold headers",
    (mark) => {
      const header = `${mark}From:${mark} Sam <sam@example.org>\n${mark}Sent:${mark} Monday`;
      const parts = splitEmailBody(
        `Works for me.\n\n${header}\n\nSam Seller\n+49 30 1111111`,
      );
      expect(parts.main).toBe("Works for me.");
      expect(parts.trimmed).toContain(header);
    },
  );

  it("peels the From/To preamble capture folds into the body", () => {
    const parts = splitEmailBody(
      "From: anna@kunde.de\nTo: lars@gradion.com\n\nKönnen wir Dienstag sprechen?",
    );
    expect(parts.header).toBe("From: anna@kunde.de\nTo: lars@gradion.com");
    expect(parts.main).toBe("Können wir Dienstag sprechen?");
    expect(parts.trimmed).toBe("");
  });

  it("cuts at the RFC 3676 signature delimiter", () => {
    const parts = splitEmailBody(
      "Anbei das Angebot.\n\n-- \nAnna Berger\nKunde GmbH\n+49 89 123456",
    );
    expect(parts.main).toBe("Anbei das Angebot.");
    expect(parts.trimmed).toContain("Anna Berger");
    expect(parts.trimmed).toContain("+49 89 123456");
  });

  it("folds a German sign-off and everything under it", () => {
    const parts = splitEmailBody(
      "Danke für das Gespräch. Ich melde mich nächste Woche.\n\nMit freundlichen Grüßen\nAnna Berger\nGeschäftsführerin\nKunde GmbH",
    );
    expect(parts.main).toBe(
      "Danke für das Gespräch. Ich melde mich nächste Woche.",
    );
    expect(parts.trimmed).toContain("Mit freundlichen Grüßen");
    expect(parts.trimmed).toContain("Geschäftsführerin");
  });

  it.each([
    ["Viele Grüße", "Viele Grüße\nAnna"],
    ["Beste Grüße", "Beste Grüße\nAnna"],
    ["VG", "VG\nAnna"],
    ["LG", "LG\nAnna"],
    ["MfG", "MfG,\nAnna"],
    ["Best regards", "Best regards\nAnna"],
    ["Cheers", "Cheers\nAnna"],
    ["Von meinem iPhone gesendet", "Von meinem iPhone gesendet"],
    ["Sent from my iPhone", "Sent from my iPhone"],
  ])("folds the sign-off %s", (_name, tail) => {
    const parts = splitEmailBody(`Das Angebot passt so.\n\n${tail}`);
    expect(parts.main).toBe("Das Angebot passt so.");
    expect(parts.trimmed).not.toBe("");
  });

  it("leaves a short form alone when it opens a sentence", () => {
    const body =
      "LG Waschmaschinen sind auch im Angebot, die Lieferung dauert aber acht Wochen. Best of luck damit.";
    const parts = splitEmailBody(body);
    expect(parts.main).toBe(body);
    expect(parts.trimmed).toBe("");
  });

  it("does not fold a sign-off word that opens a long message", () => {
    const body = [
      "Danke für die schnelle Antwort.",
      "",
      ...Array.from({ length: 20 }, (_, i) => `Punkt ${i + 1} ist geklärt.`),
    ].join("\n");
    const parts = splitEmailBody(body);
    expect(parts.main).toBe(body.trim());
    expect(parts.trimmed).toBe("");
  });

  it.each([
    ["English attribution", "On Tue, 12 Aug 2026 at 09:14, Max Muster wrote:"],
    ["German attribution", "Am 12.08.2026 um 09:14 schrieb Max Muster:"],
    ["forwarded block", "---------- Forwarded message ----------"],
    ["German forward", "-------- Weitergeleitete Nachricht --------"],
    ["original message", "----- Original Message -----"],
  ])("cuts at a %s", (_name, marker) => {
    const parts = splitEmailBody(
      `Passt, machen wir so.\n\n${marker}\n> Wollen wir Dienstag sprechen?`,
    );
    expect(parts.main).toBe("Passt, machen wir so.");
    expect(parts.trimmed).toContain(marker);
    expect(parts.trimmed).toContain("> Wollen wir Dienstag sprechen?");
  });

  it("keeps an attribution line with the quote it introduces", () => {
    const parts = splitEmailBody(
      "Ja, gerne.\n\nAm 12.08.2026 schrieb Max:\n> Passt Dienstag?",
    );
    expect(parts.main).toBe("Ja, gerne.");
    expect(parts.trimmed.startsWith("Am 12.08.2026 schrieb Max:")).toBe(true);
  });

  it("cuts at a bare quoted block with no attribution", () => {
    const parts = splitEmailBody("Ja, passt.\n\n> Passt Dienstag?\n> Anna");
    expect(parts.main).toBe("Ja, passt.");
    expect(parts.trimmed).toBe("> Passt Dienstag?\n> Anna");
  });

  it("cuts at an Outlook reply header block", () => {
    const parts = splitEmailBody(
      "Sehe ich auch so.\n\nVon: Max Muster <max@kunde.de>\nGesendet: Dienstag, 12. August 2026 09:14\nAn: Lars\nBetreff: AW: Angebot\n\nPasst Dienstag?",
    );
    expect(parts.main).toBe("Sehe ich auch so.");
    expect(parts.trimmed).toContain("Von: Max Muster");
    expect(parts.trimmed).toContain("Betreff: AW: Angebot");
  });

  it("does not read a Von: line as a reply header without a sent date", () => {
    const body =
      "Von: der Messe habe ich drei Kontakte mitgebracht.\nAlle drei wollen ein Angebot.";
    const parts = splitEmailBody(body);
    expect(parts.main).toBe(body);
    expect(parts.trimmed).toBe("");
  });

  it("keeps a message that is nothing but a greeting", () => {
    const parts = splitEmailBody("Viele Grüße\nAnna");
    expect(parts.main).toBe("Viele Grüße\nAnna");
    expect(parts.trimmed).toBe("");
  });

  it("keeps a message that is only a quoted forward", () => {
    const parts = splitEmailBody("> Passt Dienstag?\n> Anna");
    expect(parts.main).toBe("> Passt Dienstag?\n> Anna");
    expect(parts.trimmed).toBe("");
  });

  it("keeps the message when the preamble is followed only by a signature", () => {
    const parts = splitEmailBody(
      "From: anna@kunde.de\nTo: lars@gradion.com\n\n-- \nAnna Berger",
    );
    expect(parts.header).toBe("From: anna@kunde.de\nTo: lars@gradion.com");
    expect(parts.main).toBe("-- \nAnna Berger");
    expect(parts.trimmed).toBe("");
  });

  it("returns empty parts for an empty body", () => {
    expect(splitEmailBody("")).toEqual({
      header: "",
      main: "",
      trimmed: "",
      tail: "none",
    });
    expect(splitEmailBody("   \n  ")).toEqual({
      header: "",
      main: "",
      trimmed: "",
      tail: "none",
    });
  });

  it("cuts at the first boundary when a mail has both a signature and a quote", () => {
    const parts = splitEmailBody(
      "Kurz zur Rückfrage: ja.\n\nViele Grüße\nAnna\n\nAm 12.08.2026 schrieb Max:\n> Passt Dienstag?",
    );
    expect(parts.main).toBe("Kurz zur Rückfrage: ja.");
    expect(parts.trimmed).toContain("Viele Grüße");
    expect(parts.trimmed).toContain("> Passt Dienstag?");
    // A signature comes FIRST here, so that is what the tail opens with. The
    // quote under it travels along, which is why one label for both was wrong.
    expect(parts.tail).toBe("signature");
  });

  // The case that shipped broken, taken verbatim from a captured message: a
  // sign-off and no quoted history anywhere. The tail said "quote" by omission,
  // so the drawer folded the sender's own name behind "show quoted history"
  // and a reader had no reason to press it.
  it("names a sign-off with no quoted history as a signature", () => {
    const parts = splitEmailBody(
      "Hallo zusammen,\n\nanbei die Zusammenfassung von gestern.\n\nIch schicke bis Ende der Woche eine Aufwandsschätzung.\n\nViele Grüße\nBảo",
    );
    expect(parts.main).toBe(
      "Hallo zusammen,\n\nanbei die Zusammenfassung von gestern.\n\nIch schicke bis Ende der Woche eine Aufwandsschätzung.",
    );
    expect(parts.trimmed).toBe("Viele Grüße\nBảo");
    expect(parts.tail).toBe("signature");
  });

  it("names a quoted reply with no sign-off as a quote", () => {
    const parts = splitEmailBody(
      "Ja, gerne.\n\nAm 1. September schrieb Ana:\n> Passt Dienstag?",
    );
    expect(parts.main).toBe("Ja, gerne.");
    expect(parts.tail).toBe("quote");
  });

  it("names a body that is all message as having no tail", () => {
    const parts = splitEmailBody("Ja, Dienstag passt.");
    expect(parts.trimmed).toBe("");
    expect(parts.tail).toBe("none");
  });
});

describe("emailSummaryText", () => {
  it("collapses the message to one line without the preamble or sign-off", () => {
    const summary = emailSummaryText(
      "From: anna@kunde.de\nTo: lars@gradion.com\n\nKönnen wir\nDienstag sprechen?\n\nMit freundlichen Grüßen\nAnna Berger",
    );
    expect(summary).toBe("Können wir Dienstag sprechen?");
  });

  it("falls back to the whole body rather than returning nothing", () => {
    expect(emailSummaryText("> Passt Dienstag?")).toBe("> Passt Dienstag?");
    expect(emailSummaryText("")).toBe("");
  });
});

describe("boundaries that must not fire", () => {
  it("keeps a sentence that opens with mobile-client wording", () => {
    const body =
      "Kurzes Update:\nSent from my perspective, the contract is not ready.\nBitte noch nicht rausschicken.";
    const parts = splitEmailBody(body);
    expect(parts.main).toBe(body);
    expect(parts.trimmed).toBe("");
  });

  it("still folds the real mobile-client footer", () => {
    const parts = splitEmailBody("Passt.\n\nSent from my iPhone");
    expect(parts.main).toBe("Passt.");
    expect(parts.trimmed).toBe("Sent from my iPhone");
  });

  it("keeps a body that is nothing but the From/To preamble", () => {
    const body = "From: a@example.com\nTo: b@example.com\n\n";
    const parts = splitEmailBody(body);
    expect(parts.main).not.toBe("");
    expect(emailSummaryText(body)).not.toBe("");
  });
});

// The cases the SERVER's table already held and this one did not.
//
// The Go table's header promised a gate holding both sides to one set of
// bodies. That gate did not exist; when it was written it found the two tables
// testing largely different rules — thirteen bodies here, fourteen there, and
// almost no overlap. Each case below was run against the Go splitter before
// being written down, so this closes a testing gap rather than a behavioural
// disagreement: the two implementations already answer these the same way.
//
// backend/gates/frontendemailtext_test.go now fails if either side adds a body
// the other does not have.
describe("the bodies the server's table holds", () => {
  it("opens the signature at a sign-off over a long company footer", () => {
    const parts = splitEmailBody(
      "Thursday 10:00 works for us.\n\nBeste Grüße/ Best Regards\n\nTom Weber\n\nWould you like to schedule an appointment? Use my scheduler.\n\n\n\nTom Weber\nBusiness Development Manager\ntom.weber@example.com\n+49 000 0000000\nwww.example.com\nExample GmbH\nExample Holding GmbH\nMusterstrasse 1\n00000 Musterstadt, Germany\nGeschäftsführer: Max Muster\nAmtsgericht Musterstadt, HRB 00000\nThis email and its attachments may contain confidential information intended only for the recipient.",
    );
    expect(parts.main).toBe("Thursday 10:00 works for us.");
    expect(parts.trimmed).toContain("Amtsgericht Musterstadt");
    expect(parts.tail).toBe("signature");
  });

  it("opens the signature at a sign-off over a long quoted mail", () => {
    const parts = splitEmailBody(
      "Ja, passt.\n\nViele Grüße\nAnna\n\nAm 12.08.2026 schrieb Max:\n> Zeile 1\n> Zeile 2\n> Zeile 3\n> Zeile 4\n> Zeile 5\n> Zeile 6\n> Zeile 7\n> Zeile 8\n> Zeile 9\n> Zeile 10\n> Zeile 11\n> Zeile 12\n> Zeile 13\n> Zeile 14",
    );
    expect(parts.main).toBe("Ja, passt.");
    expect(parts.tail).toBe("signature");
  });

  it("keeps a sign-off phrase that opens a long message", () => {
    const body =
      "Many thanks for the call today.\nPunkt 1.\nPunkt 2.\nPunkt 3.\nPunkt 4.\nPunkt 5.\nPunkt 6.\nPunkt 7.\nPunkt 8.\nPunkt 9.\nPunkt 10.\nPunkt 11.\nPunkt 12.\nPunkt 13.\nPunkt 14.\nPunkt 15.\nPunkt 16.\nPunkt 17.\nPunkt 18.\nPunkt 19.\nPunkt 20.";
    const parts = splitEmailBody(body);
    expect(parts.main).toBe(body);
    expect(parts.tail).toBe("none");
  });

  it("reads a plain body as all message", () => {
    const parts = splitEmailBody("Können wir Dienstag sprechen?");
    expect(parts.main).toBe("Können wir Dienstag sprechen?");
    expect(parts.tail).toBe("none");
  });

  it("opens the signature at the RFC 3676 delimiter", () => {
    const parts = splitEmailBody(
      "Passt bei mir.\n\n--\nAna Sommer\nGeschäftsführerin",
    );
    expect(parts.main).toBe("Passt bei mir.");
    expect(parts.trimmed).toBe("--\nAna Sommer\nGeschäftsführerin");
    expect(parts.tail).toBe("signature");
  });

  it("closes the message at a German sign-off near the end", () => {
    const parts = splitEmailBody("Danke für das Angebot.\n\nViele Grüße\nAna");
    expect(parts.main).toBe("Danke für das Angebot.");
    expect(parts.trimmed).toBe("Viele Grüße\nAna");
    expect(parts.tail).toBe("signature");
  });

  it("a confidentiality notice folds away from the dated fact above it", () => {
    const parts = splitEmailBody(
      "Wir unterschreiben am 15. Dezember.\n\nThis email and any attachments are confidential and may be privileged.",
    );
    expect(parts.main).toBe("Wir unterschreiben am 15. Dezember.");
    expect(parts.trimmed).toBe(
      "This email and any attachments are confidential and may be privileged.",
    );
    expect(parts.tail).toBe("signature");
  });

  it("lets an attribution line travel with the quote it introduces", () => {
    const parts = splitEmailBody(
      "Ja, gerne.\n\nAm 1. September schrieb Ana:\n> Passt Dienstag?",
    );
    expect(parts.main).toBe("Ja, gerne.");
    expect(parts.trimmed).toBe(
      "Am 1. September schrieb Ana:\n> Passt Dienstag?",
    );
    expect(parts.tail).toBe("quote");
  });

  it("needs the sent-date neighbour for an Outlook block", () => {
    const parts = splitEmailBody(
      "Siehe unten.\n\nVon: Ana Sommer\nGesendet: Montag, 1. September\nAn: Lars\n\nPasst Dienstag?",
    );
    expect(parts.main).toBe("Siehe unten.");
    expect(parts.tail).toBe("quote");
  });

  it("reads a Von: line without a sent-date as prose", () => {
    const body = "Von: uns beiden kam bisher keine Antwort.";
    expect(splitEmailBody(body).main).toBe(body);
  });

  it("matches mobile boilerplate as a whole line, not a prefix", () => {
    const body = "Sent from my perspective the contract is not ready";
    expect(splitEmailBody(body).main).toBe(body);
  });

  it("folds the mobile footer when it is the whole line", () => {
    const parts = splitEmailBody("Passt.\n\nSent from my iPhone");
    expect(parts.main).toBe("Passt.");
    expect(parts.trimmed).toBe("Sent from my iPhone");
    expect(parts.tail).toBe("signature");
  });

  it("keeps a greeting alone as a message", () => {
    expect(splitEmailBody("Danke!").main).toBe("Danke!");
  });

  it("keeps a body that is only a quote as its own text", () => {
    expect(splitEmailBody("> Passt Dienstag?").main).toBe("> Passt Dienstag?");
  });

  it("peels the capture preamble without folding the message", () => {
    const parts = splitEmailBody(
      "From: ana@example.test\nTo: lars@example.test\n\nPasst Dienstag?",
    );
    expect(parts.main).toBe("Passt Dienstag?");
  });

  it("collapses a multi-paragraph message without its sign-off", () => {
    const parts = splitEmailBody(
      "Passt Dienstag?\n\nOder Mittwoch?\n\nViele Grüße\nAna",
    );
    expect(parts.main).toBe("Passt Dienstag?\n\nOder Mittwoch?");
    expect(parts.tail).toBe("signature");
  });

  it("leaves an all-whitespace body empty", () => {
    const parts = splitEmailBody("   \n\n ");
    expect(parts.main).toBe("");
    expect(parts.tail).toBe("none");
  });
});

// A forward's first header block opens the forwarded mail, which stays in the
// message. The same block under a reply's subject is older mail and folds.
describe("splitEmailBody on a forward", () => {
  it("keeps the forwarded mail of a German Outlook forward with no forward line", () => {
    const parts = splitEmailBody(
      "Zur Info.\n\nVon: Max Muster <max@kunde.de>\nGesendet: Dienstag, 12. August 2026 09:14\nAn: Lars\nBetreff: Angebot\n\nPasst Dienstag?",
      "WG: Angebot",
    );
    expect(parts.main).toBe(
      "Zur Info.\n\nVon: Max Muster <max@kunde.de>\nGesendet: Dienstag, 12. August 2026 09:14\nAn: Lars\nBetreff: Angebot\n\nPasst Dienstag?",
    );
    expect(parts.tail).toBe("none");
  });

  it("folds the same block under a reply subject", () => {
    const parts = splitEmailBody(
      "Zur Info.\n\nVon: Max Muster <max@kunde.de>\nGesendet: Dienstag, 12. August 2026 09:14\nAn: Lars\nBetreff: Angebot\n\nPasst Dienstag?",
      "AW: Angebot",
    );
    expect(parts.main).toBe("Zur Info.");
    expect(parts.tail).toBe("quote");
  });

  it("reads a reply to a forward as a reply", () => {
    const parts = splitEmailBody(
      "Gut, dann so.\n\nFrom: Max Muster\nSent: Tuesday, 12 August 2026\nTo: Lars\n\nPasst Dienstag?",
      "Re: Fwd: Angebot",
    );
    expect(parts.main).toBe("Gut, dann so.");
    expect(parts.trimmed).toBe(
      "From: Max Muster\nSent: Tuesday, 12 August 2026\nTo: Lars\n\nPasst Dienstag?",
    );
    expect(parts.tail).toBe("quote");
  });

  it("keeps a Gmail forward line and its sender block", () => {
    const parts = splitEmailBody(
      "Siehe unten.\n\n---------- Forwarded message ---------\nFrom: Max Muster <max@kunde.de>\nDate: Tue, 12 Aug 2026 09:14\nSubject: Angebot\nTo: Lars\n\nPasst Dienstag?",
      "Fwd: Angebot",
    );
    expect(parts.main).toBe(
      "Siehe unten.\n\n---------- Forwarded message ---------\nFrom: Max Muster <max@kunde.de>\nDate: Tue, 12 Aug 2026 09:14\nSubject: Angebot\nTo: Lars\n\nPasst Dienstag?",
    );
    expect(parts.tail).toBe("none");
  });

  it("keeps a Vietnamese Gmail forward's sender block", () => {
    const parts = splitEmailBody(
      "Gửi anh xem.\n\n---------- Thư được chuyển tiếp ---------\nTừ: Nguyễn Văn An <an@kunde.vn>\nNgày: Th 3, 12 thg 8, 2026\nTiêu đề: Báo giá\nĐến: Lars\n\nThứ Ba được không?",
      "Fwd: Báo giá",
    );
    expect(parts.main).toBe(
      "Gửi anh xem.\n\n---------- Thư được chuyển tiếp ---------\nTừ: Nguyễn Văn An <an@kunde.vn>\nNgày: Th 3, 12 thg 8, 2026\nTiêu đề: Báo giá\nĐến: Lars\n\nThứ Ba được không?",
    );
    expect(parts.tail).toBe("none");
  });

  it("folds a Vietnamese Outlook block under a reply subject", () => {
    const parts = splitEmailBody(
      "Đồng ý.\n\nTừ: Nguyễn Văn An <an@kunde.vn>\nĐã gửi: Thứ Ba, 12 tháng 8, 2026 09:14\nĐến: Lars\nChủ đề: Báo giá\n\nThứ Ba được không?",
      "Re: Báo giá",
    );
    expect(parts.main).toBe("Đồng ý.");
    expect(parts.trimmed).toBe(
      "Từ: Nguyễn Văn An <an@kunde.vn>\nĐã gửi: Thứ Ba, 12 tháng 8, 2026 09:14\nĐến: Lars\nChủ đề: Báo giá\n\nThứ Ba được không?",
    );
    expect(parts.tail).toBe("quote");
  });

  it("keeps an Apple Mail block under its blank line", () => {
    const parts = splitEmailBody(
      "FYI\n\nBegin forwarded message:\n\nFrom: Max Muster <max@kunde.de>\nSubject: Angebot\nDate: 12 August 2026\nTo: Lars\n\nPasst Dienstag?",
      "Fwd: Angebot",
    );
    expect(parts.main).toBe(
      "FYI\n\nBegin forwarded message:\n\nFrom: Max Muster <max@kunde.de>\nSubject: Angebot\nDate: 12 August 2026\nTo: Lars\n\nPasst Dienstag?",
    );
    expect(parts.tail).toBe("none");
  });

  it("keeps an Outlook divider with the block under it", () => {
    const parts = splitEmailBody(
      "Zur Info.\n\n________________________________\nVon: Max Muster\nGesendet: Dienstag\nAn: Lars\n\nPasst Dienstag?",
      "WG: Angebot",
    );
    expect(parts.main).toBe(
      "Zur Info.\n\n________________________________\nVon: Max Muster\nGesendet: Dienstag\nAn: Lars\n\nPasst Dienstag?",
    );
    expect(parts.tail).toBe("none");
  });

  it("still folds the history the forwarded mail quotes", () => {
    const parts = splitEmailBody(
      "Zur Info.\n\nVon: Max Muster\nGesendet: Dienstag\nAn: Lars\n\nPasst Dienstag?\n\nVon: Lars\nGesendet: Montag\nAn: Max Muster\n\nWann passt es?",
      "WG: Angebot",
    );
    expect(parts.main).toBe(
      "Zur Info.\n\nVon: Max Muster\nGesendet: Dienstag\nAn: Lars\n\nPasst Dienstag?",
    );
    expect(parts.trimmed).toBe(
      "Von: Lars\nGesendet: Montag\nAn: Max Muster\n\nWann passt es?",
    );
  });

  it("opens on the forwarded block when the forward has no note", () => {
    const parts = splitEmailBody(
      "Von: Max Muster\nGesendet: Dienstag\nAn: Lars\n\nPasst Dienstag?\n\nVon: Lars\nGesendet: Montag\nAn: Max Muster\n\nWann passt es?",
      "FW: Angebot",
    );
    expect(parts.main).toBe(
      "Von: Max Muster\nGesendet: Dienstag\nAn: Lars\n\nPasst Dienstag?",
    );
    expect(parts.tail).toBe("quote");
  });

  it("still folds a quote right under the forwarded block", () => {
    const parts = splitEmailBody(
      "FYI\n\nFrom: Dana\nSent: Monday\nTo: Sales\nTerms.\n> Earlier message",
      "FW: Pricing",
    );
    expect(parts.main).toBe(
      "FYI\n\nFrom: Dana\nSent: Monday\nTo: Sales\nTerms.",
    );
    expect(parts.trimmed).toBe("> Earlier message");
    expect(parts.tail).toBe("quote");
  });

  it("keeps the forwarded mail under an inline reply in the note", () => {
    const parts = splitEmailBody(
      "Regarding this:\n> Please send the terms\nHere they are.\n\nFrom: Dana\nSent: Monday\nTo: Sales\n\nNet thirty.",
      "FW: Pricing",
    );
    expect(parts.main).toBe(
      "Regarding this:\n> Please send the terms\nHere they are.\n\nFrom: Dana\nSent: Monday\nTo: Sales\n\nNet thirty.",
    );
    expect(parts.tail).toBe("none");
  });

  it("opens the history at a second header right under the forwarded block", () => {
    const parts = splitEmailBody(
      "FYI\n\nFrom: Dana\nSent: Monday\nTo: Sales\nTerms.\nFrom: Sales\nSent: Friday\nTo: Dana\nOld terms.",
      "FW: Pricing",
    );
    expect(parts.main).toBe(
      "FYI\n\nFrom: Dana\nSent: Monday\nTo: Sales\nTerms.",
    );
    expect(parts.trimmed).toBe(
      "From: Sales\nSent: Friday\nTo: Dana\nOld terms.",
    );
    expect(parts.tail).toBe("quote");
  });

  it("closes only the note at a sign-off above the forwarded block", () => {
    const parts = splitEmailBody(
      "FYI\n\nBest regards\nAlice\n\nFrom: Dana\nSent: Monday\nTo: Sales\n\nTerms.",
      "FW: Pricing",
    );
    expect(parts.main).toBe(
      "FYI\n\nBest regards\nAlice\n\nFrom: Dana\nSent: Monday\nTo: Sales\n\nTerms.",
    );
    expect(parts.tail).toBe("none");
  });

  it("still folds a quote marker in a forward", () => {
    const parts = splitEmailBody(
      "Ja, passt.\n\n> Passt Dienstag?",
      "Fwd: Angebot",
    );
    expect(parts.main).toBe("Ja, passt.");
    expect(parts.trimmed).toBe("> Passt Dienstag?");
    expect(parts.tail).toBe("quote");
  });
});

describe("only quoted earlier mail leaves the message", () => {
  it("keeps the answers of an inline reply", () => {
    const body =
      "On Mon, 3 Mar 2025, Sales wrote:\n> Can you do Friday?\nFriday works.\n> And the price?\nAs quoted.";
    const parts = splitEmailBody(body);
    expect(parts.main).toBe(
      "On Mon, 3 Mar 2025, Sales wrote:\n> Can you do Friday?\nFriday works.\n> And the price?\nAs quoted.",
    );
    expect(parts.trimmed).toBe("");
    expect(parts.tail).toBe("none");
  });

  it("opens the tail at a signature above the quoted mail", () => {
    const body = "Works for us.\n\n-- \nDana Roe\n\n> Friday?";
    const parts = splitEmailBody(body);
    expect(parts.main).toBe("Works for us.");
    expect(parts.trimmed).toBe("-- \nDana Roe\n\n> Friday?");
    expect(parts.tail).toBe("signature");
  });
});
