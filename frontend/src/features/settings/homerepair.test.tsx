/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { useQuery } from "@tanstack/react-query";
import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { suggestion } from "../../testing/dealsuggestion.fixture";
import { meFixture } from "../../testing/mefixture";
import { jsonResponse, render } from "../../testing/settings.testkit";
import { HomeRepairControls } from "./homerepair";
import {
  classificationRepairReview,
  dealRepairReview,
  proposalRepairReview as proposalReview,
  provenanceRepairReview,
  resultRepairReview,
  repairReview as review,
  settlementRepairReview,
  suggestionRepairReview,
} from "./homerepair.fixtures";

function serve(
  status = 204,
  payload = review,
  previews: unknown[] = [],
  mayRetire = true,
  mayReclassify = true,
  mayArchive = true,
  finishActivation: Promise<unknown> = Promise.resolve(),
) {
  const writes: unknown[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const request = input instanceof Request ? input : new Request(input);
      if (request.url.endsWith("/me")) {
        return jsonResponse(
          meFixture({
            allow: {
              deal: mayRetire ? ["read", "create"] : ["read"],
              activity: mayArchive
                ? mayReclassify
                  ? ["read", "update", "delete"]
                  : ["read", "delete"]
                : mayReclassify
                  ? ["read", "update"]
                  : ["read"],
            },
          }),
        );
      }
      if (request.url.includes("/deals/")) {
        return jsonResponse({ name: "Support rollout" });
      }
      if (request.url.includes("/deal-suggestions/")) {
        return jsonResponse(suggestion);
      }
      if (request.url.endsWith("/preview")) {
        previews.push(await request.json());
        return jsonResponse(payload);
      }
      if (request.url.endsWith("/activate")) {
        writes.push(await request.json());
        await finishActivation;
        return status === 204
          ? new Response(null, { status })
          : jsonResponse(
              { code: "conflict", message: "Review changed." },
              status,
            );
      }
      return jsonResponse({
        subject: "Prepare account review",
        summary: "Prepare account review",
      });
    }),
  );
  return writes;
}
afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("shows the exact deal suggestion before activating its reviewed retirement", async () => {
  const previews: unknown[] = [];
  const writes = serve(204, suggestionRepairReview, previews);
  render(<HomeRepairControls version={7} canActivate />);
  fireEvent.click(
    screen.getByRole("button", { name: englishCopy["homeRepair.suggestions"] }),
  );
  fireEvent.click(
    screen.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
  );
  const apply = await screen.findByRole("button", {
    name: "Apply 1 reviewed change",
  });
  expect(previews).toEqual([{ limit: 25, source: "suggestion" }]);
  expect(
    screen.getByText(englishCopy["homeRepair.supersede"]),
  ).toBeInTheDocument();
  const inspect = screen.getByRole("button", { name: "Inspect" });
  await waitFor(() => expect(inspect).toBeEnabled());
  fireEvent.click(inspect);
  expect(await screen.findByRole("dialog")).toBeInTheDocument();
  expect(
    await screen.findByText(
      /The buyer requested a platform migration proposal/,
    ),
  ).toBeInTheDocument();
  expect(writes).toEqual([]);
  fireEvent.click(screen.getByRole("button", { name: "Close" }));
  fireEvent.click(apply);
  await waitFor(() =>
    expect(writes).toEqual([{ version: 7, review: suggestionRepairReview }]),
  );
});

it("allows suggestion inspection but explains missing retirement authority", async () => {
  const writes = serve(204, suggestionRepairReview, [], false);
  render(<HomeRepairControls version={7} canActivate />);
  fireEvent.click(
    screen.getByRole("button", { name: englishCopy["homeRepair.suggestions"] }),
  );
  fireEvent.click(
    screen.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
  );
  expect(
    await screen.findByText(englishCopy["homeRepair.suggestionPermission"]),
  ).toBeInTheDocument();
  const inspect = screen.getByRole("button", { name: "Inspect" });
  await waitFor(() => expect(inspect).toBeEnabled());
  expect(
    screen.queryByRole("button", { name: "Apply 1 reviewed change" }),
  ).toBeNull();
  expect(writes).toEqual([]);
});

