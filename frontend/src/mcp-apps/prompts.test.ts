// @vitest-environment happy-dom

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { approvalFixture } from "./approval/fixture";
import { render as approval } from "./approval/main";
import { approvalQueueFixture } from "./approval-queue/fixture";
import { render as approvalQueue } from "./approval-queue/main";
import {
  atRiskFixture,
  commitmentsFixture,
  slippingFixture,
} from "./attention/fixture";
import { render as attention } from "./attention/main";
import {
  briefFixture,
  catchUpFixture,
  meetingFixture,
} from "./context/fixture";
import { render as context } from "./context/main";
import { createFollowupsFixture } from "./create-followups/fixture";
import { render as createFollowups } from "./create-followups/main";
import {
  checksFixture,
  movementFixture,
  readingsFixture,
} from "./forecast/fixture";
import { render as forecast } from "./forecast/main";
import { speak } from "./words.testkit";

const asked: string[] = [];

vi.mock("./actions", () => ({
  declareActions: vi.fn(),
  canCallTools: () => false,
  callServerTool: vi.fn(),
  askAssistant: (text: string) => {
    asked.push(text);
  },
}));

type Render = (root: HTMLElement, data: unknown, warnings: []) => void;

const unnamed = {
  deals: [{ rank: 1, deal_id: "d-1", name: "", evidence: [] }],
};
const unnamedAtRisk = {
  deals_scanned: 1,
  deals: [{ deal_id: "d-1", name: "", risks: [] }],
};
const unnamedPromise = {
  commitments: [
    { source: "task", task_id: "t-1", subject: "", state: "undated" },
  ],
};

const CASES: ReadonlyArray<[string, Render, unknown]> = [
  ["approval", approval, approvalFixture.data],
  ["approval-queue", approvalQueue, approvalQueueFixture.data],
  [
    "approval-queue next page",
    approvalQueue,
    { ...(approvalQueueFixture.data as object), next_cursor: "page-2" },
  ],
  ["attention slipping", attention, slippingFixture.data],
  ["attention slipping unnamed", attention, unnamed],
  ["attention at risk", attention, atRiskFixture.data],
  ["attention at risk unnamed", attention, unnamedAtRisk],
  ["attention commitments", attention, commitmentsFixture.data],
  ["attention commitment unnamed", attention, unnamedPromise],
  ["context meeting", context, meetingFixture.data],
  ["context catch-up", context, catchUpFixture.data],
  ["context brief", context, briefFixture.data],
  ["create-followups", createFollowups, createFollowupsFixture.data],
  ["forecast readings", forecast, readingsFixture.data],
  ["forecast movement", forecast, movementFixture.data],
  ["forecast checks", forecast, checksFixture.data],
];

function promptsIn(render: Render, data: unknown): string[] {
  const root = document.createElement("main");
  document.body.replaceChildren(root);
  render(root, data, []);
  asked.length = 0;
  for (const button of root.querySelectorAll("button")) button.click();
  return [...asked];
}

beforeEach(() => {
  asked.length = 0;
});

afterEach(() => {
  vi.restoreAllMocks();
});

describe("the prompts a view puts in the chat", () => {
  it.each(CASES)(
    "%s: every prompt is the English text in every host language",
    (_name, render, data) => {
      speak("en");
      const english = promptsIn(render, data);
      for (const language of ["de-DE", "vi"]) {
        speak(language);
        expect(promptsIn(render, data)).toEqual(english);
      }
    },
  );

  it("asks something in the views that offer a question", () => {
    speak("en");
    const counts = CASES.map(
      ([, render, data]) => promptsIn(render, data).length,
    );
    expect(counts.filter((count) => count > 0).length).toBeGreaterThanOrEqual(
      8,
    );
  });

  it("names the fallbacks of an unnamed deal and commitment in English", () => {
    speak("de-DE");
    expect(promptsIn(attention, unnamed)).toEqual([
      "Catch me up on the deal “Unnamed deal” (d-1): what happened, and what is my next step?",
    ]);
    expect(promptsIn(attention, unnamedPromise)).toEqual([
      "Catch me up on the commitment “A commitment” (task_id t-1): where does it stand, and what should happen next?",
    ]);
  });

  it("states the forecast period in English whatever the host language", () => {
    speak("vi");
    const [prompt] = promptsIn(forecast, readingsFixture.data);
    expect(prompt).toMatch(
      /^What moved my forecast for \d{4}-\d{2}-\d{2} to \d{4}-\d{2}-\d{2}\? /,
    );
  });
});
