import { describe, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { UTC_ZONE } from "../../format/timezone";
import { type Translator, translate } from "../../i18n";
import { bucketLabel } from "../../lib/bucketlabel";
import { directionSentence } from "./contactrail";
import { contactDims, contactVerdict } from "./contactstanding";
import {
  contactFigures,
  contactGap,
  contactTimelineEvents,
  type StandingWords,
} from "./contactstandingfigures";

type Contact360 = components["schemas"]["Contact360"];
type ContactMomentRule = components["schemas"]["ContactMomentRule"];
type Strength = components["schemas"]["RelationshipStrength"];
type Claim = components["schemas"]["ConversationClaim"];

const t: Translator = (key, params) => translate("en", key, params);
const words: StandingWords = { t, locale: "en", zone: UTC_ZONE };

const AS_OF = "2026-08-13T09:00:00Z";
const VIEW: Contact360 = {
  as_of: AS_OF,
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

function strength(bucket: Strength["bucket"], score: number): Strength {
  return {
    score,
    bucket,
    factors: { recency: 0, frequency: 0, reciprocity: 0, direction: 0 },
    inbound_90d: 4,
    outbound_90d: 6,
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

function promise(id: string, due: string | null): Claim {
  return {
    id,
    kind: "commitment_ours",
    body: `Promise ${id}`,
    source_activity_id: "a-1",
    occurred_precision: "instant",
    source_quote: "We will send it",
    status: "open",
    needs_review: false,
    due_at: due,
  };
}

describe("contactVerdict", () => {
  it.each<[ContactMomentRule, string]>([
    ["overdue_promise", "danger"],
    ["gone_quiet", "danger"],
    ["awaiting_reply", "neutral"],
    ["open_promise", "warning"],
    ["missing_next_step", "warning"],
    ["meeting_prep", "warning"],
    ["job_change", "warning"],
    ["public_signal", "warning"],
    ["re_engaged", "success"],
    ["thin_relationship", "neutral"],
  ])(
    "reads the %s rung in %s, without repeating the Next bar's reason",
    (rule, tone) => {
      const verdict = contactVerdict(
        { ...VIEW, moment: moment(rule), strength: strength("strong", 80) },
        t,
      );
      expect(verdict).toMatchObject({
        word: t(`contact.moment.rule.${rule}`),
        tone,
      });
      expect(verdict?.sentence).not.toBe(`Why ${rule}`);
    },
  );

  it.each<[Strength["bucket"], string, string]>([
    ["strong", "Strong", "success"],
    ["moderate", "Moderate", "warning"],
    ["weak", "Weak", "danger"],
  ])("reads a %s band when nothing is asked", (bucket, word, tone) => {
    const verdict = contactVerdict(
      {
        ...VIEW,
        moment: moment("nothing_needed"),
        strength: strength(bucket, 40),
      },
      t,
    );
    expect(verdict?.word).toBe(word);
    expect(verdict?.tone).toBe(tone);
  });

  it("names missing shared interactions beside a readable last touch", () => {
    expect(
      contactVerdict(
        {
          ...VIEW,
          last_inbound_at: AS_OF,
          last_touch_basis: "readable_by_caller",
          strength: { ...strength("none", 0), inbound_90d: 0, outbound_90d: 0 },
        },
        t,
      ),
    ).toEqual({
      word: "No shared interactions yet",
      sentence: t("contact.verdict.noExchange"),
      tone: "neutral",
    });
  });

  it("falls back to the quiet rung's word when the strength is withheld", () => {
    expect(
      contactVerdict(
        {
          ...VIEW,
          moment: moment("nothing_needed"),
          sections_omitted: ["strength"],
        },
        t,
      ),
    ).toEqual({
      word: t("contact.moment.rule.nothing_needed"),
      sentence: t("contact.verdict.nothingOwed"),
      tone: "neutral",
    });
  });

  // The sentence under a moment's heading never points the other way from it.
  it.each<[ContactMomentRule, Contact360["relationship_changes"], string]>([
    [
      "gone_quiet",
      [
        {
          kind: "warmed",
          at: AS_OF,
          from_bucket: "weak",
          to_bucket: "moderate",
        },
      ],
      "The relationship moved from weak to moderate.",
    ],
    [
      "overdue_promise",
      [{ kind: "replied_after_gap", at: AS_OF, days: 30 }],
      "They replied after 30 quiet days.",
    ],
    [
      "re_engaged",
      [
        {
          kind: "cooled",
          at: AS_OF,
          from_bucket: "strong",
          to_bucket: "moderate",
        },
      ],
      "The relationship cooled from strong to moderate.",
    ],
    [
      "re_engaged",
      [{ kind: "went_quiet", at: AS_OF, days: 45 }],
      "No activity for 45 days.",
    ],
  ])(
    "puts no contrary change under the %s heading",
    (rule, changes, contrary) => {
      const verdict = contactVerdict(
        {
          ...VIEW,
          moment: moment(rule),
          strength: strength("moderate", 54),
          relationship_changes: changes,
        },
        t,
      );
      expect(verdict?.word).toBe(t(`contact.moment.rule.${rule}`));
      expect(verdict?.sentence).toBeDefined();
      expect(verdict?.sentence).not.toBe(contrary);
    },
  );

  // The wire orders changes by consequence, not by time, so the newest one
  // sits last here and the oldest agreeing one first.
  it("takes the newest change that agrees with the heading", () => {
    const verdict = contactVerdict(
      {
        ...VIEW,
        moment: moment("gone_quiet"),
        strength: strength("moderate", 54),
        relationship_changes: [
          {
            kind: "cooled",
            at: "2026-07-01T09:00:00Z",
            from_bucket: "strong",
            to_bucket: "moderate",
          },
          {
            kind: "warmed",
            at: "2026-08-12T09:00:00Z",
            from_bucket: "weak",
            to_bucket: "moderate",
          },
          {
            kind: "cooled",
            at: "2026-08-10T09:00:00Z",
            from_bucket: "moderate",
            to_bucket: "weak",
          },
        ],
      },
      t,
    );
    expect(verdict?.sentence).toBe(
      "The relationship cooled from moderate to weak.",
    );
  });

  it("keeps a band move under the band's own reading", () => {
    const verdict = contactVerdict(
      {
        ...VIEW,
        moment: moment("nothing_needed"),
        strength: strength("moderate", 54),
        relationship_changes: [
          {
            kind: "warmed",
            at: AS_OF,
            from_bucket: "weak",
            to_bucket: "moderate",
          },
        ],
      },
      t,
    );
    expect(verdict?.sentence).toBe(
      "The relationship moved from weak to moderate.",
    );
  });

  it("has no verdict when the moment and the strength are both withheld", () => {
    expect(
      contactVerdict({ ...VIEW, sections_omitted: ["moments", "strength"] }, t),
    ).toBeNull();
  });
});

describe("directionSentence", () => {
  it("words the server's direction, not the two dates", () => {
    // Both dates set, but the server read only our side as written by a human.
    const view: Contact360 = {
      ...VIEW,
      last_inbound_at: "2026-08-10T09:00:00Z",
      last_outbound_at: "2026-08-11T09:00:00Z",
      relationship_direction: "outbound_only",
    };
    expect(directionSentence(view, t)).toBe(
      t("contact.standing.direction.outboundOnly"),
    );
  });

  it("says none for a server that sent no reading", () => {
    expect(directionSentence(VIEW, t)).toBe(
      t("contact.standing.direction.none"),
    );
  });
});

describe("contactDims", () => {
  it("counts our overdue promises against every open one", () => {
    const dims = contactDims(
      {
        ...VIEW,
        claims: [
          promise("c-1", "2026-06-08T09:00:00Z"),
          promise("c-2", "2026-09-01T09:00:00Z"),
          { ...promise("c-3", null), status: "done" },
        ],
        strength: strength("moderate", 41),
        network: {
          colleagues: [
            {
              user_id: "u-1",
              display_name: "Lena Fischer",
              strength_bucket: "strong",
              interactions_90d: 3,
              inbound_90d: 1,
              outbound_90d: 2,
              two_way: true,
            },
            {
              user_id: "u-2",
              display_name: "Tom Berger",
              strength_bucket: "none",
              interactions_90d: 0,
            },
          ],
        },
      },
      t,
      "en",
    );
    expect(dims.map((dim) => [dim.key, dim.value, dim.sub, dim.tone])).toEqual([
      ["promises", "1 overdue", "of 2 open · Promise c-1", "danger"],
      ["exchange", "4 in · 6 out", "Last 90 days", "success"],
      // One colleague in touch is a single thread, not coverage.
      ["reach", "1 colleague in touch", "Lena Fischer", "warning"],
    ]);
  });

  it("counts an open task as a commitment, as the headline above it does", () => {
    const task = {
      id: "t-1",
      kind: "task" as const,
      subject: "Call Dana back",
      occurred_at: "2026-08-01T09:00:00Z",
      occurred_precision: "instant" as const,
      due_at: "2026-08-07T09:00:00Z",
      is_done: false,
      offers_email: false,
      source: "manual",
      captured_by: "human:u-1",
      created_at: "2026-08-01T09:00:00Z",
      updated_at: "2026-08-01T09:00:00Z",
    };
    const reminder = { ...task, id: "t-2", captured_by: "system:renewal" };
    const view: Contact360 = {
      ...VIEW,
      claims: [{ ...promise("c-1", null), task_activity_id: "t-1" }],
      next_steps: { data: [task, reminder], page: { has_more: false } },
    };
    expect(contactDims(view, t, "en")[0]).toMatchObject({
      key: "promises",
      value: "1 overdue",
      sub: "of 1 open · Call Dana back",
    });
    expect(contactTimelineEvents(view, words)).toMatchObject([
      { title: "Commitment due", kind: "late" },
    ]);
  });

  it("counts a promise whose task is past the cap once, and not one whose task is done or hidden", () => {
    const task = {
      id: "t-1",
      kind: "task" as const,
      subject: "Send the price list",
      occurred_at: "2026-08-01T09:00:00Z",
      occurred_precision: "instant" as const,
      due_at: "2026-08-20T09:00:00Z",
      is_done: false,
      offers_email: false,
      source: "manual",
      captured_by: "human:u-1",
      created_at: "2026-08-01T09:00:00Z",
      updated_at: "2026-08-01T09:00:00Z",
    };
    const view: Contact360 = {
      ...VIEW,
      claims: [
        {
          ...promise("c-listed", null),
          task_activity_id: "t-1",
          task_open: true,
        },
        {
          ...promise("c-past", null),
          task_activity_id: "t-past",
          task_open: true,
        },
        {
          ...promise("c-done", null),
          task_activity_id: "t-done",
          task_open: false,
        },
        {
          ...promise("c-hidden", null),
          task_activity_id: "t-hidden",
          task_open: false,
        },
      ],
      next_steps: {
        data: [task, { ...task, id: "t-r", captured_by: "system:renewal" }],
        page: { has_more: true },
      },
    };
    expect(contactDims(view, t, "en")[0]).toMatchObject({
      key: "promises",
      value: "2 open",
    });
  });

  it("reads the count as a floor when colleague-filed tasks run past the cap", () => {
    const task = (id: string, due: string) => ({
      id,
      kind: "task" as const,
      subject: `Task ${id}`,
      occurred_at: "2026-08-01T09:00:00Z",
      occurred_precision: "instant" as const,
      due_at: due,
      is_done: false,
      offers_email: false,
      source: "manual",
      captured_by: "human:u-1",
      created_at: "2026-08-01T09:00:00Z",
      updated_at: "2026-08-01T09:00:00Z",
    });
    const capped = (last: string): Contact360 => ({
      ...VIEW,
      claims: [],
      next_steps: {
        data: [task("t-1", "2026-08-10T09:00:00Z"), task("t-2", last)],
        page: { has_more: true },
      },
    });
    expect(
      contactDims(capped("2026-08-20T09:00:00Z"), t, "en")[0],
    ).toMatchObject({
      value: "1 overdue",
      sub: "of 2+ open · Task t-1",
    });
    expect(
      contactDims(capped("2026-08-11T09:00:00Z"), t, "en")[0],
    ).toMatchObject({
      value: "2+ overdue",
      sub: "of 2+ open · Task t-1",
    });
  });

  it("reads a capped page of reminders alone as nothing owed", () => {
    const reminder = {
      id: "t-9",
      kind: "task" as const,
      subject: "Renewal check-in",
      occurred_at: "2026-08-01T09:00:00Z",
      occurred_precision: "instant" as const,
      is_done: false,
      offers_email: false,
      source: "manual",
      captured_by: "system:renewal",
      created_at: "2026-08-01T09:00:00Z",
      updated_at: "2026-08-01T09:00:00Z",
    };
    const view: Contact360 = {
      ...VIEW,
      claims: [],
      next_steps: { data: [reminder], page: { has_more: true } },
    };
    expect(contactDims(view, t, "en")[0]).toMatchObject({
      key: "promises",
      value: t("contact.standing.dim.promisesNone"),
    });
  });

  it("does not count recipients of an inbound message as colleagues in touch", () => {
    const dims = contactDims(
      {
        ...VIEW,
        network: {
          colleagues: [
            {
              user_id: "u-1",
              display_name: "Lena Fischer",
              strength_bucket: "weak",
              interactions_90d: 1,
              inbound_90d: 1,
              outbound_90d: 0,
              two_way: false,
            },
            {
              user_id: "u-2",
              display_name: "Tom Berger",
              strength_bucket: "weak",
              interactions_90d: 1,
              inbound_90d: 1,
              outbound_90d: 0,
              two_way: false,
            },
          ],
        },
      },
      t,
      "en",
    );
    expect(dims.find((dim) => dim.key === "reach")).toMatchObject({
      value: "No colleague in touch",
      tone: "neutral",
    });
  });

  describe("a colleague who wrote without a reply", () => {
    type Colleague = NonNullable<
      NonNullable<Contact360["network"]>["colleagues"]
    >[number];
    const colleague = (name: string, over: Partial<Colleague>): Colleague => ({
      user_id: `u-${name}`,
      display_name: name,
      strength_bucket: "weak",
      interactions_90d: 1,
      inbound_90d: 0,
      outbound_90d: 1,
      sent_90d: 1,
      two_way: false,
      ...over,
    });
    const reach = (colleagues: Colleague[]) =>
      contactDims({ ...VIEW, network: { colleagues } }, t, "en").find(
        (dim) => dim.key === "reach",
      );
    const inTouch = colleague("Bea Owner", {
      interactions_90d: 2,
      inbound_90d: 1,
      two_way: true,
    });

    it("names a colleague who wrote without a reply after those in touch", () => {
      expect(reach([inTouch, colleague("Carl Writer", {})])).toMatchObject({
        value: "1 colleague in touch",
        sub: "Bea Owner · also wrote: Carl Writer",
        tone: "warning",
      });
    });

    it("does not name a colleague who was only copied", () => {
      expect(
        reach([inTouch, colleague("Cleo Copied", { sent_90d: 0 })]),
      ).toMatchObject({ value: "1 colleague in touch", sub: "Bea Owner" });
    });

    it("reads no two-way contact when colleagues only wrote", () => {
      expect(reach([colleague("Carl Writer", {})])).toMatchObject({
        value: "No two-way contact",
        sub: "Carl Writer wrote, no reply yet",
        tone: "neutral",
      });
    });

    it("treats a missing sent_90d as not written", () => {
      expect(
        reach([colleague("Old Payload", { sent_90d: undefined })]),
      ).toMatchObject({ value: "No colleague in touch", sub: undefined });
    });
  });

  it("says none open and no colleague in touch rather than zero", () => {
    const dims = contactDims(
      { ...VIEW, claims: [], network: { colleagues: [] } },
      t,
      "en",
    );
    expect(dims.map((dim) => [dim.value, dim.tone])).toEqual([
      ["None open", "neutral"],
      ["No colleague in touch", "neutral"],
    ]);
  });

  it("draws no row for a withheld section", () => {
    expect(
      contactDims(
        { ...VIEW, sections_omitted: ["claims", "network", "strength"] },
        t,
        "en",
      ),
    ).toEqual([]);
  });
});

describe("contactFigures", () => {
  it("reads the four cells from the 360, never an empty value", () => {
    const figures = contactFigures(
      {
        ...VIEW,
        last_inbound_at: "2026-08-01T09:00:00Z",
        last_outbound_at: "2026-07-20T09:00:00Z",
        activities: {
          data: [
            {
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
            },
          ],
          page: { has_more: false },
        },
        commercial: { committee: [], related_deals: [] },
      },
      words,
    );
    expect(figures.map((cell) => [cell.key, cell.value, cell.tone])).toEqual([
      ["lastReply", "1 Aug", "neutral"],
      ["unanswered", "1 email", "warning"],
      ["openDeal", "None", "neutral"],
      ["nextMeeting", "None scheduled", "neutral"],
    ]);
    expect(figures[0]?.detail).toBe("12 days ago");
  });

  it("says a withheld section is not shown rather than none", () => {
    const figures = contactFigures(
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
    );
    expect(new Set(figures.map((cell) => cell.value))).toEqual(
      new Set([t("record.notShown")]),
    );
  });
});

describe("the timeline", () => {
  it("dates a slipped promise as late and the newest message as last", () => {
    const events = contactTimelineEvents(
      {
        ...VIEW,
        last_inbound_at: "2026-08-01T09:00:00Z",
        claims: [promise("c-1", "2026-06-08T09:00:00Z")],
        next_meeting: {
          activity_id: "m-2",
          starts_at: "2026-08-20T09:00:00Z",
          occurred_precision: "instant",
          subject: "Walkthrough",
        },
      },
      words,
    );
    expect(events.map((event) => [event.title, event.kind])).toEqual([
      ["Commitment due", "late"],
      ["Dana Buyer wrote", "last"],
      ["Walkthrough", "ahead"],
    ]);
  });

  it("draws a meeting and the transcript that records it once", () => {
    const meeting = {
      occurred_precision: "instant" as const,
      offers_email: false,
      is_done: false,
      id: "m-1",
      kind: "meeting" as const,
      subject: "Quarterly review",
      occurred_at: "2026-08-10T09:00:00Z",
      meeting_status: "held" as const,
      source: "manual",
      captured_by: "human:u1",
      created_at: "2026-08-10T09:00:00Z",
      updated_at: "2026-08-10T09:00:00Z",
    };
    const transcript = {
      ...meeting,
      id: "m-2",
      subject: "Review call",
      meeting_status: null,
      source_system: "transcript",
      source_activity_id: "m-1",
    };
    const events = contactTimelineEvents(
      {
        ...VIEW,
        activities: { data: [meeting, transcript], page: { has_more: false } },
      },
      words,
    );
    expect(events.map((event) => event.title)).toEqual(["Quarterly review"]);
  });

  it("names the contact clock as the last recorded exchange", () => {
    expect(
      contactGap(
        {
          ...VIEW,
          last_inbound_at: "2026-08-01T09:00:00Z",
          last_outbound_at: "2026-07-20T09:00:00Z",
          last_contact_at: "2026-08-01T09:00:00Z",
        },
        words,
      ),
    ).toEqual({
      from: "2026-08-01T09:00:00Z",
      title: "12 days",
      sub: "since last recorded contact exchange",
    });
  });

  it("counts the silence from a meeting, not only from the last message", () => {
    expect(
      contactGap(
        {
          ...VIEW,
          last_inbound_at: "2026-07-20T09:00:00Z",
          last_outbound_at: "2026-07-25T09:00:00Z",
          last_contact_at: "2026-08-05T09:00:00Z",
        },
        words,
      )?.title,
    ).toBe("8 days");
  });
});

describe("bucketLabel", () => {
  const buckets: Strength["bucket"][] = ["none", "weak", "moderate", "strong"];
  it.each(["en", "de", "vi"] as const)(
    "names no signal yet for none and the band word otherwise (%s)",
    (locale) => {
      const say: Translator = (key, params) => translate(locale, key, params);
      for (const bucket of buckets) {
        const want =
          bucket === "none"
            ? translate(locale, "standing.ring.noInteractions")
            : translate(locale, `contact.bandBadge.${bucket}`);
        expect(bucketLabel(bucket, say)).toBe(want);
      }
    },
  );

  it("is the word the contact page's verdict prints", () => {
    for (const bucket of buckets) {
      const verdict = contactVerdict(
        { ...VIEW, strength: strength(bucket, 40) },
        t,
      );
      expect(verdict?.word).toBe(bucketLabel(bucket, t));
    }
  });
});

it("does not turn an older server's missing exchange proof into zero coverage", () => {
  const dims = contactDims(
    {
      ...VIEW,
      network: {
        colleagues: [
          {
            user_id: "u-1",
            display_name: "Demo Colleague",
            strength_bucket: "weak",
            interactions_90d: 2,
          },
        ],
      },
    },
    t,
    "en",
  );
  expect(dims.find((dim) => dim.key === "reach")?.value).toBe(
    t("record.notShown"),
  );
});