it("requires a separate explicit action after showing named tasks and their dispositions", async () => {
  const writes = serve();
  render(<HomeRepairControls version={7} canActivate />);
  expect(screen.queryByRole("button", { name: /Apply 1 reviewed/ })).toBeNull();
  fireEvent.click(
    screen.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
  );
  const apply = await screen.findByRole("button", {
    name: "Apply 1 reviewed change",
  });
  await waitFor(() =>
    expect(screen.getAllByText("Prepare account review")).toHaveLength(2),
  );
  expect(
    screen.getByText(englishCopy["homeRepair.keepReview"]),
  ).toBeInTheDocument();
  expect(writes).toEqual([]);
  fireEvent.click(apply);
  await waitFor(() => expect(writes).toEqual([{ version: 7, review }]));
  expect(
    await screen.findByText(englishCopy["homeRepair.started"]),
  ).toBeInTheDocument();
});
it("allows inspection without activation rights", async () => {
  serve();
  render(<HomeRepairControls version={7} canActivate={false} />);
  fireEvent.click(
    screen.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
  );
  await screen.findByText(englishCopy["homeRepair.keepReview"]);
  expect(screen.queryByRole("button", { name: /Apply 1 reviewed/ })).toBeNull();
});
it("keeps a refused review visible and never reports it queued", async () => {
  serve(409);
  render(<HomeRepairControls version={7} canActivate />);
  fireEvent.click(
    screen.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
  );
  fireEvent.click(
    await screen.findByRole("button", { name: "Apply 1 reviewed change" }),
  );
  await waitFor(() => expect(screen.getByRole("alert")).toBeInTheDocument());
  expect(
    screen.getByText(englishCopy["homeRepair.keepReview"]),
  ).toBeInTheDocument();
  expect(screen.queryByText(englishCopy["homeRepair.started"])).toBeNull();
});

it("reviews proposals separately and activates only their displayed snapshot", async () => {
  const previews: unknown[] = [];
  const writes = serve(204, proposalReview, previews);
  render(<HomeRepairControls version={7} canActivate />);
  fireEvent.click(screen.getByRole("button", { name: "Proposals" }));
  fireEvent.click(
    screen.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
  );
  const apply = await screen.findByRole("button", {
    name: "Apply 1 reviewed change",
  });
  expect(previews).toEqual([{ limit: 25, source: "approval" }]);
  expect(
    screen.getByText(englishCopy["homeRepair.withdraw"]),
  ).toBeInTheDocument();
  expect(
    screen.getByText(englishCopy["homeRepair.reason.duplicate"]),
  ).toBeInTheDocument();
  expect(
    screen.getByText(
      "Results to change: 0. Automatic tasks to archive: 0. Proposals to withdraw: 1. Deal suggestions to retire: 0. Keep for review: 0; keep as current work: 0.",
    ),
  ).toBeInTheDocument();
  expect(writes).toEqual([]);
  fireEvent.click(apply);
  await waitFor(() =>
    expect(writes).toEqual([{ version: 7, review: proposalReview }]),
  );
});

it("shows the exact classification change and submits its server review token", async () => {
  const previews: unknown[] = [];
  const writes = serve(204, classificationRepairReview, previews);
  render(<HomeRepairControls version={7} canActivate />);
  fireEvent.click(
    screen.getByRole("button", {
      name: englishCopy["homeRepair.classifications"],
    }),
  );
  fireEvent.click(
    screen.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
  );
  expect(
    await screen.findByText(
      "Current: Requests action. Proposed: Information only.",
    ),
  ).toBeInTheDocument();
  expect(await screen.findByText("Prepare account review")).toBeInTheDocument();
  await waitFor(() =>
    expect(screen.getByRole("button", { name: "Inspect" })).toBeEnabled(),
  );
  fireEvent.click(
    screen.getByRole("button", { name: "Apply 1 reviewed change" }),
  );
  await waitFor(() =>
    expect(writes).toEqual([
      { version: 7, review: classificationRepairReview },
    ]),
  );
  expect(previews).toEqual([{ limit: 25, source: "verdict" }]);
});

