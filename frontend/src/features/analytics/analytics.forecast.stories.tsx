// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import type { components } from "../../api/schema";
import { browserZone } from "../../format/timezone";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import type { AnalyticsSelection } from "./analytics.context";
import { ForecastView, SharedForecastView } from "./analytics.forecast";
import { ForecastBoard } from "./analytics.forecast.board";
import { forecastEvaluation } from "./reporting.scenarios";
import { reportingStoryRoutes } from "./reporting.story-fixtures";

// The forecast section, whole: the period control, the screen's own answer, the
// three readings and the receipt they were drawn from.
//
// The answer is a PANEL and not a notice — the question is its title and the
// sentence is its body — because it is the screen's content rather than a
// remark about the screen. The frames are the two shapes above the readings: an
// answer on its own, and an answer with the unpriced-pipeline caveat under it,
// which is the one notice this section draws and the only thing between the
// answer and the tiles.
//
// Each of the three readings says what it RESTS ON under its figure — when the
// call was made and how far it sits over the evidence, what the evidence is,
// what "already won" counts — because a figure with nothing under it is a
// number a reader has to trust. The money is compact: a slot is about a hundred
// points wide and a full amount clips there, while the sentence above keeps the
// amount as it was authored.
//
// Read both frames in BOTH themes with the toolbar's Theme control.

type Readings = components["schemas"]["ForecastReadings"];

const SELECTION: AnalyticsSelection = {
  scope: { kind: "workspace", label: "Whole company" },
};

function readings(over: Partial<Readings> = {}): Readings {
  return {
    period_start: "2026-07-01",
    qualification_mode: "off",
    period_end: "2026-09-30",
    scope_kind: "workspace",
    won_minor: 92_000_00,
    evidence_minor: 148_000_00,
    likely_threshold: 90,
    by_source: {
      stage: { open_minor: 240_000_00, weighted_minor: 132_000_00 },
      human: { open_minor: 0, weighted_minor: 0 },
      margince: { open_minor: 0, weighted_minor: 0 },
    },
    open_minor: 240_000_00,
    weighted_minor: 132_000_00,
    eligible_count: 52,
    priced_count: 52,
    confirmed_date_count: 31,
    fx_missing_count: 0,
    as_of: "2026-07-14T06:00:00Z",
    // The zone the period's days were cut in. Nothing this section draws reads
    // it, and the reader's own is what the field would carry on a real
    // installation — so the fixture names no zone of its own.
    timezone: browserZone(),
    base_currency: "EUR",
    current_call: {
      id: "22222222-2222-4222-8222-222222222222",
      amount_minor: 200_000_00,
      currency: "EUR",
      scope_kind: "workspace",
      period_start: "2026-07-01",
      period_end: "2026-09-30",
      author_id: "11111111-1111-4111-8111-111111111111",
      created_at: "2026-07-10T09:00:00Z",
    },
    ...over,
  };
}

const readyPreview: Readonly<Record<string, unknown>> = {
  readiness: "ready",
  sources: [],
};

// The section's own two reads, plus the session probe every screen makes. The
// assurance read answers 204. "Nothing has looked yet" is that endpoint's
// answer rather than its failure, and it is the ordinary state of a story.
function routes(
  data: Readings,
  preview: Readonly<Record<string, unknown>> = readyPreview,
): RouteMap {
  return {
    ...reportingStoryRoutes(forecastEvaluation),
    "GET /me": meRoute({ report_definition: ["read"] }),
    "GET /forecast": () => jsonResponse(data),
    "GET /users/names": (_body, url) =>
      jsonResponse({
        data: url.searchParams
          .getAll("id")
          .map((id) => ({ id, display_name: "Alex Quinn" })),
      }),
    "GET /forecast/calls": () =>
      jsonResponse({ calls: data.current_call ? [data.current_call] : [] }),
    "GET /forecast/assurance": () => new Response(null, { status: 204 }),
    "GET /forecast/assurance/preview": () =>
      jsonResponse({
        started: false,
        eligible_deals: data.eligible_count,
        findings: [],
        ...preview,
      }),
  };
}

