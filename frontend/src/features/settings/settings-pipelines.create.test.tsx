/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { act, cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { en } from "../../i18n/en";
import { type GrantSpec, meFixture } from "../../testing/mefixture";
import {
  jsonResponse,
  PIPELINE_ADMIN,
  render,
} from "../../testing/settings.testkit";
import { PipelinesCard } from "./settings.pipelines";

// The second pipeline brings the catalog, which takes "New pipeline" off the
// lone pipeline's head. Focus must not fall to <body>. The same server answers
// the refused restore and the open exit criteria of a ladder.

beforeEach(() => {
  globalThis.history.replaceState(null, "", "#/settings/pipelines");
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type Pipeline = Readonly<{
  id: string;
  name: string;
  is_default: boolean;
  position: number;
  version: number;
  archived_at?: string;
  stages: readonly unknown[];
}>;

const SALES: Pipeline = {
  id: "pl",
  name: "Sales",
  is_default: true,
  position: 0,
  version: 3,
  stages: [],
};

const RETIRED: Pipeline = {
  id: "pl-old",
  name: "Retired line",
  is_default: false,
  position: 1,
  version: 4,
  archived_at: "2026-09-01T00:00:00Z",
  stages: [],
};

type Answers = Readonly<{
  criteria?: readonly unknown[];
  restoreRefusal?: string;
}>;

// The catalog is state: a created pipeline is in the next read.
function server(
  start: readonly Pipeline[],
  me: Readonly<{ allow?: GrantSpec; seat?: "full" | "read" }> = {},
  answers: Answers = {},
) {
  let catalog = [...start];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL) => {
      const request =
        input instanceof Request ? input : new Request(String(input));
      const path = new URL(request.url).pathname;
      if (path.endsWith("/v1/me")) {
        return jsonResponse(
          meFixture({ allow: me.allow ?? PIPELINE_ADMIN, seat: me.seat }),
        );
      }
      if (path.endsWith("/v1/pipelines") && request.method === "POST") {
        const body = await request.json();
        const created = { id: "pl-new", version: 1, ...body };
        catalog = [...catalog, created];
        return jsonResponse(created, 201);
      }
      if (path.endsWith("/restore") && answers.restoreRefusal) {
        return jsonResponse(
          {
            title: "Restore refused",
            status: 409,
            detail: answers.restoreRefusal,
          },
          409,
        );
      }
      if (path.endsWith("/v1/pipelines")) {
        return jsonResponse({ data: catalog, page: { next_cursor: null } });
      }
      if (path.endsWith("/exit-criteria")) {
        return jsonResponse({
          data: answers.criteria ?? [],
          page: { next_cursor: null },
        });
      }
      return jsonResponse({ data: [], page: { next_cursor: null } });
    }),
  );
}

async function createFromHead(alone: string) {
  const user = userEvent.setup();
  render(<PipelinesCard />);
  const head = await screen.findByRole("region", { name: alone });
  await user.click(
    await within(head).findByRole("button", { name: en["pipeline.new"] }),
  );
  await user.type(screen.getByLabelText(/Name/), "Partnerships");
  await user.click(screen.getByRole("button", { name: "Create" }));
  await screen.findByRole("region", { name: en["pipeline.catalog"] });
}

describe("PipelinesCard: the second pipeline", () => {
  it("hands focus to the new pipeline's name when one in use becomes two", async () => {
    server([SALES]);
    await createFromHead("Sales");
    await waitFor(() =>
      expect(document.activeElement).toBe(
        screen.getByRole("heading", { name: "Partnerships" }).firstElementChild,
      ),
    );
  });

  it("hands focus to the new pipeline's name when only a retired one stood", async () => {
    server([RETIRED]);
    await createFromHead("Retired line");
    await waitFor(() =>
      expect(document.activeElement).toBe(
        screen.getByRole("heading", { name: "Partnerships" }).firstElementChild,
      ),
    );
  });

  it("leaves focus on New pipeline when the catalog already held it", async () => {
    server([
      SALES,
      { ...SALES, id: "pl-2", name: "Enterprise", is_default: false },
    ]);
    await createFromHead("All pipelines");
    await screen.findByRole("heading", { name: "Partnerships" });
    expect(document.activeElement?.textContent).toMatch(/New pipeline/);
  });
});

const TWO_PIPELINES = [
  SALES,
  { ...SALES, id: "pl-2", name: "Enterprise", is_default: false },
];

