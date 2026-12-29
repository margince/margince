/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  QueryClient,
  QueryClientProvider,
  useQuery,
} from "@tanstack/react-query";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ReactNode, useState } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import {
  ContractCancelModal,
  ContractRenewModal,
  ContractStatusModal,
  isTerminalContractStatus,
} from "./contractlifecycle";

// margince#3286: the backend chain (Store.Renew, POST /contracts/{id}/renewal)
// was correct and tested; nothing in the app could reach it. These prove the
// modal sends the successor's own terms — inheriting nothing but the
// counterparty, which the server derives — and the version it read, so a
// concurrent edit is refused rather than silently overwritten.

type Contract = components["schemas"]["Contract"];

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const PREDECESSOR: Contract = {
  id: "c-1",
  company_id: "o-1",
  title: "Framework agreement 2024",
  source: "manual",
  captured_by: "human:u-1",
  status: "active",
  under_contract: true,
  term_state: "in_force",
  auto_renew: false,
  value_basis: "annualized_12m",
  version: 3,
  created_at: "2024-01-01T00:00:00Z",
  updated_at: "2024-01-01T00:00:00Z",
};

async function pickOnCalendar(
  user: ReturnType<typeof userEvent.setup>,
  label: RegExp,
  day: string,
) {
  const field = screen.getByLabelText(label).parentElement;
  if (!field) throw new Error("expected the date box inside its field");
  await user.click(within(field).getByRole("button", { name: /^Choose date/ }));
  await user.click(await screen.findByRole("button", { name: day }));
}

function show(ui: ReactNode) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  client.setQueryData(["me"], meFixture({ rowScope: "all" }));
  return render(
    <QueryClientProvider client={client}>
      <LocaleProvider>{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

// A predecessor's own company has exactly one deal on record for these
// tests — enough to prove the picker lists it and sends its id, without a
// second candidate to disambiguate against.
const COMPANY_DEAL = { id: "d-1", name: "Renewal — 2025 term" };

function stubRenewalFetch(onRenewal: (request: Request) => Promise<Response>) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request =
        input instanceof Request ? input : new Request(input, init);
      const url = new URL(request.url);
      if (request.method === "GET" && url.pathname === "/v1/deals") {
        return new Response(
          JSON.stringify({ data: [COMPANY_DEAL], page: { has_more: false } }),
          { status: 200, headers: { "Content-Type": "application/json" } },
        );
      }
      if (request.method === "POST" && url.pathname.endsWith("/renewal")) {
        return onRenewal(request);
      }
      return new Response("not found", { status: 404 });
    }),
  );
}

