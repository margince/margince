import { describe, expect, it } from "vitest";
import {
  companyDimRows,
  companyVerdict,
  type RatedDimension,
} from "./companystanding";

const dims = (
  relationship?: RatedDimension["rating"],
  commercial?: RatedDimension["rating"],
  payment?: RatedDimension["rating"],
): RatedDimension[] => [
  { key: "relationship", rating: relationship, reason: "Last met 12 days ago" },
  { key: "commercial", rating: commercial, reason: "1 of 2 deals stalled" },
  { key: "payment", rating: payment, reason: "4 of 4 paid on time" },
];

const activity = {
  word: "co.verdict.active",
  tone: "success",
  sentence: "No activity recorded since the company was added 1 Aug.",
} as const;

describe("companyVerdict", () => {
  it.each([
    {
      name: "nothing rated reads not assessed, in no state colour",
      input: { dimensions: dims(), withheld: false },
      want: { word: "standing.notAssessed", tone: "neutral" },
    },
    {
      name: "a withheld health section says so, not that nobody judged it",
      input: { dimensions: dims(), withheld: true },
      want: { word: "record.notShown", tone: "neutral" },
    },
    {
      name: "the worst rating wins over a strong one",
      input: { dimensions: dims("strong", "at_risk"), withheld: false },
      want: {
        word: "co.health.rating.atRisk",
        tone: "danger",
        sentence: "1 of 2 deals stalled",
        dimension: "commercial",
      },
    },
    {
      name: "two rated dimensions make the call, with the worse one's reason",
      input: { dimensions: dims(undefined, "strong", "good"), withheld: false },
      want: {
        word: "co.health.rating.good",
        tone: "warning",
        sentence: "4 of 4 paid on time",
        dimension: "payment",
      },
    },
    {
      name: "one rated dimension is no call for the account",
      input: { dimensions: dims(undefined, "strong"), withheld: false },
      want: { word: "standing.notAssessed", tone: "neutral" },
    },
    {
      name: "one rated dimension yields to the account's activity",
      input: {
        dimensions: dims(undefined, "strong"),
        withheld: false,
        unrated: activity,
      },
      want: activity,
    },
    {
      name: "all three rated name the dimension the word is read from",
      input: {
        dimensions: dims("strong", "strong", "strong"),
        withheld: false,
      },
      want: {
        word: "co.health.rating.strong",
        tone: "success",
        sentence: "Last met 12 days ago",
        dimension: "relationship",
      },
    },
  ])("$name", ({ input, want }) => {
    expect(companyVerdict(input)).toEqual(want);
  });
});

describe("companyDimRows", () => {
  it("keeps the ring's order and greys what nobody rated", () => {
    expect(companyDimRows(dims("good", undefined, "strong"), false)).toEqual([
      {
        key: "relationship",
        label: "co.health.dim.relationship",
        value: "co.health.rating.good",
        sub: "Last met 12 days ago",
        tone: "warning",
      },
      {
        key: "commercial",
        label: "co.health.dim.commercial",
        value: "standing.notAssessed",
        sub: undefined,
        tone: "neutral",
      },
      {
        key: "payment",
        label: "co.health.dim.payment",
        value: "co.health.rating.strong",
        sub: "4 of 4 paid on time",
        tone: "success",
      },
    ]);
  });
});
