/**
 * The data the Home click dummy shows (#14857), as data. The product run of the
 * Home walk (e2e/homewalk.ts) needs the new Home read (#14861) to answer with
 * these buyers, deals, leads and other work. Then the same steps find the same
 * rows. #14862 turns this list into the mock API's answer once the read's shape
 * exists. Every name, company, amount and number is invented.
 *
 * The day is Friday 11 December 2026, 10:12 in Europe/Berlin. Times are local.
 */

export const referenceNow = "2026-12-11T10:12:00+01:00";
export const referencePreparedAt = "2026-12-11T05:54:00+01:00";

export type ReferenceDealState =
  | "act_now"
  | "suggested"
  | "review"
  | "scheduled"
  | "waiting";
export type ReferenceBand = "cool" | "warm" | "hot";

export interface ReferenceContact {
  name: string;
  role?: string;
  phone?: string;
}

export interface ReferenceDeal {
  name: string;
  company: string;
  amountEur: number;
  state: ReferenceDealState;
  band: ReferenceBand;
  sentence: string;
  source: string;
  /** Who owns the due time, as the row prints it. */
  due: string;
  /** The buyer's own words, with the label the detail prints above them. */
  words?: { label: string; text: string };
  contact?: ReferenceContact;
  otherContacts?: ReferenceContact[];
  newSinceBrief?: boolean;
  draft?: string;
}

export const referenceDeals: ReferenceDeal[] = [
  {
    name: "Nordwind pilot",
    company: "Nordwind Logistik",
    amountEur: 184_000,
    state: "act_now",
    band: "hot",
    sentence:
      "Mira Vogel asked for a call before 11:00. They want to sign this week.",
    source: "Email from Mira Vogel · today 08:40",
    due: "Mira asked: before 11:00",
    newSinceBrief: true,
    words: {
      label: "Mira wrote",
      text: "Can you call me before 11? We would like to sign this week, there are two points left on the start date.",
    },
    contact: { name: "Mira Vogel", phone: "+49 151 5550 0198" },
    otherContacts: [
      { name: "Jan Holt", role: "CFO", phone: "+49 151 5550 0111" },
      { name: "Sara Lind", role: "Operations", phone: "+49 151 5550 0123" },
    ],
  },
  {
    name: "Kessler lenses",
    company: "Kessler Optik",
    amountEur: 62_000,
    state: "act_now",
    band: "warm",
    sentence: "Paul Kessler asked for 15 % off. 9 % keeps the margin whole.",
    source: "Email from Paul Kessler · yesterday 17:22",
    due: "You promised: today",
    draft:
      "Hello Paul, 15 % is more than we can do on this scope. I can offer 9 % if we sign before the end of the month. The revised offer is attached.",
    contact: { name: "Paul Kessler" },
  },
  {
    name: "Peltier audit",
    company: "Peltier",
    amountEur: 5_000,
    state: "suggested",
    band: "hot",
    sentence:
      "Felix Peltier confirmed the budget on Wednesday. Yesterday he wrote that their legal team has no further comments.",
    source: "Call · Wed 9 Dec, and email from Felix Peltier · yesterday 16:10",
    due: "Margince suggests: this morning",
    words: {
      label: "Felix said and wrote",
      text: "In the call: “The budget is approved.” By email: “Legal has no further comments on our side.”",
    },
    contact: { name: "Felix Peltier", phone: "+49 221 5550 0164" },
    otherContacts: [
      {
        name: "Nora Peltier",
        role: "Managing director",
        phone: "+49 221 5550 0160",
      },
    ],
  },
  {
    name: "Ostra rollout",
    company: "Ostra GmbH",
    amountEur: 100_000,
    state: "review",
    band: "warm",
    sentence:
      "Thursday’s meeting was filed after your morning brief. The follow-up is set for Mon 14 Dec.",
    source: "Meeting · Thu 10 Dec, filed today 07:46",
    due: "Your follow-up: Mon 14 Dec",
    words: {
      label: "Meeting notes",
      text: "Three decisions were recorded: rollout starts in February, two sites first, pricing as offered.",
    },
  },
  {
    name: "Tavola kickoff",
    company: "Tavola",
    amountEur: 75_000,
    state: "scheduled",
    band: "hot",
    sentence: "Signed on Thursday. Kickoff meeting is booked.",
    source: "Calendar · Thu 17 Dec 10:00",
    due: "Thu 17 Dec",
  },
  {
    name: "Halden framework",
    company: "Halden",
    amountEur: 96_000,
    state: "waiting",
    band: "cool",
    sentence: "The new CFO asked to wait until the January budget round.",
    source: "Email from Tim Halden · Mon 7 Dec",
    due: "12 Jan",
    words: {
      label: "Tim wrote",
      text: "Please come back to us after the budget round in January.",
    },
  },
  {
    name: "Castell renewal",
    company: "Castell",
    amountEur: 140_000,
    state: "waiting",
    band: "warm",
    sentence:
      "Ruth Castell asked for contact after Monday’s procurement meeting.",
    source: "Email from Ruth Castell · Wed 9 Dec",
    due: "Tue 15 Dec",
    words: {
      label: "Ruth wrote",
      text: "Please get in touch after our procurement meeting on Monday. Nothing is needed from you before.",
    },
  },
];

