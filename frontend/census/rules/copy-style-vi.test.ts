// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { en } from "../../src/i18n/en";
import { vi } from "../../src/i18n/vi";
import { plantedFindings } from "../tree";
import {
  CONCEPT_WORDS,
  companyCopy,
  copyFindings,
  coreCatalog,
  englishGate,
  germanCatalogs,
  rule,
  type Voices,
} from "./copy-style-vi.census";

const voices: Voices = {
  agentSpeaks: "ob.conv.",
  controllerSpeaks: "privacynotice.",
  spokenByTheReader: new Set(["prefs.wording.mine"]),
  spokenByTheReaderPrefixes: ["prefs.wording.", "trial.mail."],
  readByAnOutsider: ["book."],
  serverWorded: new Set(["confirm.server"]),
};

// The Vocabulary table's Never column, as the style page writes one row.
const cells = [" `bản ghi` for a record (bản ghi DNS keeps it) "];

const findings = (catalog: Record<string, string>, english = {}) =>
  copyFindings(
    [
      {
        source: "vi.ts",
        catalog: { "book.title": "Đặt lịch", ...catalog },
        english,
      },
    ],
    voices,
    cells,
  );

const check = (found: readonly string[], name: string) =>
  found.filter((line) => line.startsWith(`${name}: `));

