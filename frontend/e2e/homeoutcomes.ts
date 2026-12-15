import type { Page } from "@playwright/test";
import type { HomeDealRow, HomeDeals } from "../src/lib/homedeals";
import { leadRow } from "../src/testing/home.fixtures";
import { homeLeadRecord, homeWalkDeals } from "./mockapi/home";
import { mockApi } from "./seed";

/**
 * A Home whose queue is six deals, each with a call as its action.
 * It also answers `POST /home/call-outcomes` and takes the deal off the day
 * the way the server does.
 * The Home walk's own fixture has two deals with a call.
 * That is too few to finish five items one after the other.
 */
const [first] = homeWalkDeals.deals;

const buyers = [
  ["Nordwind pilot", "Nordwind Logistik", "Mira Vogel"],
  ["Kessler lenses", "Kessler Optik", "Paul Kessler"],
  ["Peltier audit", "Peltier", "Felix Peltier"],
  ["Ostra rollout", "Ostra GmbH", "Nora Ostra"],
  ["Lindt retrofit", "Lindt Werke", "Jan Lindt"],
  ["Bergmann tooling", "Bergmann", "Eva Bergmann"],
] as const;

export const callDeals: HomeDealRow[] = buyers.map(
  ([name, company, buyer], at) => ({
    ...first,
    id: `00000000-0000-4000-8000-00000000000${at + 1}`,
    name,
    company: { id: `c-${at}`, name: company },
    rank: at + 1,
    state: "act_now",
    due: undefined,
    contact: {
      ...first.contact,
      id: `p-${at}`,
      name: buyer,
      has_phone: true,
      phone: "+49 30 1234567",
    } as HomeDealRow["contact"],
    action: { kind: "call", label: { verb: "Call", object: buyer } },
    new_since_brief: false,
  }),
);

/** `count` call deals, the names tell apart only at their end. */
export function manyDeals(
  count: number,
  stem = "Verlängerung Rahmenvertrag",
): HomeDealRow[] {
  return Array.from({ length: count }, (_, at) => ({
    ...first,
    id: `00000000-0000-4000-8000-${String(at + 1).padStart(12, "0")}`,
    name: `${stem} Nordwind Logistik Süddeutschland Werk ${at + 1}`,
    company: {
      id: `c-${at}`,
      name: `Nordwind Logistik Süddeutschland GmbH ${at + 1}`,
    },
    rank: at + 1,
    state: "act_now",
    due: undefined,
    contact: {
      ...first.contact,
      id: `p-${at}`,
      name: `Kontakt ${at + 1}`,
      phone: "+49 30 1234567",
    } as HomeDealRow["contact"],
    action: {
      kind: "call",
      label: { verb: "Call", object: `Kontakt ${at + 1}` },
    },
    new_since_brief: false,
  }));
}

/** A task. One filed on a deal is not Other work: only its deal's action reaches it. */
export type TaskFixture = Readonly<{
  id: string;
  title: string;
  onDeal?: true;
}>;

const taskRow = ({ id, title }: TaskFixture) => ({
  id,
  source: "task",
  category: "tasks",
  level: 3,
  consequence: "task_slips",
  title,
  due_at: "2026-12-11T15:00:00Z",
  due_has_time: true,
  due_group: "today",
  because: [{ kind: "due_today" }],
  actions: ["complete"],
  dispositions: ["snooze", "not_mine"],
  occurred_precision: "instant",
});

export type OutcomeFake = {
  recorded: string[];
  undone: string[];
  /** The `is_done` values sent to PATCH /activities/{id}, in order. */
  taskWrites: boolean[];
};