describe("ContractRenewModal", () => {
  // A reader admitted through the DEAL may not be able to open the company
  // (#1983): company_id comes back null and masked_fields names it. They
  // may still renew, so the modal keeps working — but the deal picker is filled
  // by listing that company's deals, and an empty picker would read as "this
  // company has no deals" rather than "you cannot see them".
  it("says why the deal picker is missing when the counterparty is withheld", async () => {
    const listed = vi.fn();
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const request =
          input instanceof Request ? input : new Request(input, init);
        listed(new URL(request.url).pathname);
        return new Response("not found", { status: 404 });
      }),
    );
    show(
      <ContractRenewModal
        contract={{
          ...PREDECESSOR,
          company_id: null,
          masked_fields: ["company_id"],
        }}
        open
        onClose={vi.fn()}
      />,
    );

    expect(
      await screen.findByText(/company, so its deals cannot be listed/),
    ).toBeInTheDocument();
    expect(screen.queryByLabelText(/^Deal/)).not.toBeInTheDocument();
    // And no request went out for a company the reader cannot open.
    expect(listed).not.toHaveBeenCalledWith("/v1/deals");
  });

  it("posts the successor's own title, basis and the predecessor's version as If-Match, with no deal picked", async () => {
    let posted: { body: unknown; ifMatch: string | null; path: string } | null =
      null;
    stubRenewalFetch(async (request) => {
      posted = {
        body: await request.json(),
        ifMatch: request.headers.get("if-match"),
        path: new URL(request.url).pathname,
      };
      return new Response(
        JSON.stringify({ ...PREDECESSOR, id: "c-2", version: 1 }),
        { status: 201, headers: { "Content-Type": "application/json" } },
      );
    });
    const user = userEvent.setup();
    const onClose = vi.fn();
    show(<ContractRenewModal contract={PREDECESSOR} open onClose={onClose} />);

    // Prefilled from the predecessor, both editable.
    const title = await screen.findByLabelText(/^Title/);
    expect(title).toHaveValue("Framework agreement 2024");

    await user.click(screen.getByRole("button", { name: "Renew" }));

    await waitFor(() => expect(posted).not.toBeNull());
    const sent = posted as unknown as {
      body: Record<string, unknown>;
      ifMatch: string | null;
      path: string;
    };
    expect(sent.path).toBe("/v1/contracts/c-1/renewal");
    expect(sent.ifMatch).toBe("3");
    // The FULL body, not two fields of it: RenewContractRequest inherits
    // nothing from the predecessor but the counterparty (which the server
    // derives from the path, not the body) — a regression that leaked
    // value_minor, currency, or an unpicked deal_id would pass a check that
    // only asserted title and value_basis.
    expect(sent.body).toEqual({
      title: "Framework agreement 2024",
      value_basis: "annualized_12m",
      auto_renew: false,
    });
    await waitFor(() => expect(onClose).toHaveBeenCalled());
  });

  it("sends the term's days as typed or picked", async () => {
    let posted: { body: Record<string, unknown> } | null = null;
    stubRenewalFetch(async (request) => {
      posted = { body: await request.json() };
      return new Response(
        JSON.stringify({ ...PREDECESSOR, id: "c-2", version: 1 }),
        { status: 201, headers: { "Content-Type": "application/json" } },
      );
    });
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-01-10T09:00:00Z"));
    const user = userEvent.setup();
    show(<ContractRenewModal contract={PREDECESSOR} open onClose={vi.fn()} />);

    await user.type(await screen.findByLabelText(/^Starts/), "01/01/2026");
    await pickOnCalendar(user, /^Ends/, "Saturday, 31 January 2026");
    await user.click(screen.getByRole("button", { name: "Renew" }));

    await waitFor(() => expect(posted).not.toBeNull());
    expect(
      (posted as unknown as { body: Record<string, unknown> }).body,
    ).toMatchObject({ starts_on: "2026-01-01", ends_on: "2026-01-31" });
  });

  // margince#3286 (re-measured): a renewal made through the API could always
  // name the deal that won it; the screen path could not, so a renewal
  // recorded here left deal_id null even where the API allowed it.
  it("sends the picked deal's id", async () => {
    let posted: { body: Record<string, unknown> } | null = null;
    stubRenewalFetch(async (request) => {
      posted = { body: await request.json() };
      return new Response(
        JSON.stringify({ ...PREDECESSOR, id: "c-2", version: 1 }),
        { status: 201, headers: { "Content-Type": "application/json" } },
      );
    });
    const user = userEvent.setup();
    const onClose = vi.fn();
    show(<ContractRenewModal contract={PREDECESSOR} open onClose={onClose} />);

    await user.click(await screen.findByRole("combobox", { name: "Deal" }));
    await user.click(
      await screen.findByRole("option", { name: COMPANY_DEAL.name }),
    );
    await user.click(screen.getByRole("button", { name: "Renew" }));

    await waitFor(() => expect(posted).not.toBeNull());
    expect(
      (posted as unknown as { body: Record<string, unknown> }).body,
    ).toEqual({
      title: "Framework agreement 2024",
      value_basis: "annualized_12m",
      auto_renew: false,
      deal_id: COMPANY_DEAL.id,
    });
    await waitFor(() => expect(onClose).toHaveBeenCalled());
  });

  it("shows the server's refusal inline rather than closing silently", async () => {
    stubRenewalFetch(
      async () =>
        new Response(
          JSON.stringify({
            code: "validation_error",
            detail: "a term cannot end before it starts",
          }),
          { status: 422, headers: { "Content-Type": "application/json" } },
        ),
    );
    const user = userEvent.setup();
    const onClose = vi.fn();
    show(<ContractRenewModal contract={PREDECESSOR} open onClose={onClose} />);

    await user.click(await screen.findByRole("button", { name: "Renew" }));

    await screen.findByText(/a term cannot end before it starts/);
    expect(
      screen.getByText(englishCopy["contracts.renew.notSaved"]),
    ).toBeInTheDocument();
    expect(onClose).not.toHaveBeenCalled();
  });

  it("refuses a notice period below zero on its field before sending", async () => {
    const renewed = vi.fn(async () => new Response("{}", { status: 201 }));
    stubRenewalFetch(renewed);
    const user = userEvent.setup();
    show(<ContractRenewModal contract={PREDECESSOR} open onClose={vi.fn()} />);

    const notice = await screen.findByLabelText(/^Notice period/);
    await user.type(notice, "-1");
    expect(
      await screen.findByText("Notice period (days) must be at least 0."),
    ).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Renew" }));

    await waitFor(() => expect(notice).toHaveFocus());
    expect(renewed).not.toHaveBeenCalled();
  });

  it("puts the server's refusal of a term on that term, by its label", async () => {
    stubRenewalFetch(
      async () =>
        new Response(
          JSON.stringify({
            code: "validation_error",
            detail: "`payment_term_days` refused",
            details: {
              errors: [
                {
                  field: "payment_term_days",
                  code: "out_of_range",
                  message: "`payment_term_days` refused",
                  params: { max: "365" },
                },
              ],
            },
          }),
          { status: 422, headers: { "Content-Type": "application/json" } },
        ),
    );
    const user = userEvent.setup();
    show(<ContractRenewModal contract={PREDECESSOR} open onClose={vi.fn()} />);

    const terms = await screen.findByLabelText(/^Payment terms/);
    await user.type(terms, "400");
    await user.click(screen.getByRole("button", { name: "Renew" }));

    expect(
      await screen.findByText("Payment terms (days) must be at most 365."),
    ).toBeInTheDocument();
    expect(terms).toHaveAttribute("aria-invalid", "true");
    expect(screen.queryByText(/payment_term_days/)).toBeNull();
  });

  // A browser's Enter submits through the form's default button, which sits in
  // the pinned foot and joins the fields' form by its `form` attribute.
  it("renews from a field's submit, through the Renew button's form", async () => {
    const renewed = vi.fn(
      async () =>
        new Response(JSON.stringify({ ...PREDECESSOR, id: "c-2" }), {
          status: 201,
          headers: { "Content-Type": "application/json" },
        }),
    );
    stubRenewalFetch(renewed);
    show(<ContractRenewModal contract={PREDECESSOR} open onClose={vi.fn()} />);

    const form = ((await screen.findByLabelText(/^Title/)) as HTMLInputElement)
      .form;
    const renew = screen.getByRole("button", { name: "Renew" });
    expect(renew).toHaveAttribute("type", "submit");
    expect((renew as HTMLButtonElement).form).toBe(form);
    fireEvent.submit(form as HTMLFormElement);

    await waitFor(() => expect(renewed).toHaveBeenCalledTimes(1));
  });
});

