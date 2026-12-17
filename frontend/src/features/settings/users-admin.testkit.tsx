import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  type RenderResult,
  render as rtlRender,
  screen,
  within,
} from "@testing-library/react";
import type userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { openChoiceDialog } from "../../testing/choicedialog.testkit";
import { SEEDED_ASSIGNABLE_ROLES } from "../../testing/roles.testkit";

// The roster fixture, the routed backend and the row helpers the member card's
// suites share: users-admin.test.tsx for the roster and its verbs,
// users-admin.roles.test.tsx for the role picker.

export function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

// `roles` rides the roster only for an admin caller, which this card always is.
// Nora holds none — an unassigned seat is reachable and has no current role to
// show. `allowed_actions` is what the server offers an admin on each member;
// Ada is not the caller's only fellow admin, so she can be demoted and switched
// off, and the agent seat takes no role and signs in with no password.
//
// Typed as the contract's members, so `allowed_actions` stays the enum.
type Member = components["schemas"]["User"];
export const ROSTER: {
  data: Omit<Member, "timezone">[];
  page: { next_cursor: null; has_more: boolean };
} = {
  data: [
    {
      id: "u-active",
      email: "ada@acme.test",
      display_name: "Ada Active",
      status: "active",
      is_agent: false,
      roles: ["admin"],
      assignable: true,
      can_own_records: true,
      allowed_actions: [
        "change_role",
        "issue_password_link",
        "deactivate",
        "hand_over",
      ],
      team_ids: ["t-dach", "t-nordics"],
      last_active_at: "2026-10-08T09:00:00Z",
      created_at: "2026-01-15T10:00:00Z",
    },
    {
      id: "u-off",
      email: "otto@acme.test",
      display_name: "Otto Off",
      status: "deactivated",
      is_agent: false,
      roles: ["read_only"],
      assignable: false,
      can_own_records: false,
      allowed_actions: ["change_role", "reactivate", "hand_over"],
    },
    // An invitation nobody has redeemed: it holds a licensed seat and appears
    // in the roster, but signs in nowhere until the link is used.
    {
      id: "u-invited",
      email: "ivy@acme.test",
      display_name: "Ivy Invited",
      status: "invited",
      is_agent: false,
      roles: ["rep"],
      assignable: false,
      can_own_records: false,
      allowed_actions: ["change_role", "issue_password_link", "deactivate"],
    },
    {
      id: "u-none",
      email: "nora@acme.test",
      display_name: "Nora None",
      status: "active",
      is_agent: false,
      roles: [],
      assignable: true,
      can_own_records: true,
      // The one member holding a confirmed second factor.
      allowed_actions: [
        "change_role",
        "issue_password_link",
        "remove_mfa",
        "deactivate",
      ],
    },
    // An agent identity. Bootstrap no longer seeds one, so a fresh installation
    // shows a contacts-only roster — but the roster still LISTS such a row where
    // one exists (an installation that has not run the retirement migration, or
    // a resident runner later), and this screen's agent-specific branches are
    // what that row renders. The fixture keeps it so those branches stay tested.
    {
      id: "u-agent",
      email: "agent@acme.gradion.local",
      display_name: "Margince Agent",
      status: "active",
      is_agent: true,
      roles: [],
      allowed_actions: ["deactivate"],
    },
  ],
  page: { next_cursor: null, has_more: false },
};

// What every member owns in this fixture, and the empty count a finished
// handover leaves.
export const HANDOVER_OWNED = {
  list: 0,
  sdr_handoff: 3,
  record_assignment: 2,
  mail_draft: 0,
  held_mail: 0,
  lead: 4,
  contact: 0,
  company: 0,
  deal: 16,
  project: 0,
  task: 0,
  webhook: 2,
};
const NOTHING_OWNED = {
  list: 0,
  sdr_handoff: 0,
  record_assignment: 0,
  mail_draft: 0,
  held_mail: 0,
  lead: 0,
  contact: 0,
  company: 0,
  deal: 0,
  project: 0,
  task: 0,
  webhook: 0,
};