describe("PipelinesCard: a refusal that lands mid-edit", () => {
  it("closes the New pipeline dialog when the create grant is withdrawn", async () => {
    const user = userEvent.setup();
    server(TWO_PIPELINES);
    const { client } = render(<PipelinesCard />);
    await user.click(
      await screen.findByRole("button", { name: en["pipeline.new"] }),
    );
    expect(screen.getByLabelText(/Name/)).toBeTruthy();
    act(() => {
      client.setQueryData(
        ["me"],
        meFixture({ allow: { pipeline: ["read", "update"] } }),
      );
    });
    await waitFor(() => expect(screen.queryByLabelText(/Name/)).toBeNull());
    expect(
      screen.queryByRole("button", { name: en["pipeline.new"] }),
    ).toBeNull();
    expect(screen.getByText(en["pipeline.createRefused"])).toBeTruthy();
  });

  it("closes the New stage dialog when the update grant is withdrawn", async () => {
    const user = userEvent.setup();
    server(TWO_PIPELINES);
    const { client } = render(<PipelinesCard />);
    await user.click(await screen.findByTestId("new-stage-pl"));
    expect(screen.getByLabelText("Name *")).toBeTruthy();
    act(() => {
      client.setQueryData(
        ["me"],
        meFixture({ allow: { pipeline: ["read", "create"] } }),
      );
    });
    await waitFor(() => expect(screen.queryByLabelText("Name *")).toBeNull());
    expect(screen.queryByTestId("new-stage-pl")).toBeNull();
    expect(screen.getByText(en["stage.createRefused"])).toBeTruthy();
  });
});

describe("PipelinesCard: a read seat", () => {
  // The role grants both verbs and the seat is what refuses. So the sentence
  // must send the reader to a seat upgrade rather than a role change.
  it("names the seat once, not the role, for the missing create verbs", async () => {
    server(TWO_PIPELINES, { seat: "read" });
    render(<PipelinesCard />);
    expect(await screen.findAllByText(en["settings.seatRefused"])).toHaveLength(
      1,
    );
    await screen.findByRole("heading", { name: "Sales" });
    expect(
      screen.queryByRole("button", { name: en["pipeline.new"] }),
    ).toBeNull();
    expect(screen.queryByTestId("new-stage-pl")).toBeNull();
  });
});

describe("PipelinesCard: a role that may only retire", () => {
  it("names both missing verbs once, and offers neither", async () => {
    server(TWO_PIPELINES, { allow: { pipeline: ["read", "delete"] } });
    render(<PipelinesCard />);
    expect(
      await screen.findAllByText(en["pipeline.createAllRefused"]),
    ).toHaveLength(1);
    await screen.findByRole("heading", { name: "Sales" });
    expect(screen.queryByText(en["record.roleReadsOnly"])).toBeNull();
    expect(
      screen.queryByRole("button", { name: en["pipeline.new"] }),
    ).toBeNull();
    expect(screen.queryByTestId("new-stage-pl")).toBeNull();
  });
});

describe("PipelinesCard: a name already in use", () => {
  it("says on the name field that another pipeline has the name", async () => {
    server([SALES]);
    const served = globalThis.fetch;
    vi.stubGlobal("fetch", async (input: RequestInfo | URL) => {
      if (input instanceof Request && input.method === "POST") {
        return jsonResponse(
          {
            status: 409,
            code: "pipeline_name_taken",
            detail: "a pipeline with this name already exists",
          },
          409,
        );
      }
      return served(input);
    });
    const user = userEvent.setup();
    render(<PipelinesCard />);
    const head = await screen.findByRole("region", { name: "Sales" });
    await user.click(
      await within(head).findByRole("button", { name: en["pipeline.new"] }),
    );
    await user.type(screen.getByLabelText(/Name/), "Sales");
    await user.click(screen.getByRole("button", { name: "Create" }));
    expect(await screen.findByText(en["pipeline.nameTaken"])).toBeTruthy();
    expect(screen.getByLabelText(/Name/).getAttribute("aria-invalid")).toBe(
      "true",
    );
    expect(
      screen.queryByText("a pipeline with this name already exists"),
    ).toBeNull();
  });
});