it("preserves read-only classification review without offering a refused write", async () => {
  serve(204, classificationRepairReview, [], true, false);
  render(<HomeRepairControls version={7} canActivate />);
  fireEvent.click(
    screen.getByRole("button", {
      name: englishCopy["homeRepair.classifications"],
    }),
  );
  fireEvent.click(
    screen.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
  );
  expect(
    await screen.findByText(englishCopy["homeRepair.classificationPermission"]),
  ).toBeInTheDocument();
  expect(
    screen.queryByRole("button", { name: "Apply 1 reviewed change" }),
  ).not.toBeInTheDocument();
});

it("keeps task review readable without offering an unauthorized archive", async () => {
  serve(204, review, [], true, true, false);
  render(<HomeRepairControls version={7} canActivate />);
  fireEvent.click(
    screen.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
  );
  expect(
    await screen.findByText(englishCopy["homeRepair.taskPermission"]),
  ).toBeInTheDocument();
  expect(
    screen.queryByRole("button", { name: /Apply .* reviewed change/ }),
  ).not.toBeInTheDocument();
});

it("reviews older answered requests and activates only their revalidation", async () => {
  const previews: unknown[] = [];
  const writes = serve(204, settlementRepairReview, previews);
  render(<HomeRepairControls version={7} canActivate />);
  fireEvent.click(
    screen.getByRole("button", { name: englishCopy["homeRepair.settlements"] }),
  );
  fireEvent.click(
    screen.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
  );
  expect(
    await screen.findByText("1 request is judged again."),
  ).toBeInTheDocument();
  expect(
    screen.getByText(englishCopy["homeRepair.reason.settlementHuman"]),
  ).toBeInTheDocument();
  fireEvent.click(
    screen.getByRole("button", { name: "Apply 1 reviewed change" }),
  );
  await waitFor(() =>
    expect(writes).toEqual([{ version: 7, review: settlementRepairReview }]),
  );
  expect(previews).toEqual([{ limit: 25, source: "settlement" }]);
});

it("reviews source and date corrections with update authority and no archive authority", async () => {
  const writes = serve(204, provenanceRepairReview, [], true, true, false);
  render(<HomeRepairControls version={7} canActivate />);
  fireEvent.click(
    screen.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
  );
  expect(
    await screen.findByText(englishCopy["homeRepair.normalize"]),
  ).toBeInTheDocument();
  expect(
    screen.getByText(englishCopy["homeRepair.reason.restoreSourceAndDate"]),
  ).toBeInTheDocument();
  fireEvent.click(
    screen.getByRole("button", { name: "Apply 1 reviewed change" }),
  );
  await waitFor(() =>
    expect(writes).toEqual([
      {
        version: 7,
        review: provenanceRepairReview,
        reviewed_actions: ["normalize_automatic_task"],
      },
    ]),
  );
});

it("keeps source corrections read-only without update authority", async () => {
  const writes = serve(204, provenanceRepairReview, [], true, false, true);
  render(<HomeRepairControls version={7} canActivate />);
  fireEvent.click(
    screen.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
  );
  expect(
    await screen.findByText(englishCopy["homeRepair.normalize"]),
  ).toBeInTheDocument();
  expect(
    screen.queryByRole("button", { name: "Apply 1 reviewed change" }),
  ).toBeNull();
  expect(writes).toEqual([]);
});

it("explains an adopted task when no verdict change identifies the outcome, and only then", async () => {
  const [verdictTask] = classificationRepairReview.tasks;
  for (const [tasks, explained] of [
    [[{ ...verdictTask, reason: "human_adoption_not_excluded" }], false],
    [
      [
        {
          ...verdictTask,
          reason: "human_adoption_not_excluded",
          before_verdict: undefined,
          after_verdict: undefined,
        },
      ],
      true,
    ],
  ] as const) {
    serve(204, { ...classificationRepairReview, tasks: [...tasks] });
    const view = render(<HomeRepairControls version={7} canActivate />);
    fireEvent.click(
      screen.getByRole("button", {
        name: englishCopy["homeRepair.classifications"],
      }),
    );
    fireEvent.click(
      screen.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
    );
    await screen.findByText("Prepare account review");
    const reason = screen.queryByText(englishCopy["homeRepair.reason.adopted"]);
    expect(reason !== null).toBe(explained);
    expect(
      screen.queryByText(englishCopy["homeRepair.reason.unverified"]),
    ).toBeNull();
    view.unmount();
  }
});