// A terminal status has no valid transition out of it other than a same-status
// no-op (refuseInvalidTransition, contract_lifecycle.go), so a row in one of
// these offers neither "change status" nor "cancel" — both would be controls
// that can only refuse, same reasoning #3573/#3700 already hold for the plan's
// write controls.
describe("isTerminalContractStatus", () => {
  it("is true for the three statuses a contract cannot leave", () => {
    expect(isTerminalContractStatus("expired")).toBe(true);
    expect(isTerminalContractStatus("cancelled")).toBe(true);
    expect(isTerminalContractStatus("superseded")).toBe(true);
  });

  it("is false for the two a human can still move", () => {
    expect(isTerminalContractStatus("draft")).toBe(false);
    expect(isTerminalContractStatus("active")).toBe(false);
  });
});

describe("ContractStatusModal", () => {
  it("posts the selected status with the row's version as If-Match", async () => {
    let posted: { body: unknown; ifMatch: string | null; path: string } | null =
      null;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const request =
          input instanceof Request ? input : new Request(input, init);
        const url = new URL(request.url);
        if (request.method === "POST" && url.pathname.endsWith("/status")) {
          posted = {
            body: await request.json(),
            ifMatch: request.headers.get("if-match"),
            path: url.pathname,
          };
          return new Response(
            JSON.stringify({ ...PREDECESSOR, status: "expired" }),
            { status: 200, headers: { "Content-Type": "application/json" } },
          );
        }
        return new Response("not found", { status: 404 });
      }),
    );
    const user = userEvent.setup();
    const onClose = vi.fn();
    show(<ContractStatusModal contract={PREDECESSOR} open onClose={onClose} />);

    await user.click(await screen.findByRole("combobox"));
    await user.click(screen.getByRole("option", { name: "Expired" }));
    await user.click(
      screen.getByRole("button", {
        name: englishCopy["contracts.statusChange.submit"],
      }),
    );

    await waitFor(() => expect(posted).not.toBeNull());
    const sent = posted as unknown as {
      body: { status?: string };
      ifMatch: string | null;
      path: string;
    };
    expect(sent.path).toBe("/v1/contracts/c-1/status");
    expect(sent.ifMatch).toBe("3");
    expect(sent.body.status).toBe("expired");
    await waitFor(() => expect(onClose).toHaveBeenCalled());
  });

  it("refuses to submit the status the row already carries", async () => {
    // recordAssignment (patch.go) records a SET regardless of whether the new
    // value equals the old one, so a same-status POST still bumps the row's
    // version and writes an audit row + a from==to contract.status_changed
    // event — a write nobody asked for and a no-op that isn't free.
    let posted = false;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const request =
          input instanceof Request ? input : new Request(input, init);
        const url = new URL(request.url);
        if (request.method === "POST" && url.pathname.endsWith("/status")) {
          posted = true;
        }
        return new Response("not found", { status: 404 });
      }),
    );
    const user = userEvent.setup();
    show(
      <ContractStatusModal contract={PREDECESSOR} open onClose={() => {}} />,
    );

    // The Select opens seeded with the row's own status (active) — untouched.
    await screen.findByRole("combobox");
    await user.click(
      screen.getByRole("button", {
        name: englishCopy["contracts.statusChange.submit"],
      }),
    );

    expect(posted).toBe(false);
  });

  it("warns that a status no change can leave is final once it is picked", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response("not found", { status: 404 })),
    );
    const user = userEvent.setup();
    show(
      <ContractStatusModal contract={PREDECESSOR} open onClose={() => {}} />,
    );
    const final = "Once saved, the status cannot be changed again.";

    await user.click(await screen.findByRole("combobox"));
    await user.click(screen.getByRole("option", { name: "Draft" }));
    expect(screen.queryByText(new RegExp(final))).toBeNull();

    await user.click(screen.getByRole("combobox"));
    await user.click(screen.getByRole("option", { name: "Canceled" }));
    expect(screen.getByText("Canceled is final")).toBeTruthy();
    expect(screen.getByText(new RegExp(final))).toBeTruthy();
  });
});

