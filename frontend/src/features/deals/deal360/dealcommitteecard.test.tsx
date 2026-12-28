/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../../api/schema";
import { LocaleProvider, translate } from "../../../i18n";
import { en } from "../../../i18n/en";
import { meFixture } from "../../../testing/mefixture";
import { DealCommitteeCard } from "./dealcommitteecard";

// The card draws our team from the deal's responsibilities and their team
// from the coverage read. Each seat shows its role and whether we are in
// touch, each gap names the seat it misses, and one line counts their side.
// Nothing is claimed that a read did not say.

type DealCoverage = components["schemas"]["DealCoverage"];

const DEAL = "01a02e25-a5ac-7099-8099-581cbf001a99";
const OWNER = "01a02be9-0000-7000-8000-00000000aa01";

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "content-type": "application/json" },
  });
}

type RecordAssignment = components["schemas"]["RecordAssignment"];

// One responsibility as the assignments read returns it.
function held(
  id: string,
  name: string,
  role: string,
  kind: RecordAssignment["subject_kind"] = "user",
): RecordAssignment {
  return {
    id: `a-${id}`,
    record_type: "deal",
    record_id: DEAL,
    subject_kind: kind,
    subject_id: id,
    subject_name: name,
    subject_inactive: false,
    role_id: `r-${role}`,
    role_key: role.toLowerCase().replaceAll(" ", "_"),
    role_label: role,
    role_active: true,
    version: 1,
    created_at: "2026-09-01T00:00:00Z",
    updated_at: "2026-09-01T00:00:00Z",
  };
}

// One stakeholder edge on the deal, as GET /relationships?deal_id answers it.
const EDGE = {
  can_archive: true,
  can_update: true,
  id: "rel-1",
  kind: "deal_stakeholder",
  deal_id: DEAL,
  contact_id: "c-1",
  role: "champion",
  is_current_primary: false,
  source: "manual",
  captured_by: "human:u-1",
  version: 1,
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

function stubFetch(
  grants: readonly ("read" | "create" | "update" | "delete")[] = [
    "read",
    "create",
  ],
  team: readonly RecordAssignment[] = [],
  deleted: string[] = [],
  edge: object = EDGE,
) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      if (request.method === "DELETE") {
        deleted.push(new URL(request.url).pathname);
        return new Response(null, { status: 204 });
      }
      if (request.url.includes("/relationships")) {
        return json({ data: [edge], page: { next_cursor: null } });
      }
      if (request.url.endsWith("/v1/me")) {
        return json(meFixture({ allow: { relationship: grants } }));
      }
      if (request.url.includes("/users/names")) {
        return json({ data: [{ id: OWNER, display_name: "Lena Fischer" }] });
      }
      if (request.url.includes(`/records/deal/${DEAL}/assignments`)) {
        return json({ data: team });
      }
      return json({ data: [], page: { next_cursor: null } });
    }),
  );
}

const coverage = (over: Partial<DealCoverage> = {}): DealCoverage => ({
  deal_id: DEAL,
  max_engaged_seats: 1,
  stakeholders: [
    {
      contact_id: "c-1",
      contact_name: "Mai Trần",
      role: "champion",
      engaged: true,
    },
    {
      contact_id: "c-2",
      contact_name: "Bảo Nguyễn",
      role: "economic_buyer",
      engaged: false,
    },
  ],
  our_side: [],
  risks: [],
  sections_omitted: [],
  ...over,
});

