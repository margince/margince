// @vitest-environment happy-dom

import { afterEach, describe, expect, it, vi } from "vitest";
import { hostLang, inSentence, nounWord, sayCount } from "./words";
import { speak } from "./words.testkit";

afterEach(() => {
  vi.restoreAllMocks();
});

describe("the language an embedded view speaks", () => {
  it.each([
    [["en-GB"], "en"],
    [["en-US", "de"], "en"],
    [["de-AT"], "de"],
    [["DE-ch"], "de"],
    [["vi-VN"], "vi"],
    [["fr-FR", "vi", "en"], "vi"],
    [["fr-FR"], "en"],
    [[], "en"],
  ])("reads %j as %s by its primary subtag", (languages, expected) => {
    speak(...languages);
    expect(hostLang()).toBe(expected);
  });
});

describe("a phrase and its count", () => {
  it("fills the holes of one phrase in each language", () => {
    speak("en");
    expect(sayCount("mcpApps.expiresInHours", 3)).toBe("Expires in 3 h");
    speak("de-DE");
    expect(sayCount("mcpApps.expiresInHours", 3)).toBe("Läuft in 3 Std. ab");
    speak("vi");
    expect(sayCount("mcpApps.expiresInHours", 3)).toBe("Hết hạn sau 3 giờ");
  });

  it("takes the plural form of the host language, zero and many alike", () => {
    speak("en");
    expect(sayCount("mcpApps.dealCount", 0)).toBe("0 deals");
    expect(sayCount("mcpApps.dealCount", 1)).toBe("1 deal");
    expect(sayCount("mcpApps.dealCount", 5)).toBe("5 deals");
    speak("de");
    expect(sayCount("mcpApps.dealCount", 1)).toBe("1 Deal");
    expect(sayCount("mcpApps.dealCount", 2)).toBe("2 Deals");
    speak("vi");
    expect(sayCount("mcpApps.dealCount", 1)).toBe("1 giao dịch");
    expect(sayCount("mcpApps.dealCount", 2)).toBe("2 giao dịch");
  });

  it("names a record kind, and falls back to its wire name only in English", () => {
    speak("en");
    expect(nounWord("contact")).toBe("contact");
    expect(nounWord("invoice")).toBe("invoice");
    speak("de");
    expect(nounWord("contact")).toBe("Kontakt");
    expect(nounWord("invoice")).toBe("Datensatz");
    speak("vi");
    expect(nounWord("invoice")).toBe("hồ sơ");
  });

  it("lowers a label inside a sentence except in German", () => {
    speak("en");
    expect(inSentence("Ready")).toBe("ready");
    speak("de");
    expect(inSentence("Bereit")).toBe("Bereit");
  });
});
