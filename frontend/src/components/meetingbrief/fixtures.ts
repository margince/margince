// Meeting briefs as the API serves them, for the three readers that need one:
// the stories, the unit tests and the end-to-end seed.
//
// One module rather than a literal in each, because the three must agree. A
// story showing a shape the seed never serves is a picture of a surface that
// does not exist, and the e2e run that would have caught it is reading its own
// different fixture.
//
// Dates are fixed rather than relative: the suite runs at +200 days under
// `make fe-clock-drift` and must reach the same verdict there.

import type { components } from "../../api/schema";

type MeetingBrief = components["schemas"]["MeetingBrief"];
type BriefSection = components["schemas"]["MeetingBriefSection"];

const ACTIVITY = "3f7c1a90-0000-4000-8000-00000000a001";
const DEAL = "3f7c1a90-0000-4000-8000-00000000d001";
const CONTACT = "3f7c1a90-0000-4000-8000-00000000p001";

// The meeting the fixtures are about, for a caller that renders the header
// from what it already holds.
export const meetingFacts = {
  subject: "Retrofit-Abstimmung",
  participants: [{ contact_id: CONTACT, full_name: "Anna Weber" }],
} as const;

export const preparedFor = {
  name: "Anna Weber",
  identity: CONTACT,
  companyName: "Brandt Automotive",
} as const;

function section(
  kind: BriefSection["kind"],
  sentences: BriefSection["sentences"],
): BriefSection {
  return { kind, sentences };
}

// The nine sections, each carrying the citation kind it really carries: a goal
// cites the deal it moves, an attendee line cites the contact, everything else
// cites the conversation it was read from.
const NINE: BriefSection[] = [
  section("header", [
    {
      text: "Retrofit-Abstimmung with Brandt Automotive.",
      nature: "fact",
      evidence: [{ entity_type: "activity", entity_id: ACTIVITY }],
    },
    {
      text: "Last touch was 4 days ago.",
      nature: "fact",
      evidence: [{ entity_type: "activity", entity_id: ACTIVITY }],
    },
  ]),
  section("goal", [
    {
      text: "Agree the pilot scope so the retrofit quote can be issued this month.",
      nature: "recommendation",
      evidence: [
        { entity_type: "deal", entity_id: DEAL, name: "Fleet retrofit" },
      ],
    },
  ]),
  section("what_changed", [
    {
      text: "Anna asked for a revised timeline after the depot survey.",
      nature: "fact",
      evidence: [{ entity_type: "activity", entity_id: ACTIVITY }],
    },
  ]),
  section("attendees", [
    {
      text: "Anna Weber, operations lead, is the only attendee from their side.",
      nature: "fact",
      evidence: [
        { entity_type: "contact", entity_id: CONTACT, name: "Anna Weber" },
      ],
    },
  ]),
  section("commitments", [
    {
      text: "We promised a depot-by-depot rollout plan; it is still open.",
      nature: "fact",
      evidence: [{ entity_type: "activity", entity_id: ACTIVITY }],
    },
  ]),
  section("deal_state", [
    {
      text: "The deal sits at proposal with no decision date captured.",
      nature: "assessment",
      evidence: [
        { entity_type: "deal", entity_id: DEAL, name: "Fleet retrofit" },
      ],
    },
  ]),
  section("talking_points", [
    {
      text: "Bring the depot survey findings before the pricing question.",
      nature: "recommendation",
      evidence: [{ entity_type: "activity", entity_id: ACTIVITY }],
    },
  ]),
  section("company_context", [
    {
      text: "Brandt Automotive runs 240 vehicles across four depots.",
      nature: "fact",
      evidence: [{ entity_type: "company", entity_id: DEAL }],
    },
  ]),
];

// The everyday brief: every section present, assembled without a model.
export const briefReady: MeetingBrief = {
  activity_id: ACTIVITY,
  generated_at: "2026-06-24T11:00:00Z",
  generated_by: "deterministic",
  sections: NINE,
};

// The same brief with a model lane behind it. The only difference a reader
// should see is which writer is named — the facts are the same facts.
export const briefModel: MeetingBrief = {
  ...briefReady,
  generated_by: "model",
};

// A meeting the records have nothing to say about. Not an error: a brief that
// arrives empty is a true answer about a cold record.
export const briefEmpty: MeetingBrief = {
  ...briefReady,
  sections: [],
};