it("previews a deal review from a chosen day and lists what it would change", async () => {
  const user = userEvent.setup();
  const previews: unknown[] = [];
  const writes = serve(204, dealRepairReview, previews);
  render(<HomeRepairControls version={7} canActivate />);
  fireEvent.click(
    screen.getByRole("button", { name: englishCopy["homeRepair.deals"] }),
  );
  const preview = screen.getByRole("button", {
    name: englishCopy["homeRepair.preview"],
  });
  expect(preview).toBeDisabled();
  await user.type(
    screen.getByLabelText(englishCopy["homeRepair.mailSince"]),
    "2026-05-01{Enter}",
  );
  fireEvent.click(preview);
  expect(await screen.findByText("Support rollout")).toBeInTheDocument();
  expect(previews).toEqual([
    { limit: 25, source: "deal", occurred_from: "2026-05-01T00:00:00Z" },
  ]);
  expect(
    screen.getByText(
      "Judged under the core instructions, version 1a2b3c4d. A change to them refuses this review.",
    ),
  ).toBeInTheDocument();
  expect(screen.getByText("2026-06-30")).toBeInTheDocument();
  expect(screen.getByText("45000 EUR")).toBeInTheDocument();
  expect(
    screen.getByText(englishCopy["homeRepair.correction.stageValue"]),
  ).toBeInTheDocument();
  expect(
    screen.getAllByText(englishCopy["homeRepair.correction.applies"]),
  ).toHaveLength(2);
  expect(
    screen.getAllByText(englishCopy["homeRepair.correction.shown"]),
  ).toHaveLength(2);
  fireEvent.click(
    screen.getByRole("button", { name: "Apply 1 reviewed change" }),
  );
  await waitFor(() =>
    expect(writes).toEqual([
      {
        version: 7,
        review: dealRepairReview,
        reviewed_actions: ["apply_deal_corrections"],
      },
    ]),
  );
});

function press(name: string) {
  fireEvent.click(screen.getByRole("button", { name }));
}

async function chooseDay(
  user: ReturnType<typeof userEvent.setup>,
  day: string,
) {
  const field = screen.getByLabelText(englishCopy["homeRepair.mailSince"]);
  await user.clear(field);
  await user.type(field, `${day}{Enter}`);
}

it.each([
  [
    "reply",
    "homeRepair.replies",
    resultRepairReview("reply", "negative", "positive"),
    "Current: Negative. Proposed: Positive.",
  ],
  [
    "label",
    "homeRepair.labels",
    resultRepairReview("label", "other", "commitment"),
    "Current: Other. Proposed: Commitment.",
  ],
] as const)(
  "reviews %s results from a chosen day and activates what it showed",
  async (source, pill, payload, change) => {
    const user = userEvent.setup();
    const previews: unknown[] = [];
    const writes = serve(204, payload, previews);
    render(<HomeRepairControls version={7} canActivate />);
    press(englishCopy[pill]);
    expect(
      screen.getByRole("button", { name: englishCopy["homeRepair.preview"] }),
    ).toBeDisabled();
    await chooseDay(user, "2026-05-01");
    press(englishCopy["homeRepair.preview"]);
    expect(await screen.findByText(change)).toBeInTheDocument();
    expect(previews).toEqual([
      { limit: 25, source, occurred_from: "2026-05-01T00:00:00Z" },
    ]);
    press("Apply 1 reviewed change");
    await waitFor(() =>
      expect(writes).toEqual([{ version: 7, review: payload }]),
    );
  },
);

