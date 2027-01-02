/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../../api/schema";
import { en } from "../../../i18n/en";
import { meFixture } from "../../../testing/mefixture";
import {
  jsonResponse,
  PIPELINE_ADMIN,
  render,
} from "../../../testing/settings.testkit";
import { DealStageCheckCard } from "./dealstagecheck";

type Check = components["schemas"]["DealStageCheck"];

function serve(check: Check | undefined, admin = false) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const url = String(input instanceof Request ? input.url : input);
      if (url.endsWith("/v1/me")) {
        return jsonResponse(meFixture({ allow: admin ? PIPELINE_ADMIN : {} }));
      }
      return jsonResponse({ data: [], page: {}, stage_check: check });
    }),
  );
  return render(<DealStageCheckCard dealId="d1" stageId="s1" />);
}

const met = {
  criterion_id: "c1",
  label: "Buyer confirmed the need",
  kind: "buyer_confirmed",
  required: true,
  met: true,
} as const;

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("DealStageCheckCard", () => {
  it("tells met from missing and says what would meet it", async () => {
    serve({
      stage_id: "s1",
      stage_name: "Discovery",
      automatic_move: { enabled: true, ready: true },
      criteria: [
        met,
        {
          ...met,
          criterion_id: "c2",
          label: "Demo",
          kind: "event_held",
          met: false,
        },
      ],
    });
    expect(await screen.findByText(en["deal.stageCheck.met"])).toBeVisible();
    expect(screen.getByText(en["deal.stageCheck.missing"])).toBeVisible();
    expect(
      screen.getByText(en["deal.stageCheck.next.eventHeld"]),
    ).toBeVisible();
    expect(screen.getByText(en["deal.stageCheck.ready"])).toBeVisible();
  });

  it("calls missing setup missing setup, not missing proof", async () => {
    serve({
      stage_id: "s1",
      stage_name: "Proposal",
      automatic_move: {
        enabled: true,
        ready: false,
        blocked_reason: "no_criteria",
      },
      criteria: [],
    });
    expect(
      await screen.findByText(en["stage.moves.reason.noCriteria"], {
        exact: false,
      }),
    ).toHaveTextContent(en["deal.stageCheck.askAdmin"]);
    expect(screen.queryByText(en["deal.stageCheck.missing"])).toBeNull();
    expect(screen.queryByText(en["deal.stageCheck.setUp"])).toBeNull();
  });

  it("offers setup to a pipeline admin", async () => {
    serve(
      {
        stage_id: "s1",
        stage_name: "Proposal",
        automatic_move: {
          enabled: true,
          ready: false,
          blocked_reason: "no_criteria",
        },
        criteria: [],
      },
      true,
    );
    expect(await screen.findByText(en["deal.stageCheck.setUp"])).toBeVisible();
  });
});