// A reader whose grants keep a source out. The reason is the server's
// sentence, rendered as given.
export const briefOmitted: MeetingBrief = {
  ...briefReady,
  omitted: [
    {
      source: "deal_room",
      reason:
        "You do not have access to Deal Rooms, so what the buyer did in theirs is not in this brief.",
    },
  ],
};

// A meeting filed under a project: the server reports the scope and the picker
// stands down.
export const briefScoped: MeetingBrief = {
  ...briefReady,
  scope: {
    project_id: "3f7c1a90-0000-4000-8000-00000000e001",
    name: "Depot retrofit 2026",
    key: "RETRO",
  },
};

// A brief carrying the deterministic preparation plan.
//
// `outline` rather than `prepared`: this plan has an objective, an arc and an
// advance but no risk with a response and no ranked questions, which is exactly
// what a deployment with no model lane produces. The drawer must add it ABOVE
// the sections rather than in place of them, and this fixture is what proves it.
export const briefWithPlan: MeetingBrief = {
  ...briefReady,
  plan: {
    generated_by: "deterministic",
    readiness: "outline",
    meeting_type: { value: "commercial", confidence: "high" },
    objective: {
      sentence: {
        text: "Leave with Anna’s answer on: the depot-by-depot rollout plan.",
        nature: "recommendation",
        evidence: [{ entity_type: "activity", entity_id: ACTIVITY }],
      },
      caveat: "Do not concede on price before the value is agreed.",
    },
    opening: {
      text: "Open on what has changed since you last spoke, before proposing anything.",
      nature: "recommendation",
      evidence: [{ entity_type: "activity", entity_id: ACTIVITY }],
    },
    likely_asks: [],
    questions: [],
    company_arc: [
      {
        from: "2026-04-02T09:00:00Z",
        to: "2026-04-19T09:00:00Z",
        title: "Depot survey",
        summary: {
          text: "2 Apr–19 Apr: 6 conversations, on Depot survey.",
          evidence: [{ entity_type: "activity", entity_id: ACTIVITY }],
        },
      },
    ],
  },
};

// A booking the buyer asked for: the plan leads with their request, cites the
// message it came from, and asks about it. Built by adding to the rep's plan.
export const briefWithRequest: MeetingBrief = {
  ...briefWithPlan,
  starts_at: "2026-06-26T08:15:00Z",
  starts_precision: "instant",
  duration_seconds: 1800,
  plan: {
    ...(briefWithPlan.plan as NonNullable<MeetingBrief["plan"]>),
    readiness: "prepared",
    meeting_type: { value: "first_discovery", confidence: "medium" },
    intent: {
      sentence: {
        text: "Anna Weber wrote on 20/06/2026: “We need a partner to run the depot rollout in two regions from September.”",
        nature: "fact",
        evidence: [{ entity_type: "activity", entity_id: ACTIVITY }],
      },
    },
    questions: [
      {
        ask: "What is the first piece of work you would want done, and by when?",
        why: "Anna Weber asked for this. The first deliverable and its date turn the request into work you can scope.",
        listen_for:
          "A concrete deliverable and a start window, or a sign it is still an idea.",
        evidence: [{ entity_type: "activity", entity_id: ACTIVITY }],
      },
      {
        ask: "Who on your side would own this work, and who accepts the result?",
        why: "How much direction Anna Weber expects to give decides what to propose.",
        listen_for:
          "A named owner and reviewer, and whether they want to steer the work or hand it over.",
        evidence: [{ entity_type: "activity", entity_id: ACTIVITY }],
      },
    ],
  },
};

// The same brief a lead sees.
//
// Built by ADDING one object to the rep's, never by writing a second plan: the
// server builds the base coaching-blind and attaches the layer over it, and a
// fixture assembled the other way would let this surface's tests pass while
// production showed a lead different facts.
export const briefManager: MeetingBrief = {
  ...briefWithPlan,
  plan: {
    ...(briefWithPlan.plan as NonNullable<MeetingBrief["plan"]>),
    manager_coaching: {
      focus:
        "Whether the rep leaves with the outcome the plan names, or settles for a pleasant conversation.",
      failure_mode:
        "Defending the history instead of owning it and naming a date.",
      listen_for:
        "A quantified consequence in their words, and who owns it today.",
      watch_for:
        "The rep answering before asking. Count the questions they get to.",
      intervene_if:
        "A date, a price or a resource is promised that nobody on your team has agreed.",
    },
  },
};