describe("ContractCancelModal", () => {
  it("posts notice and effective dates with the row's version as If-Match", async () => {
    let posted: { body: unknown; ifMatch: string | null; path: string } | null =
      null;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const request =
          input instanceof Request ? input : new Request(input, init);
        const url = new URL(request.url);
        if (
          request.method === "POST" &&
          url.pathname.endsWith("/cancellation")
        ) {
          posted = {
            body: await request.json(),
            ifMatch: request.headers.get("if-match"),
            path: url.pathname,
          };
          return new Response(JSON.stringify(PREDECESSOR), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          });
        }
        return new Response("not found", { status: 404 });
      }),
    );
    vi.useFakeTimers({ toFake: ["Date"] });
    vi.setSystemTime(new Date("2026-09-10T09:00:00Z"));
    const user = userEvent.setup();
    const onClose = vi.fn();
    show(<ContractCancelModal contract={PREDECESSOR} open onClose={onClose} />);

    await user.type(
      await screen.findByLabelText(/^Notice given/),
      "01/06/2026",
    );
    await pickOnCalendar(user, /^Takes effect/, "Tuesday, 1 September 2026");
    await user.click(
      screen.getByRole("button", {
        name: englishCopy["contracts.cancel.submit"],
      }),
    );

    await waitFor(() => expect(posted).not.toBeNull());
    const sent = posted as unknown as {
      body: {
        cancellation_notice_on?: string;
        cancellation_effective_on?: string;
      };
      ifMatch: string | null;
      path: string;
    };
    expect(sent.path).toBe("/v1/contracts/c-1/cancellation");
    expect(sent.ifMatch).toBe("3");
    expect(sent.body.cancellation_notice_on).toBe("2026-06-01");
    expect(sent.body.cancellation_effective_on).toBe("2026-09-01");
    await waitFor(() => expect(onClose).toHaveBeenCalled());
  });

  it("refuses an effective date after the term already ends", async () => {
    // contract_cancellation_within_term (contractCheckError,
    // contract_lifecycle.go): "a cancellation cannot take effect after the
    // term already ends." Held client-side too, so the control does not
    // enable a submit the server is certain to refuse.
    let posted = false;
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => {
        posted = true;
        return new Response("not found", { status: 404 });
      }),
    );
    const user = userEvent.setup();
    const dated = { ...PREDECESSOR, ends_on: "2026-08-01" };
    show(<ContractCancelModal contract={dated} open onClose={() => {}} />);

    await user.type(
      await screen.findByLabelText(/^Notice given/),
      "01/06/2026",
    );
    await user.type(screen.getByLabelText(/^Takes effect/), "01/09/2026");
    await user.click(
      screen.getByRole("button", {
        name: englishCopy["contracts.cancel.submit"],
      }),
    );

    expect(posted).toBe(false);
  });

  // CodeRabbit (PR #4002): the reseed effect keyed on [open, contract] — the
  // OBJECT reference. react-query hands back a new object on every refetch of
  // the same row even when nothing the reader can see changed, so a
  // background companyContracts refetch while this modal is open (another tab
  // editing the same contract, a window-focus refetch) replaced `contract`
  // and re-ran the effect, discarding whatever the reader had already typed.
  // Keying on contract.id instead means a REFETCH of the same row leaves the
  // draft alone; only a genuinely different row (or a fresh open) reseeds it.
  it("keeps what the reader typed across a background refetch of the same row", async () => {
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    client.setQueryData(["me"], meFixture({ rowScope: "all" }));
    const { rerender } = render(
      <QueryClientProvider client={client}>
        <LocaleProvider>
          <ContractCancelModal contract={PREDECESSOR} open onClose={() => {}} />
        </LocaleProvider>
      </QueryClientProvider>,
    );
    const user = userEvent.setup();
    await user.type(
      await screen.findByLabelText(/^Notice given/),
      "01/06/2026",
    );

    // The SAME row, refetched: a new object, same id, a version bump — the
    // exact shape a background companyContracts refetch hands back.
    const refetched: Contract = { ...PREDECESSOR, version: 4 };
    rerender(
      <QueryClientProvider client={client}>
        <LocaleProvider>
          <ContractCancelModal contract={refetched} open onClose={() => {}} />
        </LocaleProvider>
      </QueryClientProvider>,
    );

    expect(screen.getByLabelText(/^Notice given/)).toHaveValue("01/06/2026");
  });
});