it.each([
  ["reply", "homeRepair.replies", "positive", "enthusiastic"],
  ["label", "homeRepair.labels", "escalation", "meeting"],
] as const)(
  "gives the reason in place of a %s value it has no word for",
  async (source, pill, before, after) => {
    const user = userEvent.setup();
    serve(204, resultRepairReview(source, before, after));
    render(<HomeRepairControls version={7} canActivate />);
    press(englishCopy[pill]);
    await chooseDay(user, "2026-05-01");
    press(englishCopy["homeRepair.preview"]);
    expect(
      await screen.findByText(
        englishCopy["homeRepair.reason.classificationChanged"],
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(/^Current:/)).toBeNull();
  },
);

it("says why a reviewed reply result cannot be applied without editing rights", async () => {
  const user = userEvent.setup();
  serve(
    204,
    resultRepairReview("reply", "neutral", "positive"),
    [],
    true,
    false,
  );
  render(<HomeRepairControls version={7} canActivate />);
  press(englishCopy["homeRepair.replies"]);
  await chooseDay(user, "2026-05-01");
  press(englishCopy["homeRepair.preview"]);
  expect(
    await screen.findByText(englishCopy["homeRepair.classificationPermission"]),
  ).toBeInTheDocument();
  expect(screen.queryByRole("button", { name: /^Apply/ })).toBeNull();
});

it("reads the next page from the same day, and drops the review when the day or source changes", async () => {
  const user = userEvent.setup();
  const previews: unknown[] = [];
  const one = resultRepairReview("label", "other", "meeting");
  const tasks = Array.from({ length: 25 }, (_, index) =>
    one.tasks.map((task) => ({
      ...task,
      id: `00000000-0000-0000-0000-0000000001${String(index).padStart(2, "0")}`,
    })),
  ).flat();
  serve(204, { ...one, tasks }, previews);
  render(<HomeRepairControls version={7} canActivate />);
  press(englishCopy["homeRepair.labels"]);
  await chooseDay(user, "2026-05-01");
  press(englishCopy["homeRepair.preview"]);
  const next = await screen.findByRole("button", {
    name: englishCopy["homeRepair.next"],
  });
  fireEvent.click(next);
  await waitFor(() =>
    expect(previews.at(-1)).toEqual({
      limit: 25,
      source: "label",
      occurred_from: "2026-05-01T00:00:00Z",
      after: "00000000-0000-0000-0000-000000000124",
    }),
  );
  await screen.findByRole("button", { name: "Apply 1 reviewed change" });
  await chooseDay(user, "2026-05-02");
  expect(screen.queryByRole("button", { name: /^Apply/ })).toBeNull();
  press(englishCopy["homeRepair.preview"]);
  await screen.findByRole("button", { name: "Apply 1 reviewed change" });
  press(englishCopy["homeRepair.replies"]);
  expect(screen.queryByRole("button", { name: /^Apply/ })).toBeNull();
});

it("holds the kind and the day while an activation runs, and frees them after", async () => {
  const user = userEvent.setup();
  let finish: (value?: unknown) => void = () => {};
  const running = new Promise((resolve) => {
    finish = resolve;
  });
  const payload = resultRepairReview("reply", "negative", "positive");
  const writes = serve(204, payload, [], true, true, true, running);
  render(<HomeRepairControls version={7} canActivate />);
  press(englishCopy["homeRepair.replies"]);
  await chooseDay(user, "2026-05-01");
  press(englishCopy["homeRepair.preview"]);
  await user.click(
    await screen.findByRole("button", { name: "Apply 1 reviewed change" }),
  );
  await waitFor(() => expect(writes).toHaveLength(1));
  const other = screen.getByRole("button", {
    name: englishCopy["homeRepair.labels"],
  });
  const day = screen.getByLabelText(englishCopy["homeRepair.mailSince"]);
  expect(other).toBeDisabled();
  expect(day).toBeDisabled();

  finish();
  expect(
    await screen.findByText(englishCopy["homeRepair.started"]),
  ).toBeInTheDocument();
  expect(other).toBeEnabled();
  expect(day).toBeEnabled();
});

it("frees the controls once the activation is stored, though the task list never reloads", async () => {
  const user = userEvent.setup();
  let reads = 0;
  function TaskList() {
    const list = useQuery({
      queryKey: ["admin", "data-tasks"],
      queryFn: () => {
        reads += 1;
        return reads === 1 ? "loaded" : new Promise<string>(() => {});
      },
    });
    return <p>{list.data}</p>;
  }
  serve();
  render(
    <>
      <TaskList />
      <HomeRepairControls version={7} canActivate />
    </>,
  );
  await screen.findByText("loaded");
  press(englishCopy["homeRepair.preview"]);
  await user.click(await screen.findByRole("button", { name: /^Apply/ }));
  await waitFor(() => expect(reads).toBe(2));
  expect(
    await screen.findByText(englishCopy["homeRepair.started"]),
  ).toBeInTheDocument();
  expect(
    screen.getByRole("button", { name: englishCopy["homeRepair.labels"] }),
  ).toBeEnabled();
});