export const TEAMS = [
  { id: "t-dach", name: "DACH Sales" },
  { id: "t-nordics", name: "Nordics" },
];

// The resting value that opens the role dialog. Narrowed by instance, so a
// control that stopped being a button fails by name.
export function roleSelect(row: HTMLElement, name: string) {
  const control = roleControl(row, name);
  if (!(control instanceof HTMLButtonElement)) {
    throw new Error(`the role control for ${name} is not a button`);
  }
  return control;
}

// Null where the reader may not change this member's role: the value is words.
export function roleControl(row: HTMLElement, name: string) {
  return within(row).queryByRole("button", { name: roleOf(name) });
}

const roleOf = (name: string) => new RegExp(`${name}’s role`, "i");

export async function openRoleDialog(
  user: ReturnType<typeof userEvent.setup>,
  row: HTMLElement,
  name: string,
) {
  return openChoiceDialog(user, roleOf(name), roleSelect(row, name));
}

// What the role cell reads, open or at rest: neither its screen-reader text (a
// refusal's reason, the chooser's hidden label) nor a refused save's alert.
export function roleShown(row: HTMLElement): string {
  const cell = row.querySelector(".users-role");
  if (!(cell instanceof HTMLElement)) {
    throw new Error("the row has no role cell");
  }
  const face = cell.cloneNode(true);
  if (!(face instanceof HTMLElement)) {
    throw new Error("the role cell did not clone");
  }
  for (const hidden of face.querySelectorAll(".sr-only, [role='alert']")) {
    hidden.remove();
  }
  return face.textContent ?? "";
}

// A member is one row of the roster table.
export function rowFor(name: string) {
  const row = screen.getByText(name).closest("tr");
  if (!(row instanceof HTMLElement)) {
    throw new Error(`no member row rendered for ${name}`);
  }
  return row;
}

// The row's verbs — the set-password link and the status change — live behind
// its OverflowMenu, and the menu's panel is portalled to the body: a query
// scoped to the row cannot see them, and the children are not even rendered
// until the menu is first opened. So open it and scope to the panel the trigger
// names.
export async function rowMenu(
  user: ReturnType<typeof userEvent.setup>,
  name: string,
) {
  const trigger = within(rowFor(name)).getByRole("button", {
    name: new RegExp(`actions for ${name}`, "i"),
  });
  // The trigger TOGGLES, so a helper that always clicks would shut a menu a
  // previous step left open — and the assertion after it would then be about a
  // panel with `hidden` on it rather than about what the row offers.
  if (trigger.getAttribute("aria-expanded") !== "true") {
    await user.click(trigger);
  }
  const panelId = trigger.getAttribute("aria-controls");
  const panel = panelId === null ? null : document.getElementById(panelId);
  if (!(panel instanceof HTMLElement)) {
    throw new Error(`no actions menu rendered for ${name}`);
  }
  return within(panel);
}

// `roles` defaults to the admin this suite is mostly about; a caller naming
// another role gets the same routed backend, so a non-admin case differs from an
// admin one by the principal alone and not by a second hand-rolled stub.
//
// GRANTS, not the role name. The card asks `user_admin` verb by verb now, and a
// /me carrying a role and no `authorization` describes a principal the API
// cannot produce — every gate would read false and every case would pass by
// construction. The admin default holds all four verbs because the seeded admin
// role does; a case wanting less passes `allow` explicitly.
const ADMIN_USER_ADMIN: Record<string, string[]> = {
  user_admin: ["read", "create", "update", "delete"],
};
type BackendPrincipal = { roles: string[]; allow?: Record<string, string[]> };