// The same preparation plan with a model lane behind it.
//
// Built by REPLACING one field on the rep's plan, never by writing a second
// one: what changes between a composed plan and a model's is the writer, and a
// fixture assembled the other way would let the tint tests pass over facts
// production never sends together.
export const briefModelPlan: MeetingBrief = {
  ...briefWithPlan,
  generated_by: "model",
  plan: {
    ...(briefWithPlan.plan as NonNullable<MeetingBrief["plan"]>),
    generated_by: "model",
  },
};

// A model's full plan: the request, every move, a watch-out with its response,
// what they may ask, and a history of three moments. The shape a prepared
// meeting with a model lane serves, built on the rep's plan with a request.
export const briefPrepared: MeetingBrief = {
  ...briefWithRequest,
  generated_by: "model",
  plan: {
    ...(briefWithRequest.plan as NonNullable<MeetingBrief["plan"]>),
    generated_by: "model",
    top_risk: {
      text: {
        text: "Anna Weber may push the start to October, because the depot survey is still open.",
        nature: "assessment",
        evidence: [{ entity_type: "activity", entity_id: ACTIVITY }],
      },
      response_plan: {
        say: "Your team runs the survey, so Anna only signs off the result.",
        show: "The depot survey findings for the first region.",
        avoid: "A start date before the survey is signed off.",
      },
    },
    likely_asks: [
      {
        question: "Can the pilot run without a second licence fee?",
        relevance: "high",
        basis: {
          text: "Anna Weber asked about licence costs twice in May.",
          nature: "fact",
          evidence: [{ entity_type: "activity", entity_id: ACTIVITY }],
        },
        prepare:
          "Have the pilot terms ready: one depot licence, credited if they sign.",
      },
      {
        question: "Who maps the routes that did not import?",
        relevance: "medium",
        basis: {
          text: "The depot survey lists two routes that need a hand mapping.",
          nature: "fact",
          evidence: [{ entity_type: "activity", entity_id: ACTIVITY }],
        },
        prepare: "Say who maps them and by when.",
      },
    ],
    company_arc: [
      {
        from: "2026-03-10T09:00:00Z",
        to: "2026-03-20T09:00:00Z",
        title: "First calls",
        summary: {
          text: "10 Mar–20 Mar: 3 conversations, on depot capacity.",
          evidence: [{ entity_type: "activity", entity_id: ACTIVITY }],
        },
      },
      ...(briefWithRequest.plan as NonNullable<MeetingBrief["plan"]>)
        .company_arc,
      {
        from: "2026-05-04T09:00:00Z",
        to: "2026-05-22T09:00:00Z",
        title: "Proposal",
        summary: {
          text: "4 May–22 May: 5 conversations, on pricing and the pilot scope.",
          evidence: [
            { entity_type: "deal", entity_id: DEAL, name: "Fleet retrofit" },
          ],
        },
      },
    ],
  },
};

// The prepared brief in German, with words no phone line holds whole.
export const briefGerman: MeetingBrief = {
  ...briefPrepared,
  sections: [
    section("header", [
      {
        text: "Retrofit-Abstimmung mit Brandt Fahrzeugtechnik.",
        nature: "fact",
        evidence: [{ entity_type: "activity", entity_id: ACTIVITY }],
      },
    ]),
    section("commitments", [
      {
        text: "Dein Team schuldet Anna Weber: die Fahrzeugflottenmodernisierungskostenaufstellung je Betriebshof.",
        nature: "fact",
        evidence: [{ entity_type: "activity", entity_id: ACTIVITY }],
      },
      {
        text: "Anna Weber schuldet deinem Team: die Ladeinfrastrukturgenehmigungsunterlagen.",
        nature: "fact",
        evidence: [
          { entity_type: "deal", entity_id: DEAL, name: "Flottenumrüstung" },
        ],
      },
    ]),
    section("talking_points", [
      {
        text: "Zeig zuerst die Betriebshofbestandsaufnahmeergebnisse, dann den Preis.",
        nature: "recommendation",
        evidence: [{ entity_type: "activity", entity_id: ACTIVITY }],
      },
    ]),
  ],
};
