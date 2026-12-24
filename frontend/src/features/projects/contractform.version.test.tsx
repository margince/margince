// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { ContractForm } from "./contractform";

// Which version of an agreement the form's save answers for.

type Contract = components["schemas"]["Contract"];

const OPENED: Contract = {
  id: "c-1",
  company_id: "o-1",
  title: "MSA 2026",
  status: "active",
  under_contract: true,
  term_state: "in_force",
  auto_renew: false,
  value_basis: "total",
  version: 3,
  source: "manual",
  captured_by: "human:u-1",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

const HEADCOUNT: components["schemas"]["CustomField"] = {
  id: "cf-headcount",
  object: "contract",
  label: "Headcount",
  slug: "headcount",
  type: "number",
  status: "active",
  column_name: "cf_headcount",
  show_in_create: true,
  reportable: false,
  created_by: "human:u-1",
  created_at: "2026-01-01T00:00:00Z",
  updated_at: "2026-01-01T00:00:00Z",
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type Write = Readonly<{ call: string; version: string | null }>;

/** A server holding agreements by id, whose first `failUploads` uploads fail. */
function serve({
  failUploads = 0,
  catalog = [],
}: Readonly<{
  failUploads?: number;
  catalog?: components["schemas"]["CustomField"][];
}> = {}) {
  const server = {
    rows: new Map([["c-1", OPENED]]),
    failUploads,
    writes: [] as Write[],
    bodies: [] as Partial<Contract>[],
    // Set, a create waits for it before it answers.
    hold: undefined as Promise<void> | undefined,
  };
  let created = 0;
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request =
        input instanceof Request
          ? input
          : new Request(new URL(String(input), "https://test.local"), init);
      const path = new URL(request.url).pathname.replace(/^\/v1/, "");
      if (request.method === "GET") {
        return path === "/custom-fields"
          ? Response.json({ data: catalog, page: { has_more: false } })
          : Response.json({ data: [], base_currency: "EUR" });
      }
      const version = request.headers.get("if-match");
      server.writes.push({ call: `${request.method} ${path}`, version });
      if (path === "/attachments") {
        server.failUploads -= 1;
        return server.failUploads >= 0
          ? Response.json(
              { title: "Upload failed", status: 500 },
              { status: 500 },
            )
          : Response.json({ id: "a-1" }, { status: 201 });
      }
      const body: Partial<Contract> = await request.json();
      server.bodies.push(body);
      if (request.method === "POST") {
        created += 1;
        const row = { ...OPENED, ...body, id: `c-${created}`, version: 1 };
        await server.hold;
        server.rows.set(row.id, row);
        return Response.json(row, { status: 201 });
      }
      const row = server.rows.get(path.replace("/contracts/", "")) ?? OPENED;
      if (version !== String(row.version)) {
        return Response.json(
          { title: "Conflict", status: 409, code: "version_skew" },
          { status: 409 },
        );
      }
      const changed = { ...row, ...body, version: (row.version ?? 0) + 1 };
      server.rows.set(row.id, changed);
      return Response.json(changed);
    }),
  );
  return server;
}

function form(
  client: QueryClient,
  props: { contract?: Contract; open?: boolean },
) {
  return (
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ContractForm companyId="o-1" open onClose={onClose} {...props} />
      </LocaleProvider>
    </QueryClientProvider>
  );
}

const onClose = vi.fn();

function newClient() {
  onClose.mockClear();
  return new QueryClient({ defaultOptions: { queries: { retry: false } } });
}

function pickFile(user: ReturnType<typeof userEvent.setup>) {
  const input = document.querySelector<HTMLInputElement>('input[type="file"]');
  if (!input) throw new Error("the form draws no file input");
  return user.upload(
    input,
    new File(["%PDF"], "signed.pdf", { type: "application/pdf" }),
  );
}

it("sends the version the form opened on", async () => {
  const server = serve();
  const client = newClient();
  const { rerender } = render(form(client, { contract: OPENED }));
  const user = userEvent.setup();
  await screen.findByLabelText(/^Title/);

  rerender(form(client, { contract: { ...OPENED, version: 4 } }));
  await user.click(
    screen.getByRole("button", { name: en["contracts.form.saveEdit"] }),
  );

  await waitFor(() =>
    expect(server.writes).toEqual([
      { call: "PATCH /contracts/c-1", version: "3" },
    ]),
  );
});

