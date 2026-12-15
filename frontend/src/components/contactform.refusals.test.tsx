// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent, { type UserEvent } from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { type Locale, LocaleProvider } from "../i18n";
import { de } from "../i18n/de";
import { en as englishCopy } from "../i18n/en";
import { vi as vietnamese } from "../i18n/vi";
import { seedWriter } from "../testing/mefixture";
import { steppedClock } from "../testing/steppedclock";
import { HOLDER_WAIT_MS, NewContactAction } from "./newcontact";

// New contact's refusals, on either path. A refused phone, address or profile
// reads beside its box in the reader's language, never as the server's detail.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function json(body: unknown, status: number) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function refusal(field: string, code: string, message: string) {
  return json(
    {
      code: "validation_error",
      detail: message,
      details: { errors: [{ field, code, message }] },
    },
    422,
  );
}

function duplicate(existingId: string) {
  return json(
    {
      title: "Conflict",
      code: "duplicate_email",
      detail: "email already in use",
      details: { existing_id: existingId },
    },
    409,
  );
}

// Answers every contact write with `answer` and the collided contact's read
// with `existing`.
function stubApi(
  answer: () => Response | Promise<Response>,
  existing?: () => Response,
) {
  const paths: string[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const path = new URL(request.url).pathname.replace(/^\/v1/, "");
      if (request.method === "POST") {
        paths.push(path);
        return answer();
      }
      if (path.startsWith("/contacts/") && existing) return existing();
      return json({ data: [], page: { next_cursor: null } }, 200);
    }),
  );
  return paths;
}

async function open(locale: Locale = "en", user = userEvent.setup()) {
  const client = seedWriter(
    new QueryClient({ defaultOptions: { queries: { retry: false } } }),
  );
  rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial={locale}>
        <NewContactAction />
      </LocaleProvider>
    </QueryClientProvider>,
  );
  await user.click(screen.getByTestId("new-record"));
  const fullName = document.querySelector<HTMLInputElement>(
    "input[autocomplete=name]",
  );
  if (!fullName) throw new Error("New contact has no name input");
  await user.type(fullName, "Probe");
  return user;
}

// Boxes are found by their autofill or input kind, which no locale renames.
function box(kind: "email" | "tel" | "url"): HTMLElement {
  const attribute = kind === "url" ? "inputmode" : "autocomplete";
  const input = document.querySelector<HTMLElement>(
    `input[${attribute}=${kind}]`,
  );
  if (!input) throw new Error(`New contact has no ${kind} box`);
  return input;
}

async function moreDetails(user: UserEvent) {
  await user.click(screen.getByText(englishCopy["create.moreDetails"]));
  await user.type(screen.getByLabelText("First name"), "Probe");
}

const SAVE_LABELS = new Set(
  [englishCopy, de, vietnamese].map((copy) => copy["create.saveContact"]),
);

async function submit(user: UserEvent) {
  await user.click(
    screen.getByRole("button", {
      name: (name) => SAVE_LABELS.has(name),
    }),
  );
}

// The refusal sits inside the block of the field it names.
function blockOf(text: string): Element | null {
  return screen.getByText(text).closest(".field, .field-repeatable");
}