/** Opens the product's Home on the six call deals. Returns what the fake was asked. */
export async function mockCallHome(
  page: Page,
  options: {
    deals?: HomeDealRow[];
    leads?: HomeDeals["leads"]["rows"];
    tasks?: readonly TaskFixture[];
  } = {},
): Promise<OutcomeFake> {
  await mockApi(page, { homeWalk: true });
  const all = options.deals ?? callDeals;
  const open = [...all];
  const calls = new Map<string, string>();
  const seen: OutcomeFake = { recorded: [], undone: [], taskWrites: [] };
  const taskDone = new Set<string>();
  const tasks = options.tasks ?? [];
  const body = (): HomeDeals => ({
    ...homeWalkDeals,
    deals: open,
    other_work: tasks
      .filter((task) => !task.onDeal && !taskDone.has(task.id))
      .map(taskRow) as unknown as HomeDeals["other_work"],
    leads: { rows: options.leads ?? [] },
    counts: {
      ...homeWalkDeals.counts,
      deals_need_you: open.length,
      suggested: 0,
      system_issues: 0,
      leads_need_you: options.leads?.length ?? 0,
      work_through:
        open.length +
        (options.leads?.length ?? 0) +
        tasks.filter((task) => !task.onDeal && !taskDone.has(task.id)).length,
      other_things: tasks.filter(
        (task) => !task.onDeal && !taskDone.has(task.id),
      ).length,
    },
  });
  await page.route(/\/v1\/activities\/[^/]+$/, async (route) => {
    const id = route.request().url().split("/").pop() ?? "";
    const task = tasks.find((row) => row.id === id);
    if (!task) return route.fallback();
    if (route.request().method() === "PATCH") {
      const done = route.request().postDataJSON().is_done;
      seen.taskWrites.push(done);
      if (done) taskDone.add(id);
      else taskDone.delete(id);
    }
    return route.fulfill({
      json: {
        id,
        kind: "task",
        subject: task.title,
        occurred_at: "2026-12-11T08:00:00Z",
        due_at: "2026-12-11T15:00:00Z",
        due_has_time: true,
        is_done: taskDone.has(id),
        version: 1 + seen.taskWrites.length,
        links: [],
        writable: true,
        source: "manual",
        captured_by: "user",
        created_at: "2026-12-11T08:00:00Z",
        updated_at: "2026-12-11T08:00:00Z",
        workspace_id: "w",
      },
    });
  });
  await page.route(/\/v1\/leads\/([^/?]+)$/, (route) => {
    const id = route.request().url().split("/").pop();
    const lead = options.leads?.find((row) => row.id === id);
    if (!lead || route.request().method() !== "GET") return route.fallback();
    return route.fulfill({ json: homeLeadRecord(lead) });
  });
  await page.route(/\/v1\/onboarding\/state/, (route) =>
    route.fulfill({ json: { step: "complete" } }),
  );
  await page.route(/\/v1\/home\/deals(\?.*)?$/, (route) =>
    route.fulfill({ json: body() }),
  );
  await page.route(/\/v1\/home\/call-outcomes\/undo$/, async (route) => {
    const { call_id: callId } = route.request().postDataJSON();
    seen.undone.push(callId);
    const id = calls.get(callId) ?? "";
    const back = all.find((row) => row.id === id);
    if (back && !open.includes(back)) {
      open.push(back);
      open.sort((a, b) => a.rank - b.rank);
    }
    await route.fulfill({
      json: {
        status: "undone",
        item: { kind: "deal", id },
        deal: back,
        attempts: 0,
        propose_email: false,
        window_cannot_be_met: false,
      },
    });
  });
  await page.route(/\/v1\/home\/call-outcomes$/, async (route) => {
    const entry = route.request().postDataJSON();
    const at = open.findIndex((row) => row.id === entry.item.id);
    if (at >= 0) open.splice(at, 1);
    seen.recorded.push(entry.item.id);
    const callId = `00000000-0000-4000-9000-00000000000${seen.recorded.length}`;
    calls.set(callId, entry.item.id);
    await route.fulfill({
      json: {
        status: "recorded",
        item: entry.item,
        attempts: 1,
        propose_email: false,
        window_cannot_be_met: false,
        receipt: {
          call_id: callId,
          item: entry.item,
          outcome: entry.outcome,
        },
      },
    });
  });
  return seen;
}

/** Three lead rows, one in each band of the score mark. */
export const scoredLeads = [
  leadRow("l-hot", {
    name: "Hanna Hot",
    company: "Hotwerk",
    score: 90,
    rank: 1,
    action: { kind: "call" },
    channels: { email: false, call: true, phone: "+49 30 7654321" },
    reply: { state: "within_target", sla_deadline_at: "2026-12-11T14:00:00Z" },
  }),
  leadRow("l-warm", {
    name: "Willi Warm",
    company: "Warmbau",
    score: 65,
    rank: 2,
    reply: { state: "within_target", sla_deadline_at: "2026-12-11T14:00:00Z" },
  }),
  leadRow("l-cool", {
    name: "Carla Cool",
    company: "Coolfab",
    score: 45,
    rank: 3,
    reply: { state: "within_target", sla_deadline_at: "2026-12-11T14:00:00Z" },
  }),
];