const meta: Meta<typeof ForecastView> = {
  title: "Records/Reports/Forecast/Section",
  component: ForecastView,
};
export default meta;

type Story = StoryObj<typeof ForecastView>;

// Every eligible deal carries an amount, so the answer stands alone.
export const EveryDealPriced: Story = {
  render: () => {
    installFetchStub(routes(readings()));
    return (
      <StoryProviders>
        <ForecastView selection={SELECTION} canSubmit={false} />
      </StoryProviders>
    );
  },
};

// Eleven of the fifty-two carry no amount. The caveat is the frame's point:
// they are real deals contributing zero money to every figure below them, said
// beside the total rather than left in the receipt for somebody to find.
export const SomeDealsUnpriced: Story = {
  render: () => {
    installFetchStub(
      routes(readings({ eligible_count: 52, priced_count: 41 })),
    );
    return (
      <StoryProviders>
        <ForecastView selection={SELECTION} canSubmit={false} />
      </StoryProviders>
    );
  },
};

// The first check could not read the mail. The scope sentence gives way to
// what went unread, folded under the check so the panel stays one line tall.
export const FirstCheckCouldNotRead: Story = {
  render: () => {
    installFetchStub(
      routes(readings(), {
        readiness: "checks_incomplete",
        sources: [{ source: "mail", state: "unavailable" }],
      }),
    );
    return (
      <StoryProviders>
        <ForecastView selection={SELECTION} canSubmit={false} />
      </StoryProviders>
    );
  },
};

// Where the quarter lands, beside the sheet: the landing and the modelled
// range stand in the rail above the receipt.
export const WithLanding: Story = {
  render: () => {
    const landed = readings({
      range_low_minor: 180_000_00,
      range_high_minor: 310_000_00,
    });
    installFetchStub(
      routes({
        ...landed,
        landing: {
          amount_minor: landed.won_minor + landed.evidence_minor,
          measure: "likely",
          won_minor: landed.won_minor,
          remaining_minor: landed.evidence_minor,
        },
      }),
    );
    return (
      <StoryProviders>
        <ForecastView selection={SELECTION} canSubmit={false} />
      </StoryProviders>
    );
  },
};

export const WithLandingDark: Story = {
  ...WithLanding,
  globals: { theme: "dark" },
};

// The landing reads apart from the quarter's charts, so it stands while they
// load and when they fail. Only the charts' own place waits or says it failed.
function LandingWithCharts({
  charts,
}: Readonly<{ charts: "hangs" | "fails" }>) {
  const ranged = readings({
    range_low_minor: 180_000_00,
    range_high_minor: 310_000_00,
  });
  const landed: Readings = {
    ...ranged,
    landing: {
      amount_minor: ranged.won_minor + ranged.evidence_minor,
      measure: "likely",
      won_minor: ranged.won_minor,
      remaining_minor: ranged.evidence_minor,
    },
  };
  installFetchStub({
    ...routes(landed),
    "GET /analytics/evaluate": () =>
      charts === "hangs"
        ? new Promise(() => undefined)
        : jsonResponse({ title: "Unavailable", status: 503 }, 503),
  });
  return (
    <StoryProviders>
      <ForecastBoard
        readings={landed}
        scope={SELECTION.scope}
        period="quarter"
        locale="en"
      />
    </StoryProviders>
  );
}

export const LandingWhileChartsLoad: Story = {
  render: () => <LandingWithCharts charts="hangs" />,
};

export const LandingWhenChartsFail: Story = {
  render: () => <LandingWithCharts charts="fails" />,
};

