import { describe, expect, it } from "vitest";
import { HUMAN_SENSE_KEYS } from "../testing/record-noun.fixtures";
import { visibleWords } from "../testing/record-noun.testkit";
import { de } from "./de";
import { en } from "./en";
import { vi } from "./vi";

// The contact record is NAMED a contact, and this holds that name across the
// whole catalog in both directions.
//
// One way: every key that offers the record TYPE as a thing to pick, count,
// file under or navigate to carries the contact noun. That set is written down
// here and nowhere else, because nothing in a catalog marks which key names a
// record type — "Contacts" as a tab and "contacts" as a table unit are one
// string each to a sweep. A label that names this type and is missing from the
// list is free to drift to a second word, so add it.
//
// The other way: no value in any catalog says people / person / Person /
// người. The exception is a key that testing/record-noun.fixtures.ts lists,
// where the word means a HUMAN BEING rather than the record. Those keys are
// grouped by the reason the word stays. The lists are exhaustive per locale
// and are held from both sides. An entry whose value no longer carries the
// word is stale and must go, so no exception outlives the sentence that
// earned it.
//
// Half a rename is what puts two names for one record on one screen, and each
// half looks correct on its own.
type Catalog = Record<string, string>;

const RECORD_TYPE_NAME_KEYS = [
  "nav.contacts",
  "search.group.contact",
  "search.kind.contact",
  "filters.tab.contacts",
  "filters.matchContacts_one",
  "filters.matchContacts_other",
  "filters.new.contacts",
  "filters.library.records.contact_one",
  "filters.library.records.contact_other",
  "filters.library.noTypeHits.contacts",
  "filters.library.savedOn.contacts",
  "filters.switch.body.contacts",
  "tab.contacts",
  "tagResult.contacts",
  "import.object.contact",
  "company.contactCount",
  "users.access.object.contact",
  "backfill.statContacts",
  "ob.digest.contacts",
  "ob.conv.triage.contactsLabel",
  "unit.contacts",
  "create.contact",
  "merge.contact",
  "privacy.contact",
  "cf.obj.contact",
  "co.brief.cite.contact",
  "co.brief.cite.contact.many",
  "senders.colRecord",
  "acctCoverage.contact",
  "lead.qualify.contact",
  "approval.field.contact_name",
  "provider.backlogRemaining_one",
  "provider.backlogRemaining_other",
  // The one sentence that names the type rather than labelling it: it tells a
  // reader what a lead turns into, so it drifts the way a label does and costs
  // more when it does.
  "lead.segregation",
];

const RECORD_NOUN: Record<string, RegExp> = {
  en: /\bcontacts?\b/i,
  de: /kontakt/i,
  vi: /liên hệ/i,
};

const RETIRED_NOUN: Record<string, RegExp> = {
  en: /\bpeople\b|\bpersons?\b/i,
  de: /\bperson(en)?\b/i,
  // "Người phụ trách" is the owner's label, a colleague.
  vi: /(?<!\p{L})người(?!\p{L}| (?:đang )?phụ trách)/iu,
};

const CATALOGS: Record<string, Catalog> = { en, de, vi };

describe.each(Object.keys(CATALOGS))(
  "%s names the record a contact",
  (locale) => {
    const catalog = CATALOGS[locale];
    const noun = RECORD_NOUN[locale];
    const retired = RETIRED_NOUN[locale];
    const humanSense = new Set(HUMAN_SENSE_KEYS[locale]);

    it("every key that names the record type carries the noun", () => {
      const missing = RECORD_TYPE_NAME_KEYS.filter(
        (key) => !(key in catalog) || !noun.test(visibleWords(catalog[key])),
      );
      expect(missing).toEqual([]);
    });

    it("no value outside the human-sense list carries the retired noun", () => {
      const stale = Object.keys(catalog).filter(
        (key) =>
          !humanSense.has(key) && retired.test(visibleWords(catalog[key])),
      );
      expect(stale).toEqual([]);
    });

    it("every human-sense key still carries the word it is listed for", () => {
      const spent = [...humanSense].filter(
        (key) => !(key in catalog) || !retired.test(visibleWords(catalog[key])),
      );
      expect(spent).toEqual([]);
    });

    it("no key that names the record type is on the human-sense list", () => {
      const exempted = RECORD_TYPE_NAME_KEYS.filter((key) =>
        humanSense.has(key),
      );
      expect(exempted).toEqual([]);
    });
  },
);