// The legal entities the roster's entity column reads: the default alone
// unless a case names more, and who each further entity lists as its members.
export type BackendEntities = Readonly<{
  entities: readonly {
    id: string;
    is_default: boolean;
    display_name: string;
  }[];
  members: Readonly<Record<string, readonly string[]>>;
}>;
const DEFAULT_ENTITY_ONLY: BackendEntities = {
  entities: [{ id: "le-default", is_default: true, display_name: "Acme" }],
  members: {},
};

/** The signed-in admin a caller gets when it names no principal. */
const ADMIN_PRINCIPAL: BackendPrincipal = {
  roles: ["admin"],
  allow: ADMIN_USER_ADMIN,
};

export function backend(
  calls: { method: string; url: string; body?: unknown }[],
  me: BackendPrincipal = ADMIN_PRINCIPAL,
  legal: BackendEntities = DEFAULT_ENTITY_ONLY,
) {
  const allow = me.allow ?? {};
  // The assignments as the server holds them, so a move shows on the next read.
  const members = new Map(
    Object.entries(legal.members).map(([entityId, users]) => [
      entityId,
      [...users],
    ]),
  );
  const objects: Record<string, Record<string, boolean>> = {};
  for (const [object, verbs] of Object.entries(allow)) {
    objects[object] = {
      read: verbs.includes("read"),
      create: verbs.includes("create"),
      update: verbs.includes("update"),
      delete: verbs.includes("delete"),
    };
  }
  // openapi-fetch calls fetch(request) with a Request object, so read the
  // method + body off it rather than a separate init.
  return vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
    const req =
      input instanceof Request ? input : new Request(String(input), init);
    if (req.url.endsWith("/v1/me")) {
      return jsonResponse({
        user: { email: "admin@acme.test" },
        roles: me.roles,
        teams: [],
        // The seat rides here too: `useCanWrite` folds the ceiling that
        // identity/admission.go enforces ABOVE RBAC, so a snapshot without a
        // seat refuses every write however wide its grants.
        // `row_scope` is REQUIRED on Authorization (crm.yaml), so a stub without
        // it describes a /me the server cannot send.
        authorization: { objects, seat_type: "full", row_scope: "all" },
        // The installation CAN mint set-password links. Without this the card
        // withholds that action from every row, and any assertion that one
        // particular row lacks it passes without the row having anything to do
        // with it.
        admin_password_link: true,
      });
    }
    const read =
      readRoute(req, allow) ?? entityRoute(req, legal.entities, members);
    if (read !== undefined) {
      return read;
    }
    let body: unknown;
    try {
      body = await req.clone().json();
    } catch {
      body = undefined;
    }
    calls.push({ method: req.method, url: req.url, body });
    const assigned = assignMember(req, body, legal.entities, members);
    if (assigned !== undefined) {
      return assigned;
    }
    // The link mint answers its own shape. With admin_password_link on, the
    // invite flow opens the link dialog itself, and a generic user row handed
    // to it renders an expiry from `undefined` — an unhandled error rather
    // than a failed assertion, which fails the run without naming a test.
    if (req.url.includes("/handover")) {
      return jsonResponse({
        moved: HANDOVER_OWNED,
        left: NOTHING_OWNED,
        mail_draft_discarded: 0,
        left_records: [],
        left_records_more: 0,
      });
    }
    if (req.url.includes("/password-link")) {
      return jsonResponse(
        {
          set_password_url: "https://crm.example.test/set-password?t=fixture",
          expires_at: "2026-08-18T09:00:00Z",
        },
        201,
      );
    }
    return jsonResponse({ ...ROSTER.data[0], id: "u-new" }, 201);
  });
}