describe("the vi copy checks, over planted catalogs", () => {
  it("distinguishes archive from retention and storage", () => {
    const english = {
      archive: "Archive activity",
      archived: "This record is archived",
      retention: "Retention",
      storage: "File storage",
      mixed: "Archived records under a legal hold keep their retention period",
    };
    expect(
      findings(
        {
          archive: "Chuyển hoạt động vào kho lưu trữ",
          archived: "Hồ sơ trong kho lưu trữ",
          retention: "Lưu trữ",
          storage: "Lưu trữ tệp",
          mixed:
            "Mục trong kho lưu trữ giữ thời hạn lưu trữ và lưu trữ pháp lý",
        },
        english,
      ),
    ).toEqual([]);
    expect(
      check(
        findings(
          { archive: "Lưu trữ hoạt động", archived: "Hồ sơ đã lưu trữ" },
          english,
        ),
        "uses kho lưu trữ for archive and reserves lưu trữ for retention",
      ),
    ).toHaveLength(2);
  });

  it("pass clean copy", () => {
    expect(findings({ "a.b": "Lưu thay đổi" })).toEqual([]);
  });

  it("passes a range of figures joined by a hyphen", () => {
    expect(findings({ "a.b": "{first}-{last} trong {count}" })).toEqual([]);
  });

  it("refuses a range whose hyphen is spaced", () => {
    expect(
      check(
        findings({ "a.b": "{first} - {last} trong {count}" }),
        "uses no en dash, em dash, double hyphen or spaced hyphen",
      ),
    ).toHaveLength(1);
  });

  it.each([
    ["is NFC", "Lưu thay đổi".normalize("NFD")],
    ["marks the tone of an open oa, oe and uy on the first vowel", "Hoà"],
    ["marks the tone on the second vowel before a final consonant", "tóan"],
    ["uses no en dash, em dash, double hyphen or spaced hyphen", "A – B"],
    ["uses no en dash, em dash, double hyphen or spaced hyphen", "A \u2012 B"],
    ["uses no en dash, em dash, double hyphen or spaced hyphen", "A \u2015 B"],
    ["uses no en dash, em dash, double hyphen or spaced hyphen", "A \u2e3a B"],
    ["uses no en dash, em dash, double hyphen or spaced hyphen", "A \u2e3b B"],
    ["uses no en dash, em dash, double hyphen or spaced hyphen", "A \ufe58 B"],
    ["uses no en dash, em dash, double hyphen or spaced hyphen", "A \ufe63 B"],
    ["uses no en dash, em dash, double hyphen or spaced hyphen", "A \uff0d B"],
    ["spells an ellipsis as the one character …", "Đang tải..."],
    ["uses no exclamation mark", "Xong!"],
    ["quotes with “…” and ’ only", 'Mở "tệp"'],
    ["has no double space", "Lưu  lại"],
    ["uses no abbreviation or ampersand", "A & B"],
    ["never speaks as chúng ta or mình", "Chúng ta lưu"],
    ["never addresses anyone as quý vị, anh/chị or kính thưa", "Kính thưa"],
    [
      "says quý khách and vui lòng only where an outsider reads",
      "Vui lòng lưu",
    ],
    ["capitalises bạn and quý khách only where a sentence opens", "Lưu Bạn"],
    ["uses no retired word", "Mở bản ghi"],
    ["says thất bại only in a sentence, never in a short value", "Thất bại"],
  ])("refuses copy that breaks %s", (name, value) => {
    expect(check(findings({ "a.b": value }), name)).toHaveLength(1);
  });

  it("uses Thất bại for lost deals and their totals", () => {
    expect(findings({ "deals.statusLost": "Thất bại" })).toEqual([]);
    expect(findings({ "a.b": "{lost} deal thất bại" })).toEqual([]);
    expect(
      check(
        findings({
          "deals.statusLost": "Thua",
        }),
        "uses the retired word thua for a lost deal",
      ),
    ).toHaveLength(1);
  });

  it("keeps the ordinary compound of a retired word", () => {
    expect(findings({ "a.b": "Sửa bản ghi DNS" })).toEqual([]);
  });

  it("leaves server-worded keys to the server copy", () => {
    expect(findings({ "confirm.server": "Chúng ta đồng ý" })).toEqual([]);
  });

  it("says tôi only where an English me or a speaker allows it", () => {
    expect(
      check(
        findings({ "a.b": "Giao cho tôi" }, { "a.b": "Assign" }),
        "says tôi only for the onboarding agent, a consent statement or an English me",
      ),
    ).toHaveLength(1);
    expect(
      findings({ "a.b": "Giao cho tôi" }, { "a.b": "Assign to me" }),
    ).toEqual([]);
    expect(findings({ "ob.conv.hi": "Tôi giúp" })).toEqual([]);
  });

  it("refuses bạn where an outsider reads", () => {
    expect(
      check(
        findings({ "book.hi": "Bạn đặt lịch" }),
        "never says bạn where an outsider reads",
      ),
    ).toHaveLength(1);
  });

  it("writes the _one arm as the _other arm", () => {
    expect(
      check(
        findings(
          { "a.n_one": "{n} mục", "a.n_other": "{n} các mục" },
          { "a.n_one": "{n} item", "a.n_other": "{n} items" },
        ),
        "writes the _one arm as the _other arm",
      ),
    ).toHaveLength(1);
  });

  it("names an outsider family no catalog key carries", () => {
    expect(
      copyFindings(
        [{ source: "vi.ts", catalog: { "a.b": "Lưu" }, english: {} }],
        voices,
        cells,
      ),
    ).toEqual(["every outsider family names a key the catalogs carry: book."]);
  });

  it("refuses a unit value that is its English", () => {
    const found = copyFindings(
      [
        { source: "vi.ts", catalog: { "book.a": "Lưu" }, english: {} },
        {
          source: "unit/vi.json",
          catalog: { "u.a": "Save draft" },
          english: { "u.a": "Save draft" },
        },
      ],
      voices,
      cells,
    );
    expect(check(found, "ships no unit value as its English")).toHaveLength(1);
  });
});

describe("the words the Vocabulary table retires", () => {
  const retiredByThePage = (value: string) =>
    check(
      copyFindings(
        [{ source: "vi.ts", catalog: { "book.a": value }, english: {} }],
        voices,
      ),
      "uses no retired word",
    );

  it.each([
    "Cập nhật phòng giao dịch",
    "Người chịu trách nhiệm",
    "Thành viên chịu trách nhiệm",
    "Trợ lý AI",
    "Nhờ trợ lý quyết định",
    "Chưa ghi nhận tác nhân",
    "Ai thuộc hội đồng mua hàng",
    "Độ bao phủ",
    "Chủ động tìm kiếm",
    "Im lặng {age}",
    "Quan hệ đã im ắng",
    "Quay lại Analytics",
    "Phòng giao\u00a0dịch",
    "Độ bao\nphủ",
  ])("refuses %s", (value) => {
    expect(retiredByThePage(value)).toHaveLength(1);
  });

  it.each([
    "Tôi chịu trách nhiệm gửi thư này",
    "Email giao dịch",
    "Chủ sở hữu nhóm Claude",
    "Để sau",
  ])("passes %s", (value) => {
    expect(retiredByThePage(value)).toEqual([]);
  });
});