export interface ReferenceLead {
  name: string;
  company: string;
  band: ReferenceBand;
  sentence: string;
  source: string;
  due: string;
  firstReplyDue?: boolean;
  phone?: string;
  draft?: string;
  newSinceBrief?: boolean;
}

/** The four leads due today. Eight more are open with nothing due today; the next is due Mon 14 Dec. */
export const referenceLeads: ReferenceLead[] = [
  {
    name: "Priya Nair",
    company: "Brightlane",
    band: "hot",
    firstReplyDue: true,
    newSinceBrief: true,
    sentence:
      "Filled in the website form 38 minutes ago. The first reply is due in 22 minutes.",
    source: "Website form · today 09:34",
    due: "First reply due in 22 min",
    draft:
      "Hello Priya, thank you for your request. I have 20 minutes free today at 14:00 or on Monday at 10:00. Which one suits you?",
  },
  {
    name: "Jonas Weber",
    company: "Meridian Tools",
    band: "cool",
    phone: "+49 89 5550 0177",
    sentence: "Three emails without a reply. The next attempt is a call.",
    source: "3 emails sent · last on Mon 7 Dec",
    due: "Next attempt: today 11:30",
  },
  {
    name: "Erik Sand",
    company: "Sand Maschinenbau",
    band: "hot",
    phone: "+49 30 5550 0142",
    sentence: "Joined the webinar and opened the pricing page twice since.",
    source: "Webinar · Wed 9 Dec",
    due: "Today",
  },
  {
    name: "Lena Brandt",
    company: "Brandt Spedition",
    band: "warm",
    sentence: "Asked for a reference in logistics. Kessler agreed to be one.",
    source: "Email from Lena Brandt · yesterday 11:05",
    due: "Today",
    draft:
      "Hello Lena, Paul Kessler at Kessler Optik is happy to talk about his rollout. I have put him in copy.",
  },
];

export const referenceFoldedLeads = {
  count: 8,
  nextDue: "Mon 14 Dec",
  openTotal: 12,
};

export const referenceOtherWork = [
  {
    kind: "decision",
    title: "12 contact pairs look like the same person",
    sentence: "Merging them cannot be undone later.",
  },
  {
    kind: "meeting",
    title: "Contract walkthrough with Grace Okafor",
    sentence: "It was scheduled for Mon 7 Dec. No outcome is recorded.",
  },
  { kind: "task", title: "Send the Q4 numbers to Anna", due: "Today" },
  { kind: "task", title: "Prepare Thursday’s partner call", due: "Mon 14 Dec" },
] as const;

export const referenceSystemIssues = [
  {
    title: "Accounting sync is stale since 9 Dec",
    sentence: "Customer payments may be out of date.",
  },
];

export const referenceTodayMeetings = [
  { at: "09:00", title: "Standup", with: "Team" },
  {
    at: "13:00",
    title: "Kessler pricing call",
    with: "Paul Kessler · Kessler lenses",
  },
  {
    at: "16:00",
    title: "Tavola kickoff prep",
    with: "Internal · Tavola kickoff",
  },
];