// The reads the card makes besides /me, answered the way the server would for
// a caller holding `allow`; undefined for a write, which the caller records.
function readRoute(
  req: Request,
  allow: Record<string, string[]>,
): Response | undefined {
  if (req.url.includes("/teams") && req.method === "GET") {
    return jsonResponse({ data: TEAMS, page: { has_more: false } });
  }
  // The access preview is the server's own sentence about the role; this
  // suite is about the invite and the roster, so it answers a neutral rep.
  if (req.url.includes("/users/access-preview")) {
    return jsonResponse({
      role: "rep",
      row_scope: "team",
      objects: {},
      field_masks: [],
      teams: [],
    });
  }
  if (req.url.includes("/handover") && req.method === "GET") {
    return jsonResponse({ owned: HANDOVER_OWNED });
  }
  if (req.url.includes("/users/assignable-roles")) {
    return jsonResponse({ roles: SEEDED_ASSIGNABLE_ROLES });
  }
  if (req.url.includes("/users") && req.method === "GET") {
    // The SAME projection the server makes: `roles` and the deactivated
    // members ride the privileged view, which handlers_roster.go sends only
    // to a caller passing `user_admin:read`. A fixture answering the full
    // roster to everyone describes a response the API cannot produce — and
    // a case asserting a rep sees "Read-only" would then be leaning on data
    // the rep would never have received.
    //
    // The allowed actions follow the caller's verbs: a role change and a link
    // take `update`, switching a seat off or on takes `delete`.
    const verbs = allow.user_admin ?? [];
    if (verbs.includes("read")) {
      return jsonResponse({
        ...ROSTER,
        data: ROSTER.data.map((u) => ({
          ...u,
          allowed_actions: (u.allowed_actions ?? []).filter((action) =>
            verbs.includes(
              action === "deactivate" || action === "reactivate"
                ? "delete"
                : "update",
            ),
          ),
        })),
      });
    }
    return jsonResponse({
      ...ROSTER,
      data: ROSTER.data
        .filter((u) => u.status !== "deactivated")
        .map(
          ({
            roles: _withheld,
            allowed_actions: _computed,
            team_ids: _teams,
            last_active_at: _activity,
            ...rest
          }) => rest,
        ),
    });
  }
  return undefined;
}

const MEMBERS_PATH = /\/legal-entities\/([^/]+)\/members$/;

// A PUT moves the user out of every list, and into the chosen one unless it is
// the default. The default's members are the users no list names.
function assignMember(
  req: Request,
  body: unknown,
  entities: BackendEntities["entities"],
  members: Map<string, string[]>,
): Response | undefined {
  const path = MEMBERS_PATH.exec(new URL(req.url).pathname);
  if (req.method !== "PUT" || !path) return undefined;
  const userId =
    typeof body === "object" && body !== null
      ? Reflect.get(body, "user_id")
      : undefined;
  if (typeof userId !== "string") return jsonResponse({}, 422);
  for (const [entityId, users] of members) {
    members.set(
      entityId,
      users.filter((user) => user !== userId),
    );
  }
  const entityId = path[1] ?? "";
  const chosen = entities.find((entity) => entity.id === entityId);
  if (chosen && !chosen.is_default) {
    members.set(entityId, [...(members.get(entityId) ?? []), userId]);
  }
  return new Response(null, { status: 204 });
}

function entityRoute(
  req: Request,
  entities: BackendEntities["entities"],
  members: ReadonlyMap<string, readonly string[]>,
): Response | undefined {
  if (req.method !== "GET") return undefined;
  const listed = MEMBERS_PATH.exec(new URL(req.url).pathname);
  if (listed) {
    const entityId = listed[1] ?? "";
    return jsonResponse({
      data: (members.get(entityId) ?? []).map((userId) => ({
        user_id: userId,
        legal_entity_id: entityId,
        assigned_at: "2026-10-01T08:00:00Z",
      })),
    });
  }
  if (new URL(req.url).pathname.endsWith("/legal-entities")) {
    return jsonResponse({
      data: entities.map((entity) => ({
        address: {},
        member_count: 0,
        version: 1,
        created_at: "2026-10-01T08:00:00Z",
        updated_at: "2026-10-01T08:00:00Z",
        ...entity,
      })),
    });
  }
  return undefined;
}

export const render = (ui: ReactNode): RenderResult => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
};