describe("the old words the English names a concept for", () => {
  const oldWord = (concept: string, value: string, english: string) =>
    check(
      copyFindings(
        [
          {
            source: "vi.ts",
            catalog: { "book.a": value },
            english: { "book.a": english },
          },
        ],
        voices,
        cells,
      ),
      `uses the old word for ${concept}`,
    );

  it.each([
    ["deal", "Giao dịch", "Deal"],
    ["deal", "Xem lịch sử cơ hội", "Review deal history"],
    ["pipeline", "Quy trình bán hàng", "Pipeline"],
    ["snooze", "Để sau", "Snooze"],
    ["owner", "Chủ sở hữu", "Owner"],
    ["owner", "Người sở hữu hồ sơ", "Record owner"],
    ["owner", "Phụ trách", "Ownership"],
    ["reindex", "Lập chỉ mục lại", "Reindex changes"],
    ["reindex", "Đang lập lại chỉ mục…", "Reindexing…"],
    ["deal", "Giao\u00a0dịch", "Deals"],
    ["pipeline", "Quy\ntrình", "Pipeline"],
  ])("refuses the old word for %s: %s", (concept, value, english) => {
    expect(oldWord(concept, value, english)).toHaveLength(1);
  });

  it.each([
    ["deal", "Email giao dịch", "Transactional email"],
    ["snooze", "Để sau", "Not now"],
    ["pipeline", "Quy trình tự động", "Automated process"],
    ["owner", "{owner} phụ trách deal", "{owner} owns the deal"],
  ])("passes the other sense of the %s word: %s", (concept, value, english) => {
    expect(oldWord(concept, value, english)).toEqual([]);
  });

  it.each(CONCEPT_WORDS)(
    "every $concept exemption is still spent",
    ({ english, refused, exempt }) => {
      const catalog: Record<string, string> = vi;
      const source: Record<string, string> = en;
      const idle = Object.keys(exempt).filter(
        (key) =>
          !(
            english.test(source[key] ?? "") && refused.test(catalog[key] ?? "")
          ),
      );
      expect(idle).toEqual([]);
    },
  );
});

describe("the copy-style-vi rule", () => {
  // Voice policies are planted with their real text.
  const real = (path: string) => ({
    path,
    area: path.includes("/scripts/") ? ("scripts" as const) : ("src" as const),
    text: readFileSync(path, "utf8"),
  });

  it.each([
    ["Mình gửi", 0],
    ["Phía mình", 1],
  ])("lets the outgoing side say only Mình gửi, not %s", (value, refused) => {
    const found = findings({ "standing.timeline.ours": value });
    expect(check(found, "never speaks as chúng ta or mình")).toHaveLength(
      refused,
    );
  });

  it.each([
    ["meeting.calledOffBy.us", false],
    ["unrelated.value", true],
  ])("keeps the reader’s company voice scoped to %s", (key, rejected) => {
    const found = plantedFindings(rule, [
      {
        path: coreCatalog,
        area: "src",
        text: `export const vi = { "${key}": "Phía mình" };`,
      },
      real(englishGate),
      real(companyCopy),
      real(germanCatalogs),
    ]);
    expect(check(found, "never speaks as chúng ta or mình").length > 0).toBe(
      rejected,
    );
  });

  it("reads the core catalog from the tree and refuses a planted value", () => {
    const found = plantedFindings(rule, [
      {
        path: coreCatalog,
        area: "src",
        text: 'export const vi = { "book.title": "Đặt lịch!" };',
      },
      real(englishGate),
      real(companyCopy),
      real(germanCatalogs),
    ]);
    expect(check(found, "uses no exclamation mark")).toEqual([
      'uses no exclamation mark: frontend/src/i18n/vi.ts book.title: "Đặt lịch!"',
    ]);
  });
});