// Recording what somebody believes will close, opened. The editor is a panel of
// its own: the lead sentence says a call moves no deal, the two fields are its
// body, and cancel and save stand in the action band under them.
export const RecordingACall: Story = {
  render: () => {
    installFetchStub(routes(readings()));
    return (
      <StoryProviders>
        <ForecastView selection={SELECTION} canSubmit />
      </StoryProviders>
    );
  },
  play: async ({ canvasElement }) => {
    // state: the call editor opens only on a press
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: englishCopy["forecast.updateCall"],
      }),
    );
    await within(canvasElement).findByRole("button", {
      name: englishCopy["forecast.saveCall"],
    });
  },
};

// Nobody has called the period. The call slot answers in WORDS rather than with
// a glyph — a slot in a row compared across must not answer with a dash — and
// carries no detail, because there is no call to say anything about.
export const NobodyHasCalled: Story = {
  render: () => {
    installFetchStub(routes(readings({ current_call: undefined })));
    return (
      <StoryProviders>
        <ForecastView selection={SELECTION} canSubmit={false} />
      </StoryProviders>
    );
  },
};

// At 390px. The strip folds to full-width ROWS — every slot declares
// `narrow="row"` — because two slots abreast on a phone clip the label AND
// ellipsize the figure, and a clipped number is a different number. The
// hairline between rows is the plate's; the tiles lose their boxes.
// Five slots — the three readings plus the landing pair — so this is the widest
// strip in the set and the one the fold matters most for.
export const EveryDealPricedPhone: Story = {
  ...EveryDealPriced,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// A share states its landing and modelled finish. A snapshot frozen before
// the landing was kept says its basis is not recorded and keeps its range.
// A team share names its team; one whose name is withheld says "Team".
function recipient(
  kind: "live" | "snapshot",
  landingKept = true,
  team?: { label?: string },
) {
  return () => {
    const shared = readings({
      range_low_minor: 200_000_00,
      range_high_minor: 360_000_00,
      ...(team
        ? {
            scope_kind: "team" as const,
            scope_id: "0194f8a0-0000-7000-8000-0000000000a1",
          }
        : {}),
    });
    const view = {
      kind,
      target: "forecast",
      as_of: kind === "snapshot" ? "2026-07-14T06:00:00Z" : undefined,
      readings: landingKept
        ? {
            ...shared,
            landing: {
              amount_minor: shared.won_minor + shared.evidence_minor,
              measure: "likely",
              won_minor: shared.won_minor,
              remaining_minor: shared.evidence_minor,
            },
          }
        : shared,
      withheld: false,
      scope_label: team?.label,
    } satisfies components["schemas"]["SharedForecastView"];
    installFetchStub({
      "GET /forecast/shared/fixture": () => jsonResponse(view),
      "GET /users/names": (_body, url) =>
        jsonResponse({
          data: url.searchParams
            .getAll("id")
            .map((id) => ({ id, display_name: "Alex Quinn" })),
        }),
    });
    return (
      <StoryProviders>
        <SharedForecastView token="fixture" />
      </StoryProviders>
    );
  };
}
export const LiveRecipient: Story = { render: recipient("live") };
export const SnapshotRecipient: Story = { render: recipient("snapshot") };
export const SnapshotRecipientBeforeTheLandingWasKept: Story = {
  render: recipient("snapshot", false),
};

export const CallHistory: Story = {
  ...EveryDealPriced,
  play: async ({ canvasElement }) => {
    // state: the history opens only on a press, and fetches then
    const summary = await within(canvasElement).findByText(
      englishCopy["forecast.callHistory"],
    );
    await userEvent.click(summary);
    await waitFor(() =>
      expect(summary.closest("details")).toHaveAttribute("open"),
    );
  },
};
export const NoCallHistory: Story = {
  ...NobodyHasCalled,
  play: CallHistory.play,
};
export const TeamRecipient: Story = {
  render: recipient("live", true, { label: "Sales DACH" }),
};
export const TeamRecipientUnnamed: Story = {
  render: recipient("live", true, {}),
};