describe("PipelinesCard: a new stage's refusals", () => {
  async function openNewStage(posted: unknown[], answer?: () => Response) {
    server([SALES]);
    const served = globalThis.fetch;
    vi.stubGlobal("fetch", async (input: RequestInfo | URL) => {
      if (input instanceof Request && input.method === "POST") {
        posted.push(await input.clone().json());
        if (answer) return answer();
      }
      return served(input);
    });
    const user = userEvent.setup();
    render(<PipelinesCard />);
    await user.click(await screen.findByTestId("new-stage-pl"));
    const form = within(screen.getByRole("dialog"));
    await user.type(form.getByLabelText("Name *"), "Discovery");
    return { user, form };
  }

  it("asks for the win probability of an open stage before sending", async () => {
    const posted: unknown[] = [];
    const { user, form } = await openNewStage(posted);
    await user.click(form.getByRole("button", { name: "Create" }));
    expect(await form.findByText("Win probability is required.")).toBeTruthy();
    expect(posted).toEqual([]);
  });

  it("says on the name field that the pipeline already has the stage", async () => {
    const posted: unknown[] = [];
    const { user, form } = await openNewStage(posted, () =>
      jsonResponse(
        {
          status: 409,
          code: "stage_name_taken",
          detail: 'this pipeline already has a stage called "Discovery"',
        },
        409,
      ),
    );
    const name = form.getByLabelText("Name *");
    expect(name).toHaveAttribute("data-character-limit", "120");
    await user.type(form.getByLabelText(/Win probability/), "40");
    await user.click(form.getByRole("button", { name: "Create" }));
    await waitFor(() =>
      expect(name).toHaveAccessibleDescription(en["stage.nameTaken"]),
    );
    expect(posted).toHaveLength(1);
  });

  it("asks for a whole number before sending", async () => {
    const posted: unknown[] = [];
    const { user, form } = await openNewStage(posted);
    await user.type(form.getByLabelText(/Win probability/), "50.5");
    await user.click(form.getByRole("button", { name: "Create" }));
    expect(
      await form.findByText("Enter a whole number for Win probability."),
    ).toBeTruthy();
    expect(posted).toEqual([]);
  });

  it("states the bounds in percent before sending", async () => {
    const posted: unknown[] = [];
    const { user, form } = await openNewStage(posted);
    await user.type(form.getByLabelText(/Win probability/), "-1");
    await user.click(form.getByRole("button", { name: "Create" }));
    expect(
      await form.findByText("Win probability must be from 0% to 100%."),
    ).toBeTruthy();
    expect(posted).toEqual([]);
  });

  it("puts the server's refusal on the field, by its label and in percent", async () => {
    const posted: unknown[] = [];
    const { user, form } = await openNewStage(posted, () =>
      jsonResponse(
        {
          status: 422,
          code: "validation_error",
          detail: "win_probability is out of range",
          details: {
            errors: [
              {
                field: "win_probability",
                code: "out_of_range",
                message: "`win_probability` must be a number from 0 to 100",
                params: { min: "0", max: "100" },
              },
            ],
          },
        },
        422,
      ),
    );
    await user.type(form.getByLabelText(/Win probability/), "40");
    await user.click(form.getByRole("button", { name: "Create" }));
    expect(
      await form.findByText("Win probability must be from 0% to 100%."),
    ).toBeTruthy();
    expect(form.queryByText(/`win_probability`/)).toBeNull();
    expect(posted).toHaveLength(1);
  });
});

describe("PipelinesCard: a restore the server refuses", () => {
  it("says the refusal's reason where the retired pipeline stands", async () => {
    const user = userEvent.setup();
    const reason = "A pipeline named Retired line is already in use.";
    server([RETIRED], {}, { restoreRefusal: reason });
    render(<PipelinesCard />);
    await user.click(await screen.findByRole("button", { name: "Restore" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(reason);
  });
});

const OPEN_STAGES = [
  ["s1", "Discover", 1],
  ["s2", "Propose", 2],
].map(([id, name, position]) => ({
  id,
  pipeline_id: "pl",
  name,
  position,
  semantic: "open",
  win_probability: 25 * Number(position),
  version: 1,
  exit_criteria: { required: 1, optional: 0 },
}));

const CRITERION = {
  id: "c1",
  stage_id: "s1",
  key: "budget_confirmed",
  label: "Buyer confirmed the budget",
  kind: "buyer_confirmed",
  required: true,
  position: 1,
  version: 1,
};

describe("PipelinesCard: a ladder's open exit criteria", () => {
  it("keeps one stage's criteria open at a time", async () => {
    const user = userEvent.setup();
    server([{ ...SALES, stages: OPEN_STAGES }]);
    render(<PipelinesCard />);
    const discover = await screen.findByRole("button", {
      name: "Exit criteria for Discover",
    });
    const propose = screen.getByRole("button", {
      name: "Exit criteria for Propose",
    });
    await user.click(discover);
    await user.click(propose);
    expect(propose).toHaveAttribute("aria-expanded", "true");
    expect(discover).toHaveAttribute("aria-expanded", "false");
  });

  it("shows a reader each criterion and offers no verb to add or remove one", async () => {
    const user = userEvent.setup();
    server(
      [{ ...SALES, stages: OPEN_STAGES }],
      { allow: { pipeline: ["read"] } },
      { criteria: [CRITERION] },
    );
    render(<PipelinesCard />);
    await user.click(
      await screen.findByRole("button", { name: "Exit criteria for Discover" }),
    );
    expect(await screen.findByText(CRITERION.label)).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: en["stage.criteria.add"] }),
    ).toBeNull();
    expect(screen.queryByRole("button", { name: /^Remove / })).toBeNull();
  });
});