function draw(
  view: DealCoverage | undefined,
  state: Partial<{
    withheld: boolean;
    pending: boolean;
    canWrite: boolean;
  }> = {},
) {
  render(
    <QueryClientProvider
      client={
        new QueryClient({ defaultOptions: { queries: { retry: false } } })
      }
    >
      <LocaleProvider initial="en">
        <DealCommitteeCard
          canWrite={state.canWrite ?? true}
          dealId={DEAL}
          ownerId={OWNER}
          coverage={view}
          withheld={state.withheld ?? false}
          pending={state.pending ?? false}
          roleLabel={(role) => ROLE_WORDS[role] ?? role}
        />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

const ROLE_WORDS: Record<string, string> = {
  champion: en["co.roleLabel.champion"],
  economic_buyer: en["co.roleLabel.economic_buyer"],
  blocker: en["co.roleLabel.blocker"],
  influencer: en["co.roleLabel.influencer"],
  user: en["co.roleLabel.user"],
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("the deal's committee card", () => {
  it("names each seat with its role and whether we are in touch", async () => {
    stubFetch();
    draw(coverage());
    expect(await screen.findByText("Mai Trần")).toBeInTheDocument();
    expect(
      screen.getByText(
        translate("en", "deal.committee.seatSub", {
          role: translate("en", "co.roleLabel.champion"),
          engagement: translate("en", "deal.committee.legendEngaged"),
        }),
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        translate("en", "deal.committee.seatSub", {
          role: translate("en", "co.roleLabel.economic_buyer"),
          engagement: translate("en", "deal.committee.legendQuiet"),
        }),
      ),
    ).toBeInTheDocument();
  });

  it("names the missing champion and opens the stakeholder form on that role", async () => {
    stubFetch();
    const user = userEvent.setup();
    draw(
      coverage({
        risks: [{ kind: "coverage_gap", summary: "no engaged champion" }],
      }),
    );
    const gap = await screen.findByText(
      translate("en", "deal.committee.missing.champion"),
    );
    const verbs = await screen.findAllByRole("button", {
      name: translate("en", "rel.addStakeholder"),
    });
    const forGap = verbs.find(
      (verb) => verb.getAttribute("aria-describedby") === gap.id,
    );
    expect(forGap).toBeDefined();
    if (forGap) {
      const icon = forGap.querySelector(".dc-face-open");
      if (!icon) throw new Error("The add icon must belong to its button");
      await user.click(icon);
    }
    const dialog = await screen.findByRole("dialog");
    expect(
      within(dialog).getByRole("textbox", {
        name: translate("en", "rel.role"),
      }),
    ).toHaveValue(translate("en", "co.roleLabel.champion"));
  });

  // Six colleagues hold jobs on the deal and one handles most exchanges. The
  // card lists all six and marks the one. The finding's words claim no headcount.
  it("lists six colleagues and marks the one the finding names", async () => {
    const six = [
      held(OWNER, "Lena Fischer", "Sales owner"),
      held("u-2", "Tomás Reyes", "Delivery owner"),
      held("u-3", "Ana Lima", "Solution engineer"),
      held("u-4", "Kai Brandt", "Legal"),
      held("u-5", "Mia Chen", "Finance"),
      held("u-6", "Noah Weber", "Executive sponsor"),
    ];
    stubFetch(["read", "create"], six);
    draw(
      coverage({
        risks: [
          {
            kind: "single_threaded_ours",
            summary: "one colleague carries almost all the contact",
            user_ids: ["u-3"],
          },
        ],
      }),
    );
    const ours = within(
      await screen.findByRole("region", {
        name: translate("en", "deal.committee.ourTeam"),
      }),
    );
    await ours.findByText("Noah Weber");
    expect(
      ours
        .getAllByRole("listitem")
        .filter((row) => !row.querySelector(".dc-face-open")),
    ).toHaveLength(6);
    expect(ours.getByText("Owner, Sales owner")).toBeInTheDocument();
    const badge = ours.getByText(
      translate("en", "deal.committee.carriesContact"),
    );
    expect(badge.closest("li")).toHaveTextContent("Ana Lima");
    for (const words of [
      translate("en", "coverage.risk.single_threaded_ours"),
      document.body.textContent ?? "",
    ]) {
      expect(words).not.toMatch(/only one colleague|covered by one colleague/i);
    }
  });

  it("says the rest of our team could not be read rather than listing the owner as all of it", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async (request: Request) => {
        if (request.url.endsWith("/v1/me")) {
          return json(meFixture({ allow: { relationship: ["read"] } }));
        }
        if (request.url.includes("/users/names")) {
          return json({ data: [{ id: OWNER, display_name: "Lena Fischer" }] });
        }
        if (request.url.includes("/assignments")) {
          return json({ title: "Forbidden", status: 403 }, 403);
        }
        return json({ data: [], page: { next_cursor: null } });
      }),
    );
    draw(coverage());
    expect(
      await screen.findByText(translate("en", "deal.committee.teamUnread")),
    ).toBeInTheDocument();
    expect(screen.getByText("Lena Fischer")).toBeInTheDocument();
  });

  it("counts who is named and engaged in the card's foot, in warning ink while a gap stands", async () => {
    stubFetch();
    draw(
      coverage({
        risks: [{ kind: "single_threaded_theirs", summary: "one thread" }],
      }),
    );
    const foot = await screen.findByText(
      translate("en", "deal.committee.foot", { named: "2", engaged: "1" }),
    );
    expect(foot).toHaveClass("overviewcard-foot-warn");
  });

  it("draws no Missing line and counts every seat when no gap stands", async () => {
    stubFetch();
    const [first, second] = coverage().stakeholders;
    draw(
      coverage({
        stakeholders: [
          first,
          second,
          {
            contact_id: "c-3",
            contact_name: "Linh Phạm",
            role: "influencer",
            engaged: true,
          },
        ],
      }),
    );
    await screen.findByText("Linh Phạm");
    expect(screen.queryByText(/^Missing:/)).toBeNull();
    expect(
      screen.getByText(
        translate("en", "deal.committee.foot", { named: "3", engaged: "2" }),
      ),
    ).toBeInTheDocument();
  });

  it("puts our owner on our side of the picture", async () => {
    stubFetch();
    draw(coverage());
    expect(await screen.findByText("Lena Fischer")).toBeInTheDocument();
  });

  it("says nobody is named once the read has answered with no one", async () => {
    stubFetch();
    draw(coverage({ stakeholders: [] }));
    expect(
      await screen.findByText(translate("en", "deal.standing.committee.none")),
    ).toBeInTheDocument();
  });

  it("keeps the add row when nobody is named yet", async () => {
    stubFetch();
    draw(coverage({ stakeholders: [] }));
    await screen.findByText(translate("en", "deal.standing.committee.none"));
    expect(await screen.findAllByTestId("add-relationship")).toHaveLength(1);
  });

  it("says the seats are withheld rather than that nobody is named", async () => {
    stubFetch();
    draw(coverage({ stakeholders: [] }), { withheld: true });
    await screen.findByText(translate("en", "deal.committee.card"));
    expect(
      screen.queryByText(translate("en", "deal.standing.committee.none")),
    ).toBeNull();
  });

  // Both teams end on one add row, in the same place and style, and the
  // card's header carries no second Add.
  it("ends each team on its own add row", async () => {
    stubFetch();
    draw(coverage());
    const ours = within(
      await screen.findByRole("region", {
        name: translate("en", "deal.committee.ourTeam"),
      }),
    );
    const theirs = within(
      screen.getByRole("region", {
        name: translate("en", "deal.committee.theirTeam"),
      }),
    );
    expect(
      await ours.findByRole("button", {
        name: translate("en", "deal.committee.addColleague"),
      }),
    ).toBeInTheDocument();
    expect(theirs.getAllByTestId("add-relationship")).toHaveLength(1);
    expect(screen.getAllByTestId("add-relationship")).toHaveLength(1);
  });

  it("lets a missing seat's row stand in for the add row", async () => {
    stubFetch();
    draw(
      coverage({
        risks: [{ kind: "coverage_gap", summary: "no engaged champion" }],
      }),
    );
    await screen.findByText(translate("en", "deal.committee.missing.champion"));
    expect(await screen.findAllByTestId("add-relationship")).toHaveLength(1);
  });

  it("offers no way to add a seat to a reader whose role holds no grant", async () => {
    stubFetch(["read"]);
    draw(coverage());
    await screen.findByText("Mai Trần");
    expect(screen.queryByTestId("add-relationship")).toBeNull();
  });

  // The committee is where a stakeholder is added, so it is where one is
  // changed or taken off. Each seat's row carries its Edit and Remove.
  it("takes a stakeholder off the deal from the committee card", async () => {
    const deleted: string[] = [];
    stubFetch(["read", "create", "update", "delete"], [], deleted);
    const user = userEvent.setup();
    draw(coverage());
    expect(
      await screen.findByRole("button", {
        name: translate("en", "rel.editStakeholder"),
      }),
    ).toBeInTheDocument();
    await user.click(await screen.findByTestId("remove-relationship"));
    const dialog = await screen.findByRole("dialog");
    await user.click(
      within(dialog).getByRole("button", {
        name: translate("en", "rel.remove"),
      }),
    );
    await vi.waitFor(() =>
      expect(deleted).toEqual(["/v1/relationships/rel-1"]),
    );
  });

  // The default member holds no relationship delete grant. Writing the deal is
  // what lets that seat take a stakeholder off, as the server admits.
  it("offers Remove to a deal writer who holds no delete grant", async () => {
    const deleted: string[] = [];
    stubFetch(["read", "create", "update"], [], deleted);
    const user = userEvent.setup();
    draw(coverage());
    await user.click(await screen.findByTestId("remove-relationship"));
    await user.click(
      within(await screen.findByRole("dialog")).getByRole("button", {
        name: translate("en", "rel.remove"),
      }),
    );
    await vi.waitFor(() =>
      expect(deleted).toEqual(["/v1/relationships/rel-1"]),
    );
  });

  // The list says per edge whether the caller may archive it. A stakeholder on
  // a deal the seat cannot write gets no Remove, whatever the delete grant.
  it("offers no Remove on an edge the server says the caller may not archive", async () => {
    stubFetch(["read", "create", "update", "delete"], [], [], {
      ...EDGE,
      can_archive: false,
    });
    draw(coverage());
    await screen.findByRole("button", {
      name: translate("en", "rel.editStakeholder"),
    });
    expect(screen.queryByTestId("remove-relationship")).toBeNull();
  });

  // A reader who may not write the deal is offered no verb on a seat.
  it("offers no change for a reader who cannot write the deal", async () => {
    stubFetch(["read", "create", "update", "delete"]);
    draw(coverage(), { canWrite: false });
    await screen.findByText("Mai Trần");
    expect(screen.queryByTestId("remove-relationship")).toBeNull();
    expect(
      screen.queryByRole("button", {
        name: translate("en", "rel.editStakeholder"),
      }),
    ).toBeNull();
  });

  it("marks a contact Margince seated, and only that one", async () => {
    stubFetch(["read"], [], [], { ...EDGE, source: "deal_seats" });
    draw(coverage());
    const mark = await screen.findByText(
      translate("en", "deal.committee.added"),
    );
    expect(mark.closest("li")).toHaveTextContent("Mai Trần");
    expect(
      screen.getAllByText(translate("en", "deal.committee.added")),
    ).toHaveLength(1);
  });

  // A colleague Margince seated can be taken off here; the jobs a colleague gave
  // stay for the deal's team panel.
  it("says why a seated contact was added when the keyboard reaches its row", async () => {
    stubFetch(["read"], [], [], { ...EDGE, source: "deal_seats" });
    draw(coverage());
    const mark = await screen.findByText(
      translate("en", "deal.committee.added"),
    );
    const row = mark.closest("button");
    if (!row) {
      throw new Error("the seated contact's row is no button");
    }
    row.focus();
    expect(await screen.findByRole("tooltip")).toHaveTextContent(
      translate("en", "deal.committee.added"),
    );
  });

  it("takes a colleague Margince added off the deal", async () => {
    const deleted: string[] = [];
    stubFetch(
      ["read"],
      [
        {
          ...held("u-2", "Josh Ziethen", "On the deal"),
          source: "deal_seats",
        },
        held("u-3", "Ana Lima", "Legal"),
      ],
      deleted,
    );
    const user = userEvent.setup();
    draw(coverage());
    await screen.findByText("Josh Ziethen");
    expect(
      screen.queryByRole("button", {
        name: translate("en", "deal.committee.takeOff", { name: "Ana Lima" }),
      }),
    ).toBeNull();
    await user.click(
      screen.getByRole("button", {
        name: translate("en", "deal.committee.takeOff", {
          name: "Josh Ziethen",
        }),
      }),
    );
    await vi.waitFor(() => expect(deleted).toEqual(["/v1/assignments/a-u-2"]));
  });

  it("names who talks to which seat, and the seat nobody has reached", async () => {
    stubFetch();
    draw(
      coverage({
        stakeholders: [
          {
            contact_id: "c-1",
            contact_name: "Mai Trần",
            role: "champion",
            engaged: true,
            reach: "reached",
          },
          {
            contact_id: "c-2",
            contact_name: "Bảo Nguyễn",
            role: "economic_buyer",
            engaged: false,
            reach: "not_reached",
          },
        ],
        lines: [
          {
            user_id: OWNER,
            colleague_name: "Lena Fischer",
            contact_id: "c-1",
            last_inbound_at: "2026-11-04T09:00:00Z",
          },
        ],
      }),
    );
    const lines = await screen.findByRole("region", {
      name: translate("en", "deal.committee.lines.title"),
    });
    expect(within(lines).getAllByRole("listitem")).toHaveLength(2);
    expect(
      within(lines).getByText(/Lena Fischer with Mai Tr.n: They wrote/),
    ).toBeInTheDocument();
    expect(
      within(lines).getByText(
        translate("en", "deal.committee.lines.unreached", {
          contact: "Bảo Nguyễn",
        }),
      ),
    ).toBeInTheDocument();
  });

  it("draws no pairs and calls no seat unreached when the read withheld them", async () => {
    stubFetch();
    draw(coverage({ lines: undefined }));
    await screen.findByText("Mai Trần");
    expect(
      screen.queryByText(translate("en", "deal.committee.lines.title")),
    ).not.toBeInTheDocument();
    expect(
      screen.queryByText(/No current colleague has reached/),
    ).not.toBeInTheDocument();
  });
});
