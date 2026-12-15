import {
  ACTIVITIES,
  DEAL,
  DEAL_ID,
  drifting,
  read,
  STAGES,
  stageHistory,
} from "../features/deals/deal360/dealstanding.fixtures";
import { jsonResponse } from "./story-utils";

export { RecordFocusCardHost } from "../App.recordfocus";

const page = { has_more: false, next_cursor: null };

/** The reads a deal's own Focus card makes, answered as the drifting deal. */
export function dealFocusRoutes() {
  return {
    [`GET /deals/${DEAL_ID}`]: () => jsonResponse(DEAL),
    "GET /pipelines": () =>
      jsonResponse({
        data: [
          {
            id: "pl",
            name: "Sales",
            is_default: true,
            position: 1,
            stages: STAGES,
          },
        ],
        page,
      }),
    [`GET /deals/${DEAL_ID}/status`]: () =>
      jsonResponse({
        ...drifting.card,
        verdict: {
          standing: "drifting",
          because: {
            sentences: [{ text: read.verdict.sentence, evidence: [] }],
          },
        },
        next: {
          action: "create_task",
          reason: "Book a meeting with Dana Buyer, the champion.",
          arguments: { subject: "Book a meeting", source: "manual" },
          evidence: [
            { activity_id: ACTIVITIES[2]?.id, text: "Re: retrofit timeline" },
          ],
        },
      }),
    [`GET /deals/${DEAL_ID}/coverage`]: () =>
      jsonResponse(drifting.coverage.coverage),
    "GET /activities": () => jsonResponse({ data: ACTIVITIES, page }),
    "GET /field-history": stageHistory,
  };
}

export { DEAL_ID };
