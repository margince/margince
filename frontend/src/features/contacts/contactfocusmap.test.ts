import { describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { UTC_ZONE } from "../../format/timezone";
import { type Translator, translate } from "../../i18n";
import { contactFocusSignals, contactFocusStatus } from "./contactfocusmap";
import { contactVerdict } from "./contactstanding";
import type { StandingWords } from "./contactstandingfigures";

type Contact360 = components["schemas"]["Contact360"];
type ContactMomentRule = components["schemas"]["ContactMomentRule"];
type Strength = components["schemas"]["RelationshipStrength"];
type Activity = components["schemas"]["Activity"];

const t: Translator = (key, params) => translate("en", key, params);
const words: StandingWords = { t, locale: "en", zone: UTC_ZONE };

const VIEW: Contact360 = {
  as_of: "2026-08-13T09:00:00Z",
  contact: {
    id: "p-1",
    full_name: "Dana Buyer",
    source: "manual",
    captured_by: "human:u-1",
    created_at: "2026-06-01T08:00:00Z",
    updated_at: "2026-08-01T08:00:00Z",
  },
  sections_omitted: [],
};

function strength(bucket: Strength["bucket"]): Strength {
  return {
    score: 20,
    bucket,
    factors: { recency: 0, frequency: 0, reciprocity: 0, direction: 0 },
    inbound_90d: 1,
    outbound_90d: 0,
  };
}

function moment(rule: ContactMomentRule): Contact360["moment"] {
  return {
    claim_key: `moment:${rule}`,
    evidence_fingerprint: "f",
    rule,
    headline: "Headline",
    why_now: `Why ${rule}`,
    confidence: "observed_fact",
    evidence: [],
    recommended_action: {
      kind: "log_activity",
      label: "Log",
      state: "available",
    },
  };
}

const mail: Activity = {
  occurred_precision: "instant",
  offers_email: false,
  id: "a-1",
  kind: "email",
  subject: "Re: retrofit timeline",
  occurred_at: "2026-08-01T09:00:00Z",
  is_done: true,
  source: "gmail",
  captured_by: "connector:gmail",
  created_at: "2026-08-01T09:00:00Z",
  updated_at: "2026-08-01T09:00:00Z",
  email_summary: {
    activity_id: "a-1",
    occurred_at: "2026-08-01T09:00:00Z",
    occurred_precision: "instant",
    version: 1,
    direction: "inbound",
    display_status: "team",
    move: "needs_reply",
    attachment_count: 0,
  },
};

function status(view: Contact360) {
  return contactFocusStatus(
    view,
    contactVerdict(view, t),
    t("record.notShown"),
  );
}

describe("contactFocusStatus", () => {
  it.each<[Strength["bucket"], string]>([
    ["weak", "warning"],
    ["none", "warning"],
    ["moderate", "success"],
    ["strong", "success"],
  ])("reads a re-engagement over a %s band in %s", (bucket, tone) => {
    const read = status({
      ...VIEW,
      moment: moment("re_engaged"),
      strength: strength(bucket),
    });
    expect(read.status.word).toBe(t("contact.moment.rule.re_engaged"));
    expect(read.status.tone).toBe(tone);
    expect(read.driving).toBe("lastFrom");
  });

  it.each<[ContactMomentRule, string | undefined]>([
    ["overdue_promise", "owe"],
    ["open_promise", "owe"],
    ["meeting_prep", "meeting"],
    ["gone_quiet", "lastFrom"],
    ["missing_next_step", "deal"],
    ["job_change", undefined],
  ])("lights the signal the %s rung rests on", (rule, driving) => {
    expect(
      status({ ...VIEW, moment: moment(rule), strength: strength("strong") })
        .driving,
    ).toBe(driving);
  });

  it("says the reading is not shown when both readings are withheld", () => {
    expect(status(VIEW).status).toEqual({
      word: t("record.notShown"),
      tone: "neutral",
    });
  });
});

describe("contactFocusSignals", () => {
  it("reads when they last wrote from the served clock, not the ring's", () => {
    const [lastFrom] = contactFocusSignals(
      {
        ...VIEW,
        last_inbound_at: "2026-08-01T09:00:00Z",
        last_inbound_activity_id: mail.id,
        strength: {
          ...strength("weak"),
          last_interaction: "2026-08-12T09:00:00Z",
        },
        activities: { data: [mail], page: { has_more: false } },
      },
      words,
      0,
    );
    expect(lastFrom).toMatchObject({
      key: "lastFrom",
      label: t("contact.focus.lastFrom"),
      value: "1 Aug",
      detail: `${t("timeline.kind.email")} · 12 days ago`,
    });
  });

  it("names the kind of the row the read cites, not one that shares its time", () => {
    const [lastFrom] = contactFocusSignals(
      {
        ...VIEW,
        last_inbound_at: mail.occurred_at,
        last_inbound_activity_id: "a-cited",
        activities: { data: [mail], page: { has_more: false } },
      },
      words,
      0,
    );
    expect(lastFrom?.detail).toBe("12 days ago");
  });

  it("says no message is visible rather than that nobody wrote", () => {
    const [lastFrom] = contactFocusSignals(VIEW, words, 0);
    expect(lastFrom?.value).toBe("Not yet");
  });

  it("counts a reply owed on any channel, not only an email flagged", () => {
    const owe = contactFocusSignals(
      { ...VIEW, activities: { data: [], page: { has_more: false } } },
      words,
      1,
    )[1];
    expect(owe).toMatchObject({
      key: "owe",
      value: "1 reply",
      tone: "warning",
    });
  });

  it("owes a reply on a re-engagement the flags have not caught", () => {
    const owe = contactFocusSignals(
      {
        ...VIEW,
        moment: moment("re_engaged"),
        activities: { data: [], page: { has_more: false } },
      },
      words,
      0,
    )[1];
    expect(owe?.value).toBe("1 reply");
  });

  it("says nothing is owed when no reply and no promise is open", () => {
    const owe = contactFocusSignals(
      { ...VIEW, activities: { data: [], page: { has_more: false } } },
      words,
      0,
    )[1];
    expect(owe?.value).toBe(t("contact.focus.oweNone"));
  });

  it("reads the four signals in order, never an empty value", () => {
    const signals = contactFocusSignals(
      {
        ...VIEW,
        last_inbound_at: "2026-08-01T09:00:00Z",
        activities: { data: [mail], page: { has_more: false } },
        commercial: { committee: [], related_deals: [] },
      },
      words,
      0,
    );
    expect(signals.map((signal) => [signal.key, signal.value])).toEqual([
      ["lastFrom", "1 Aug"],
      ["owe", "1 reply"],
      ["deal", "None"],
      ["meeting", "None booked"],
    ]);
  });

  it("says each signal as a whole sentence for a page that prints them as prose", () => {
    const signals = contactFocusSignals(
      {
        ...VIEW,
        last_inbound_at: "2026-08-01T09:00:00Z",
        activities: { data: [mail], page: { has_more: false } },
        commercial: { committee: [], related_deals: [] },
      },
      words,
      0,
    );
    expect(signals.map((signal) => signal.sentence)).toEqual([
      "They last wrote 12 days ago, on 1 Aug.",
      "You owe one reply.",
      "No deal is open with them.",
      "No meeting is booked.",
    ]);
  });

  it("says a withheld section is not shown rather than none", () => {
    const signals = contactFocusSignals(
      {
        ...VIEW,
        sections_omitted: [
          "last_touch",
          "activities",
          "commercial",
          "next_meeting",
        ],
      },
      words,
      0,
    );
    expect(new Set(signals.map((signal) => signal.value))).toEqual(
      new Set([t("record.notShown")]),
    );
  });
});