describe("New contact refusals", () => {
  it("says a number without its country prefix beside the Phone box", async () => {
    const paths = stubApi(() =>
      refusal(
        "phone",
        "phone_needs_country_code",
        "the number needs its country prefix (+49…, 0049…)",
      ),
    );
    const user = await open();
    await user.type(box("tel"), "030 1234567");
    await submit(user);

    const sentence =
      "Start the number with its country code, such as +49 or 0049.";
    await waitFor(() =>
      expect(box("tel")).toHaveAccessibleDescription(
        expect.stringContaining(sentence),
      ),
    );
    expect(paths).toEqual(["/contacts/quick-capture"]);
    expect(screen.queryByText(/country prefix/)).toBeNull();
  });

  it("says a malformed number in German", async () => {
    stubApi(() => refusal("phone", "phone_malformed", "not an E.164 number"));
    const user = await open("de");
    await user.type(box("tel"), "abc");
    await submit(user);

    await waitFor(() =>
      expect(screen.getByText(/^Das ist keine Telefonnummer/)).toBeTruthy(),
    );
    expect(screen.queryByText(/E\.164/)).toBeNull();
  });

  it("says a refused address beside the Email box in Vietnamese", async () => {
    const paths = stubApi(() =>
      refusal(
        "email",
        "email_names_no_one",
        "this address belongs to a sending system, not a human; add the contact's own address",
      ),
    );
    const user = await open("vi");
    await user.type(box("email"), "noreply@brandt.example");
    await submit(user);

    await waitFor(() =>
      expect(box("email")).toHaveAccessibleDescription(
        expect.stringMatching(/Địa chỉ này thuộc về/),
      ),
    );
    expect(paths).toEqual(["/contacts/quick-capture"]);
  });

  it("says the full create's refused first row beside the Email box", async () => {
    const paths = stubApi(() =>
      refusal(
        "emails[0].email",
        "email_names_no_one",
        "this address belongs to a sending system, not a human; add the contact's own address",
      ),
    );
    const user = await open();
    await user.type(box("email"), "noreply@brandt.example");
    await moreDetails(user);
    await submit(user);

    await waitFor(() =>
      expect(box("email")).toHaveAttribute("aria-invalid", "true"),
    );
    expect(paths).toEqual(["/contacts"]);
  });

  it("says a second row's refusal under More emails, opening the fold", async () => {
    stubApi(() =>
      refusal("emails[1].email", "duplicate", "the same address is twice"),
    );
    const user = await open();
    await user.type(box("email"), "dana@brandt.example");
    await moreDetails(user);
    await user.click(screen.getByRole("button", { name: "Add email" }));
    await user.type(
      screen.getByLabelText("Email *"),
      "dana.other@brandt.example",
    );
    await user.click(screen.getByText(englishCopy["create.moreDetails"]));
    await submit(user);

    const fold = screen
      .getByText(englishCopy["create.moreDetails"])
      .closest("details");
    await waitFor(() => expect(fold).toHaveAttribute("open"));
    expect(box("email")).not.toHaveAttribute("aria-invalid", "true");
    expect(screen.getByLabelText("Email *")).toHaveAttribute(
      "aria-invalid",
      "true",
    );
  });

  it("marks the refused number's row, not the Phone box or the foot, when both hold one", async () => {
    stubApi(() =>
      refusal(
        "phones[1].phone",
        "phone_needs_country_code",
        "the number needs its country prefix (+49…, 0049…)",
      ),
    );
    const user = await open();
    await user.type(box("tel"), "+49301234567");
    await moreDetails(user);
    await user.click(screen.getByRole("button", { name: "Add phone" }));
    await user.type(screen.getByLabelText("Phone *"), "0301234567");
    await submit(user);

    const sentence = englishCopy["common.phone.needsCountryCode"];
    expect(await screen.findByText(sentence)).toBeVisible();
    expect(blockOf(sentence)).toHaveClass("field-repeatable");
    expect(screen.getByLabelText("Phone *")).toHaveAttribute(
      "aria-invalid",
      "true",
    );
    expect(box("tel")).not.toHaveAttribute("aria-invalid", "true");
    expect(screen.getAllByText(sentence)).toHaveLength(1);
  });

  it("marks the refused address's row, not the Email box or the foot, when both hold one", async () => {
    stubApi(() =>
      refusal(
        "emails[1].email",
        "email_names_no_one",
        "this address belongs to a sending system, not a human; add the contact's own address",
      ),
    );
    const user = await open();
    await user.type(box("email"), "dana@brandt.example");
    await moreDetails(user);
    await user.click(screen.getByRole("button", { name: "Add email" }));
    await user.type(screen.getByLabelText("Email *"), "noreply@brandt.example");
    await submit(user);

    const sentence = englishCopy["create.emailNamesNoOne"];
    expect(await screen.findByText(sentence)).toBeVisible();
    expect(blockOf(sentence)).toHaveClass("field-repeatable");
    expect(screen.getByLabelText("Email *")).toHaveAttribute(
      "aria-invalid",
      "true",
    );
    expect(box("email")).not.toHaveAttribute("aria-invalid", "true");
    expect(screen.getAllByText(sentence)).toHaveLength(1);
  });

  it.each([
    {
      channel: "phone",
      label: "Phone *",
      kind: "tel" as const,
      wire: "phones[2].phone",
      code: "phone_needs_country_code",
      typed: ["+49301234567", "+49301234568", "0301234567"],
      sentence: englishCopy["common.phone.needsCountryCode"],
    },
    {
      channel: "email",
      label: "Email *",
      kind: "email" as const,
      wire: "emails[2].email",
      code: "email_names_no_one",
      typed: [
        "dana@brandt.example",
        "ops@brandt.example",
        "noreply@brandt.example",
      ],
      sentence: englishCopy["create.emailNamesNoOne"],
    },
  ])(
    "marks only the refused $channel row when More holds two",
    async ({ channel, label, kind, wire, code, typed, sentence }) => {
      stubApi(() => refusal(wire, code, "refused"));
      const [inBox = "", first = "", refused = ""] = typed;
      const user = await open();
      await user.type(box(kind), inBox);
      await moreDetails(user);
      const add = screen.getByRole("button", { name: `Add ${channel}` });
      await user.click(add);
      await user.type(screen.getByLabelText(label), first);
      await user.click(add);
      const rows = screen.getAllByLabelText(label);
      await user.type(rows[1] as HTMLElement, refused);
      await submit(user);

      expect(await screen.findByText(sentence)).toBeVisible();
      const [kept, marked] = screen.getAllByLabelText(label);
      expect(marked).toHaveAttribute("aria-invalid", "true");
      expect(kept).not.toHaveAttribute("aria-invalid", "true");
      expect(box(kind)).not.toHaveAttribute("aria-invalid", "true");
    },
  );

  // The box and two More phone rows, the second without its country prefix.
  async function twoMorePhones(user: UserEvent) {
    await user.type(box("tel"), "+49301234567");
    await moreDetails(user);
    const add = screen.getByRole("button", { name: "Add phone" });
    await user.click(add);
    await user.type(screen.getByLabelText("Phone *"), "+49301234568");
    await user.click(add);
    const [, second] = screen.getAllByLabelText("Phone *");
    await user.type(second as HTMLElement, "0301234567");
  }

  it("marks every row once a check of the form's own takes over from the server's row", async () => {
    stubApi(() => refusal("phones[2].phone", "phone_needs_country_code", "x"));
    const user = await open();
    await twoMorePhones(user);
    await submit(user);
    await screen.findByText(englishCopy["common.phone.needsCountryCode"]);

    const [first] = screen.getAllByLabelText("Phone *");
    await user.clear(first as HTMLElement);
    await submit(user);

    const [emptied, refused] = screen.getAllByLabelText("Phone *");
    expect(emptied).toHaveAttribute("aria-invalid", "true");
    expect(refused).toHaveAttribute("aria-invalid", "true");
  });

  it("marks no row, but keeps the sentence by the list, when the rows moved while the save was out", async () => {
    let answer: (response: Response) => void = () => undefined;
    stubApi(
      () =>
        new Promise<Response>((resolve) => {
          answer = resolve;
        }),
    );
    const user = await open();
    await twoMorePhones(user);
    await submit(user);
    const [, second] = screen.getAllByLabelText("Phone *");
    const group = second?.closest(".field-repeatable");
    const up = group?.querySelector<HTMLElement>(
      'button[data-move="up"][data-row="1"]',
    );
    if (!up) throw new Error("the second phone row has no move-up button");
    await user.click(up);
    answer(refusal("phones[2].phone", "phone_needs_country_code", "x"));
    await screen.findByText(englishCopy["common.phone.needsCountryCode"]);

    const sentence = englishCopy["common.phone.needsCountryCode"];
    expect(blockOf(sentence)).toHaveClass("field-repeatable");
    const [moved, other] = screen.getAllByLabelText("Phone *");
    expect(moved).toHaveValue("0301234567");
    expect(moved).not.toHaveAttribute("aria-invalid", "true");
    expect(other).not.toHaveAttribute("aria-invalid", "true");
  });

  it("says an erased address at the foot when the box and a row both hold one, since the refusal names no row", async () => {
    stubApi(() =>
      refusal(
        "emails",
        "address_erased",
        "this value was erased at its owner's request",
      ),
    );
    const user = await open();
    await user.type(box("email"), "probe@example.com");
    await moreDetails(user);
    await user.click(screen.getByRole("button", { name: "Add email" }));
    await user.type(screen.getByLabelText("Email *"), "second@example.com");
    await submit(user);

    const sentence = englishCopy["create.addressErased"];
    expect(await screen.findByText(sentence)).toBeVisible();
    expect(blockOf(sentence)).toBeNull();
    expect(box("email")).not.toHaveAttribute("aria-invalid", "true");
    expect(screen.getByLabelText("Email *")).not.toHaveAttribute(
      "aria-invalid",
      "true",
    );
  });

  it("says a first row's number under More phones when the Phone box is empty", async () => {
    stubApi(() =>
      refusal(
        "phones[0].phone",
        "phone_needs_country_code",
        "the number needs its country prefix (+49…, 0049…)",
      ),
    );
    const user = await open();
    await moreDetails(user);
    await user.click(screen.getByRole("button", { name: "Add phone" }));
    await user.type(screen.getByLabelText("Phone *"), "0301234567");
    await user.click(screen.getByText(englishCopy["create.moreDetails"]));
    await submit(user);

    const fold = screen
      .getByText(englishCopy["create.moreDetails"])
      .closest("details");
    await waitFor(() => expect(fold).toHaveAttribute("open"));
    expect(screen.getByLabelText("Phone *")).toHaveAttribute(
      "aria-invalid",
      "true",
    );
    expect(box("tel")).not.toHaveAttribute("aria-invalid", "true");
  });

  it("says the server's call for a way to reach them beside the Email box", async () => {
    stubApi(() =>
      refusal(
        "emails",
        "contact_channel_required",
        "add at least one email, phone or LinkedIn URL",
      ),
    );
    const user = await open();
    await user.type(box("url"), "https://www.linkedin.com/in/probe");
    await submit(user);

    await waitFor(() =>
      expect(box("email")).toHaveAccessibleDescription(
        expect.stringContaining(
          "Add at least one email, phone or LinkedIn URL.",
        ),
      ),
    );
    expect(
      screen.getByText(englishCopy["create.moreDetails"]).closest("details"),
    ).not.toHaveAttribute("open");
  });

  it("refuses a row that repeats the Email box under More emails, and sends nothing", async () => {
    const paths = stubApi(() => json({}, 201));
    const user = await open();
    await user.type(box("email"), "dana@brandt.example");
    await moreDetails(user);
    await user.click(screen.getByRole("button", { name: "Add email" }));
    await user.type(screen.getByLabelText("Email *"), "Dana@Brandt.example");
    await submit(user);

    const sentence = englishCopy["create.emailInBox"].replace(
      "{value}",
      "Dana@Brandt.example",
    );
    expect(await screen.findByText(sentence)).toBeVisible();
    expect(blockOf(sentence)).toHaveClass("field-repeatable");
    expect(box("email")).not.toHaveAttribute("aria-invalid", "true");
    expect(paths).toEqual([]);
  });

  it("says a quick capture's refused profile beside the LinkedIn box", async () => {
    const paths = stubApi(() =>
      refusal(
        "profile_url",
        "linkedin_url_not_linkedin",
        "a LinkedIn profile URL is on linkedin.com",
      ),
    );
    const user = await open();
    await user.type(box("url"), "https://example.com/dana");
    await submit(user);

    const sentence = "Enter a link to a page on linkedin.com.";
    await waitFor(() => expect(screen.getByText(sentence)).toBeTruthy());
    expect(blockOf(sentence)?.textContent).toContain("LinkedIn");
    expect(paths).toEqual(["/contacts/quick-capture"]);
    expect(document.querySelectorAll("[role=alert]").length).toBe(1);
  });

  it("says the full create's refused profile beside the LinkedIn box", async () => {
    stubApi(() =>
      refusal(
        "linkedin_url",
        "linkedin_url_not_linkedin",
        "a LinkedIn profile URL is on linkedin.com",
      ),
    );
    const user = await open();
    await user.type(box("url"), "https://example.com/dana");
    await moreDetails(user);
    await submit(user);

    const sentence = "Enter a link to a page on linkedin.com.";
    await waitFor(() => expect(screen.getByText(sentence)).toBeTruthy());
    expect(blockOf(sentence)?.textContent).toContain("LinkedIn");
  });
});