it("saves again after the agreement landed and its file did not", async () => {
  const server = serve({ failUploads: 1 });
  render(form(newClient(), { contract: OPENED }));
  const user = userEvent.setup();
  await screen.findByLabelText(/^Title/);
  await pickFile(user);
  const save = screen.getByRole("button", {
    name: en["contracts.form.saveEdit"],
  });

  await user.click(save);
  await screen.findByText(en["contracts.form.notSaved"]);
  await user.click(save);

  await waitFor(() => expect(onClose).toHaveBeenCalled());
  expect(server.writes).toEqual([
    { call: "PATCH /contracts/c-1", version: "3" },
    { call: "POST /attachments", version: null },
    { call: "PATCH /contracts/c-1", version: "4" },
    { call: "POST /attachments", version: null },
  ]);
});

it("records one agreement when the file of a new one fails and is sent again", async () => {
  const server = serve({ failUploads: 1 });
  render(form(newClient(), {}));
  const user = userEvent.setup();
  await user.type(await screen.findByLabelText(/^Title/), "MSA");
  await pickFile(user);
  const save = screen.getByRole("button", { name: en["contracts.form.save"] });

  await user.click(save);
  await screen.findByText(en["contracts.form.notSaved"]);
  await user.click(save);

  await waitFor(() => expect(onClose).toHaveBeenCalled());
  expect(server.writes.map((write) => write.call)).toEqual([
    "POST /contracts",
    "POST /attachments",
    "PATCH /contracts/c-1",
    "POST /attachments",
  ]);
});

it("reads the list again on a refusal, and keeps what was typed", async () => {
  const server = serve();
  server.rows.set("c-1", { ...OPENED, title: "Renamed", version: 4 });
  const client = newClient();
  const refreshed = vi.spyOn(client, "invalidateQueries");
  render(form(client, { contract: OPENED }));
  const user = userEvent.setup();
  const title = await screen.findByLabelText(/^Title/);
  await user.type(title, " v2");

  await user.click(
    screen.getByRole("button", { name: en["contracts.form.saveEdit"] }),
  );

  expect(await screen.findByText(en["common.versionSkew"])).toBeTruthy();
  expect(refreshed).toHaveBeenCalledWith({
    queryKey: ["companyContracts", "o-1"],
  });
  expect(title).toHaveProperty("value", "MSA 2026 v2");
  expect(onClose).not.toHaveBeenCalled();
});

it("clears a custom field of a new agreement on the save after its file failed", async () => {
  const server = serve({ failUploads: 1, catalog: [HEADCOUNT] });
  render(form(newClient(), {}));
  const user = userEvent.setup();
  await user.type(await screen.findByLabelText(/^Title/), "MSA");
  const headcount = await screen.findByLabelText("Headcount");
  await user.type(headcount, "7");
  await pickFile(user);
  const save = screen.getByRole("button", { name: en["contracts.form.save"] });
  await user.click(save);
  await screen.findByText(en["contracts.form.notSaved"]);

  await user.clear(headcount);
  await user.click(save);

  await waitFor(() => expect(onClose).toHaveBeenCalled());
  expect(server.bodies).toMatchObject([
    { cf_headcount: "7" },
    { cf_headcount: null },
  ]);
});

it("keeps what this opening wrote when an earlier opening's create lands late", async () => {
  const server = serve({ failUploads: 1 });
  let land = () => {};
  server.hold = new Promise((resolve) => {
    land = resolve;
  });
  const client = newClient();
  const { rerender } = render(form(client, {}));
  const user = userEvent.setup();
  const named = { name: en["contracts.form.save"] };
  await user.type(await screen.findByLabelText(/^Title/), "First");
  await user.click(screen.getByRole("button", named));
  await waitFor(() => expect(server.bodies).toHaveLength(1));
  server.hold = undefined;
  await user.keyboard("{Escape}");
  rerender(form(client, { open: false }));
  rerender(form(client, {}));

  await user.type(await screen.findByLabelText(/^Title/), "Second");
  await pickFile(user);
  await user.click(screen.getByRole("button", named));
  await screen.findByText(en["contracts.form.notSaved"]);
  land();
  await waitFor(() => expect(server.rows.get("c-1")?.title).toBe("First"));
  await waitFor(() =>
    expect(client.getMutationCache().getAll()[0]?.state.status).toBe("success"),
  );
  await user.click(screen.getByRole("button", named));

  await waitFor(() =>
    expect(server.writes.map((write) => write.call)).toEqual([
      "POST /contracts",
      "POST /contracts",
      "POST /attachments",
      "PATCH /contracts/c-2",
      "POST /attachments",
    ]),
  );
});