describe("a contract dialog left open across a colleague's edit", () => {
  const OPENED: Contract = {
    ...PREDECESSOR,
    cancellation_notice_on: "2026-06-01",
    cancellation_effective_on: "2026-09-01",
  };

  it.each([
    { name: "renewal", Dialog: ContractRenewModal, submit: "Renew" },
    {
      name: "status",
      Dialog: ContractStatusModal,
      submit: englishCopy["contracts.statusChange.submit"],
    },
    {
      name: "cancellation",
      Dialog: ContractCancelModal,
      submit: englishCopy["contracts.cancel.submit"],
    },
  ])("sends the version the $name opened on", async ({ Dialog, submit }) => {
    const versions: (string | null)[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const request =
          input instanceof Request ? input : new Request(input, init);
        if (request.method === "POST") {
          versions.push(request.headers.get("if-match"));
        }
        return new Response("not found", { status: 404 });
      }),
    );
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    client.setQueryData(["me"], meFixture({ rowScope: "all" }));
    const view = (contract: Contract) => (
      <QueryClientProvider client={client}>
        <LocaleProvider>
          <Dialog contract={contract} open onClose={() => {}} />
        </LocaleProvider>
      </QueryClientProvider>
    );
    const { rerender } = render(view(OPENED));
    const user = userEvent.setup();
    if (Dialog === ContractStatusModal) {
      await user.click(await screen.findByRole("combobox"));
      await user.click(screen.getByRole("option", { name: "Expired" }));
    }

    rerender(view({ ...OPENED, version: 4 }));
    await user.click(await screen.findByRole("button", { name: submit }));

    await waitFor(() => expect(versions).toEqual(["3"]));
  });

  it("reopens on the row as it now stands after a refusal, with no old refusal", async () => {
    let row: Contract = OPENED;
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const request =
          input instanceof Request ? input : new Request(input, init);
        if (request.method === "POST") {
          return Response.json(
            { title: "Conflict", status: 409, code: "version_skew" },
            { status: 409 },
          );
        }
        return Response.json({ data: [] });
      }),
    );
    function Row() {
      const [open, setOpen] = useState(false);
      const listed = useQuery({
        queryKey: ["companyContracts", "o-1"],
        queryFn: () => row,
      });
      return (
        <>
          <button type="button" onClick={() => setOpen(true)}>
            Open
          </button>
          {listed.data && (
            <ContractCancelModal
              contract={listed.data}
              open={open}
              onClose={() => setOpen(false)}
            />
          )}
        </>
      );
    }
    show(<Row />);
    const user = userEvent.setup();
    await user.click(await screen.findByRole("button", { name: "Open" }));
    const notice = await screen.findByLabelText(
      new RegExp(`^${englishCopy["contracts.cancel.noticeOn"]}`),
    );
    await user.clear(notice);
    await user.type(notice, "02/06/2026");
    row = { ...OPENED, cancellation_notice_on: "2026-07-01", version: 4 };

    await user.click(
      screen.getByRole("button", {
        name: englishCopy["contracts.cancel.submit"],
      }),
    );
    expect(
      await screen.findByText(englishCopy["common.versionSkew"]),
    ).toBeInTheDocument();
    expect(notice).toHaveValue("02/06/2026");

    await user.keyboard("{Escape}");
    await user.click(screen.getByRole("button", { name: "Open" }));

    await waitFor(() =>
      expect(
        screen.getByLabelText(
          new RegExp(`^${englishCopy["contracts.cancel.noticeOn"]}`),
        ),
      ).toHaveValue("01/07/2026"),
    );
    expect(
      screen.queryByText(englishCopy["common.versionSkew"]),
    ).not.toBeInTheDocument();
  });

  it("leaves a new opening open when the save of an earlier one lands", async () => {
    const held: (() => void)[] = [];
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const request =
          input instanceof Request ? input : new Request(input, init);
        if (request.method === "POST") {
          await new Promise<void>((resolve) => held.push(resolve));
        }
        return Response.json(OPENED);
      }),
    );
    const client = new QueryClient();
    const onClose = vi.fn();
    const view = (open: boolean) => (
      <QueryClientProvider client={client}>
        <LocaleProvider>
          <ContractCancelModal
            contract={OPENED}
            open={open}
            onClose={onClose}
          />
        </LocaleProvider>
      </QueryClientProvider>
    );
    const { rerender } = render(view(true));
    const user = userEvent.setup();
    await user.click(
      screen.getByRole("button", {
        name: englishCopy["contracts.cancel.submit"],
      }),
    );
    await waitFor(() => expect(held).toHaveLength(1));
    await user.keyboard("{Escape}");
    expect(onClose).toHaveBeenCalledTimes(1);
    rerender(view(false));
    rerender(view(true));

    held[0]?.();
    await waitFor(() =>
      expect(client.getMutationCache().getAll()[0]?.state.status).toBe(
        "success",
      ),
    );

    expect(onClose).toHaveBeenCalledTimes(1);
  });
});