describe("New contact over an address another contact holds", () => {
  it("names that contact beside the Email box and offers to open them", async () => {
    stubApi(
      () => duplicate("c-carol"),
      () => json({ id: "c-carol", full_name: "Carol Demo", version: 1 }, 200),
    );
    const user = await open();
    await user.type(box("email"), "carol@demo.test");
    await submit(user);

    await waitFor(() =>
      expect(box("email")).toHaveAccessibleDescription(
        expect.stringContaining("Carol Demo already has this address."),
      ),
    );
    expect(
      screen.getByRole("link", { name: "Open Carol Demo" }),
    ).toHaveAttribute("href", "/#/contacts/c-carol");
    expect(
      screen.queryByRole("button", {
        name: englishCopy["dedupe.viewExisting"],
      }),
    ).toBeNull();
  });

  it("names that contact under More emails when a row holds the address", async () => {
    stubApi(
      () => duplicate("c-carol"),
      () =>
        json(
          {
            id: "c-carol",
            full_name: "Carol Demo",
            version: 1,
            emails: [{ id: "e-1", email: "carol@demo.test" }],
          },
          200,
        ),
    );
    const user = await open();
    await user.type(box("email"), "probe@brandt.example");
    await moreDetails(user);
    await user.click(screen.getByRole("button", { name: "Add email" }));
    await user.type(screen.getByLabelText("Email *"), "Carol@demo.test");
    await user.click(screen.getByText(englishCopy["create.moreDetails"]));
    await submit(user);

    const sentence = "Carol Demo already has this address.";
    expect(await screen.findByText(sentence)).toBeVisible();
    expect(blockOf(sentence)).toHaveClass("field-repeatable");
    expect(
      screen.getByText(englishCopy["create.moreDetails"]).closest("details"),
    ).toHaveAttribute("open");
    expect(box("email")).not.toHaveAttribute("aria-invalid", "true");
    expect(box("email")).not.toHaveAccessibleDescription(
      expect.stringContaining(sentence),
    );
    expect(
      screen.getByRole("link", { name: "Open Carol Demo" }),
    ).toHaveAttribute("href", "/#/contacts/c-carol");
  });

  it("says a taken address at the foot when neither the box nor a row can be told to hold it", async () => {
    stubApi(
      () => duplicate("c-hidden"),
      () => json({ title: "Not found", status: 404 }, 404),
    );
    const user = await open();
    await user.type(box("email"), "probe@brandt.example");
    await moreDetails(user);
    await user.click(screen.getByRole("button", { name: "Add email" }));
    await user.type(screen.getByLabelText("Email *"), "carol@demo.test");
    await submit(user);

    expect(
      await screen.findByRole("button", {
        name: englishCopy["dedupe.viewExisting"],
      }),
    ).toBeVisible();
    expect(box("email")).not.toHaveAttribute("aria-invalid", "true");
    expect(screen.getByLabelText("Email *")).not.toHaveAttribute(
      "aria-invalid",
      "true",
    );
  });

  it("falls back to the plain words when that contact cannot be read", async () => {
    stubApi(
      () => duplicate("c-hidden"),
      () => json({ title: "Not found", status: 404 }, 404),
    );
    const user = await open();
    await user.type(box("email"), "carol@demo.test");
    await submit(user);

    await waitFor(() =>
      expect(box("email")).toHaveAccessibleDescription(
        expect.stringContaining(englishCopy["common.duplicate.email"]),
      ),
    );
    expect(
      screen.getByRole("link", { name: englishCopy["dedupe.viewExisting"] }),
    ).toHaveAttribute("href", "/#/contacts/c-hidden");
  });

  it("says the refusal in plain words when that contact's read never ends", async () => {
    stubApi(
      () => duplicate("c-carol"),
      () =>
        new Response(new ReadableStream(), {
          status: 200,
          headers: { "Content-Type": "application/json" },
        }),
    );
    const user = await open("en", steppedClock());
    await user.type(box("email"), "carol@demo.test");
    await submit(user);
    await vi.advanceTimersByTimeAsync(HOLDER_WAIT_MS);

    expect(box("email")).toHaveAccessibleDescription(
      expect.stringContaining(englishCopy["common.duplicate.email"]),
    );
  });

  it("says a colleague holds the contact beside the Email box", async () => {
    stubApi(() =>
      json(
        {
          title: "Conflict",
          code: "contact_held_by_colleague",
          detail: "a colleague already has this contact",
          details: { share_requested: true },
        },
        409,
      ),
    );
    const user = await open();
    await user.type(box("email"), "pat@demo.test");
    await submit(user);

    await waitFor(() =>
      expect(box("email")).toHaveAccessibleDescription(
        expect.stringContaining(englishCopy["common.heldByColleague.asked"]),
      ),
    );
  });

  it("says a refusal the server did not word in the catalog's words, keeping what was typed", async () => {
    stubApi(() =>
      json({ title: "Internal", status: 500, request_id: "req-7" }, 500),
    );
    const user = await open();
    await user.type(box("email"), "dana@brandt.example");
    await submit(user);

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(englishCopy["create.failedKept"]);
    expect(alert).toHaveTextContent("req-7");
    expect(box("email")).toHaveValue("dana@brandt.example");
  });
});
