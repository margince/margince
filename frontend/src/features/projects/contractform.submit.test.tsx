// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { ContractForm } from "./contractform";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

function stubApi(
  answer: () => Response | Promise<Response> = () =>
    Response.json({ id: "c-1" }, { status: 201 }),
) {
  const writes: Request[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
      const request =
        input instanceof Request ? input : new Request(String(input), init);
      if (request.method === "POST") {
        writes.push(request);
        return answer();
      }
      if (new URL(request.url).pathname.endsWith("/installation/settings")) {
        return Response.json({ base_currency: "EUR" });
      }
      return Response.json({ data: [] });
    }),
  );
  return writes;
}

function show() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <ContractForm companyId="o-1" open onClose={() => {}} />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

// A browser's Enter submits a field's form through its default button, which
// here sits in the pinned foot and joins the form by its `form` attribute.
async function fieldsForm() {
  const title = await screen.findByLabelText(/^Title/);
  const save = screen.getByRole("button", {
    name: englishCopy["contracts.form.save"],
  });
  const form = (title as HTMLInputElement).form;
  expect(form).not.toBeNull();
  expect((save as HTMLButtonElement).form).toBe(form);
  expect(save).toHaveAttribute("type", "submit");
  return { title, form: form as HTMLFormElement };
}

it("records the agreement when the reader submits from a field", async () => {
  const writes = stubApi();
  show();
  const user = userEvent.setup();
  const { title, form } = await fieldsForm();
  await user.type(title, "MSA");
  fireEvent.submit(form);

  await waitFor(() => expect(writes).toHaveLength(1));
  expect(await writes[0]?.json()).toMatchObject({ title: "MSA" });
});

it("sends nothing on a submit while the form refuses its own draft", async () => {
  const writes = stubApi();
  show();
  const user = userEvent.setup();
  const { title, form } = await fieldsForm();
  fireEvent.submit(form);
  await user.type(title, "M");
  fireEvent.submit(form);

  await waitFor(() => expect(writes).toHaveLength(1));
  expect(await writes[0]?.json()).toMatchObject({ title: "M" });
});

// A browser's Enter reaches the form as a click on that default button, so the
// button's own busy swallow is what keeps a second Enter from writing twice.
it("sends one write while the first is still out", async () => {
  const writes = stubApi(() => new Promise<Response>(() => {}));
  show();
  const user = userEvent.setup();
  const { title, form } = await fieldsForm();
  await user.type(title, "MSA");
  fireEvent.submit(form);
  const save = screen.getByRole("button", {
    name: englishCopy["contracts.form.save"],
  });
  await waitFor(() => expect(save).toHaveAttribute("aria-busy", "true"));

  await user.click(save);
  await user.click(save);

  expect(writes).toHaveLength(1);
});

it("brings a repeated identical refusal back into view", async () => {
  const scroll = vi
    .spyOn(HTMLElement.prototype, "scrollIntoView")
    .mockImplementation(() => {});
  stubApi(() =>
    Response.json(
      { title: "Conflict", status: 409, detail: "Already recorded." },
      { status: 409 },
    ),
  );
  show();
  const user = userEvent.setup();
  const { title } = await fieldsForm();
  await user.type(title, "MSA");
  const save = screen.getByRole("button", {
    name: englishCopy["contracts.form.save"],
  });

  await user.click(save);
  const refusal = await screen.findByRole("alert");
  expect(refusal).toHaveTextContent(englishCopy["contracts.form.notSaved"]);
  expect(refusal).toHaveTextContent("Already recorded.");
  await user.click(save);
  await waitFor(() => expect(scroll).toHaveBeenCalledTimes(2));
  expect(screen.getByRole("alert")).toHaveTextContent("Already recorded.");
});

// Enter submits while focus is still in the value box, before any blur. The
// box's custom validity is what stops the save past a refused amount.
it("sends nothing on Enter while the value text is refused", async () => {
  const writes = stubApi();
  show();
  const user = userEvent.setup();
  const { title, form } = await fieldsForm();
  await user.type(title, "MSA");
  await user.type(screen.getByRole("textbox", { name: /^Value/ }), "1,500");
  fireEvent.submit(form);

  expect(
    await screen.findByText("Enter the amount as 1500 or 1500.00."),
  ).toBeTruthy();
  expect(writes).toHaveLength(0);
});
