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

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type Write = Readonly<{ call: string; version: string | null }>;

/** A server holding one agreement, whose first `failUploads` uploads fail. */
function serve({ failUploads = 0 }: Readonly<{ failUploads?: number }> = {}) {
  const writes: Write[] = [];
  const server = { row: OPENED, failUploads, writes };
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request =
        input instanceof Request
          ? input
          : new Request(new URL(String(input), "https://test.local"), init);
      const path = new URL(request.url).pathname.replace(/^\/v1/, "");
      if (request.method === "GET") {
        return Response.json({ data: [], base_currency: "EUR" });
      }
      const version = request.headers.get("if-match");
      writes.push({ call: `${request.method} ${path}`, version });
      if (path === "/attachments") {
        server.failUploads -= 1;
        return server.failUploads >= 0
          ? Response.json(
              { title: "Upload failed", status: 500 },
              { status: 500 },
            )
          : Response.json({ id: "a-1" }, { status: 201 });
      }
      if (
        request.method === "PATCH" &&
        version !== String(server.row.version)
      ) {
        return Response.json(
          { title: "Conflict", status: 409, code: "version_skew" },
          { status: 409 },
        );
      }
      const body: Partial<Contract> = await request.json();
      server.row = {
        ...server.row,
        ...body,
        version: (server.row.version ?? 0) + 1,
      };
      return Response.json(server.row);
    }),
  );
  return server;
}

function form(client: QueryClient, props: { contract?: Contract }) {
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

function pickFile() {
  const input = document.querySelector<HTMLInputElement>('input[type="file"]');
  if (!input) throw new Error("the form draws no file input");
  return userEvent.upload(
    input,
    new File(["%PDF"], "signed.pdf", { type: "application/pdf" }),
  );
}

it("sends the version the form opened on", async () => {
  const server = serve();
  const client = newClient();
  const { rerender } = render(form(client, { contract: OPENED }));
  await screen.findByLabelText(/^Title/);

  rerender(form(client, { contract: { ...OPENED, version: 4 } }));
  await userEvent.click(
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
  await pickFile();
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
  await pickFile();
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
  server.row = { ...OPENED, title: "Renamed by a colleague", version: 4 };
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
