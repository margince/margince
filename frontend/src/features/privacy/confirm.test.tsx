/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { vi as VIETNAMESE } from "../../i18n/vi";
import { ConfirmDetailsScreen, MergeConfirmScreen } from "./confirm";

// The public confirm page answers TWO bodies from one endpoint, and until the
// contract carried a discriminator it published only one of them.
//
// A record link returns the contact's own record card. A consent link returns a
// single subscription question and deliberately no record fields at all — the
// mail said "confirm this subscription", and serving the card would disclose
// the name, employer, address, phone and provenance trail to whoever holds the
// link.
//
// The generated client typed every 200 from this endpoint as the record card,
// so the subscription page read `provenance` off a body with three fields and
// crashed. These tests are the pair that would have caught it.

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function render(ui: ReactNode, locale: "en" | "de" = "en") {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial={locale}>{ui}</LocaleProvider>
    </QueryClientProvider>,
  );
}

const SUBSCRIPTION = {
  kind: "subscription_confirmation",
  purpose_key: "product_updates",
  purpose_label: "Product updates",
  state: "unknown",
};

// The lists every privacy notice carries, empty where a record holds nothing.
const NOTICE_LISTS = {
  purpose_bases: ["subject_initiated_correspondence", "consent"],
  data_categories: [],
  recipients: ["colleagues", "service_providers"],
  retention: [],
};

const RECORD = {
  kind: "record_confirmation",
  full_name: "Anna Müller",
  title: "Head of Ops",
  company: "Buyer GmbH",
  email: "anna@example.test",
  phone: "+49 30 111",
  marketing_state: "unknown",
  provenance: [],
};

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("the confirm page branches on what the link was for", () => {
  // THE CRASH. A subscription body carries no `provenance`, and the record
  // renderer reads `.length` off it — so before the discriminator this threw
  // rather than rendering, on the one page a marketing recipient is most
  // likely to open.
  it("renders a consent link without reading any record field", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(jsonResponse(SUBSCRIPTION));

    render(<ConfirmDetailsScreen token="tok-subscription" />);

    expect(await screen.findByText("Product updates")).toBeInTheDocument();
    // And NOTHING about the record: no name, no employer, no phone. This is
    // the disclosure assertion, not a layout one.
    expect(screen.queryByText("Anna Müller")).not.toBeInTheDocument();
    expect(screen.queryByText("Buyer GmbH")).not.toBeInTheDocument();
    expect(screen.queryByText("+49 30 111")).not.toBeInTheDocument();
  });

  // A subscription already granted is its own state rather than a dead form.
  // Somebody who confirmed and followed the same link again — a second click, a
  // mail client prefetching, a forwarded message — is told their answer stands.
  it("tells an already-subscribed reader that their answer is recorded", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse({ ...SUBSCRIPTION, state: "granted" }),
    );

    render(<ConfirmDetailsScreen token="tok-granted" />);

    expect(
      await screen.findByText(en["confirm.subscription.alreadyTitle"]),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", {
        name: en["confirm.subscription.confirm"],
      }),
    ).not.toBeInTheDocument();
  });

  // The other branch still works, so the discriminator did not cost the page
  // it was already serving.
  it("still renders a record link with its correctable fields", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(jsonResponse(RECORD));

    render(<ConfirmDetailsScreen token="tok-record" />);

    expect(await screen.findByDisplayValue("Anna Müller")).toBeInTheDocument();
    expect(screen.getByDisplayValue("anna@example.test")).toBeInTheDocument();
  });

  // AN EMPTY 5xx IS NOT A CONFIRMATION.
  //
  // openapi-fetch returns `{error: undefined}` for a non-2xx whose body is
  // empty — a proxy 502, a 500 that wrote no problem document. A guard that
  // asks only whether `error` is truthy reads those as success, and this page's
  // success state tells somebody their consent was recorded when the request
  // never reached the writer. Gated on response.ok instead.
  it("does not report a subscription as confirmed when the write failed with an empty body", async () => {
    const user = userEvent.setup();
    vi.spyOn(globalThis, "fetch").mockImplementation((input, init) => {
      // openapi-fetch builds a Request object, so the method can live on the
      // input rather than on init — reading only init.method sent the POST
      // down the GET arm and the page never saw the failure at all.
      const method =
        (input instanceof Request ? input.method : init?.method) ?? "GET";
      if (method === "GET") {
        return Promise.resolve(jsonResponse(SUBSCRIPTION));
      }
      // The shape that fooled the old guard: failed, and no body to parse.
      return Promise.resolve(
        new Response(null, { status: 502, headers: { "Content-Length": "0" } }),
      );
    });

    render(<ConfirmDetailsScreen token="tok-flaky" />);

    await user.click(
      await screen.findByRole("button", {
        name: en["confirm.subscription.confirm"],
      }),
    );

    // Never the confirmed state, and the refusal is on screen rather than the
    // button simply re-enabling itself. The copy is the honest fallback: a 502
    // with no body genuinely reports no cause.
    await screen.findByText(/the request failed/i);
    expect(
      screen.queryByText(en["confirm.subscription.alreadyTitle"]),
    ).not.toBeInTheDocument();
  });

  // A token that names nothing reads the same as one that expired or was
  // already answered: the page is never an oracle for which it was.
  it("shows one invalid-link state for a 404", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse({ title: "Not Found" }, 404),
    );

    render(<ConfirmDetailsScreen token="tok-gone" />);

    expect(
      await screen.findByText(/link|no longer|invalid/i),
    ).toBeInTheDocument();
  });
});

// The seeded purposes are stored with English labels, so a page that printed
// the label put English inside a German or Vietnamese page.
describe("a confirm page names the seeded purposes in the reader's language", () => {
  // The heading and the consent sentence name the purpose the same way. The
  // server records the published question with that same name.
  it("shows and submits the same consent sentence the server records", async () => {
    const user = userEvent.setup();
    const submitted: string[] = [];
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      const request = input instanceof Request ? input : undefined;
      const method = request?.method ?? init?.method ?? "GET";
      if (method === "GET") {
        return jsonResponse({
          ...SUBSCRIPTION,
          purpose_key: "marketing_email",
          purpose_label: "Marketing email",
          frequency: "monthly",
          controller: {
            legal_name: "Beispiel GmbH",
            privacy_page: "https://beispiel.test/datenschutz",
          },
        });
      }
      const body = request ? await request.text() : String(init?.body);
      submitted.push(JSON.parse(body).marketing_wording);
      return jsonResponse({});
    });

    render(<ConfirmDetailsScreen token="tok-de-subscription" />, "de");

    expect(
      await screen.findByRole("heading", { name: "Produktneuigkeiten" }),
    ).toBeInTheDocument();
    const shown =
      "Bestätigen Sie, dass Beispiel GmbH Ihren Namen und Ihre E-Mail-Adresse verwenden darf, " +
      "um Ihnen etwa einmal im Monat Produktneuigkeiten per E-Mail zu senden. Sie können Ihre " +
      "Einwilligung jederzeit über den Abmeldelink in jeder E-Mail widerrufen. Informationen zu " +
      "Ihren Rechten: https://beispiel.test/datenschutz.";
    expect(screen.getByText(shown)).toBeInTheDocument();
    await user.click(
      screen.getByRole("button", { name: "Abonnement bestätigen" }),
    );
    await screen.findByText("Abonnement aktiv");
    expect(submitted).toEqual([shown]);
  });

  it("leaves the rights sentence out when the sender states no privacy page", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse({
        ...SUBSCRIPTION,
        purpose_key: "marketing_email",
        purpose_label: "Marketing email",
        frequency: "monthly",
        controller: { legal_name: "Beispiel GmbH" },
      }),
    );

    render(<ConfirmDetailsScreen token="tok-de-no-page" />, "de");

    expect(
      await screen.findByText(
        "Bestätigen Sie, dass Beispiel GmbH Ihren Namen und Ihre E-Mail-Adresse verwenden darf, " +
          "um Ihnen etwa einmal im Monat Produktneuigkeiten per E-Mail zu senden. Sie können Ihre " +
          "Einwilligung jederzeit über den Abmeldelink in jeder E-Mail widerrufen.",
      ),
    ).toBeInTheDocument();
  });

  it("names the purposes a privacy notice lists, and keeps an operator's own", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse({
        ...NOTICE_LISTS,
        kind: "privacy_notice",
        acquired_as: "referral",
        purposes: ["Business correspondence", "Partner events"],
        purpose_keys: ["business_correspondence", "partner_events"],
        rights: ["access"],
      }),
    );

    render(<ConfirmDetailsScreen token="tok-de-notice" />, "de");

    expect(
      await screen.findByText("Direkte Korrespondenz"),
    ).toBeInTheDocument();
    expect(screen.getByText("Partner events")).toBeInTheDocument();
    expect(
      screen.queryByText(en["consent.purposeName.business_correspondence"]),
    ).not.toBeInTheDocument();
  });
});

it("lets contact details be corrected without choosing marketing", async () => {
  const user = userEvent.setup({ delay: null });
  const submitted: unknown[] = [];
  vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
    const request = input instanceof Request ? input : new Request(input, init);
    if (request.method === "GET") return jsonResponse(RECORD);
    submitted.push(await request.json());
    return jsonResponse({
      corrections_staged: 1,
      marketing_recorded: false,
      erasure_requested: false,
      rights_cases: [],
    });
  });
  render(<ConfirmDetailsScreen token="correction-only" />);
  const name = await screen.findByDisplayValue("Anna Müller");
  await user.clear(name);
  await user.type(name, "Anna Meyer");
  expect(
    screen.getByText(en["confirm.marketing.optional"]),
  ).toBeInTheDocument();
  await user.click(screen.getByRole("button", { name: "Confirm" }));
  expect(submitted).toHaveLength(1);
  expect(submitted[0]).not.toHaveProperty("marketing_choice");
  expect(submitted[0]).not.toHaveProperty("marketing_wording");
  expect(submitted[0]).toHaveProperty("corrections", [
    { field: "full_name", value: "Anna Meyer" },
  ]);
});

describe("the page speaks the language the mail was sent in", () => {
  const NOTICE = {
    ...NOTICE_LISTS,
    kind: "privacy_notice",
    acquired_as: "purchased_or_imported",
    rights: ["access", "erasure"],
  };

  it("renders a record link in the mail's language", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse({ ...RECORD, language: "vi" }),
    );

    render(<ConfirmDetailsScreen token="tok-vi" />);

    expect(
      await screen.findByText("Thông tin của quý khách"),
    ).toBeInTheDocument();
    await waitFor(() => expect(document.documentElement.lang).toBe("vi"));
    // Adopted, never stored as this reader's own pick.
    expect(globalThis.localStorage.getItem("margince.locale")).toBeNull();
  });

  it("renders a privacy notice in the mail's language", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse({ ...NOTICE, language: "vi" }),
    );

    render(<ConfirmDetailsScreen token="tok-notice-vi" />);

    expect(
      await screen.findByText("Thông tin đang lưu về quý khách"),
    ).toBeInTheDocument();
  });

  it("keeps the reader's language when the server names none", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(jsonResponse(NOTICE));

    render(<ConfirmDetailsScreen token="tok-notice" />, "de");

    expect(
      await screen.findByText("Was wir über Sie gespeichert haben"),
    ).toBeInTheDocument();
  });
});

const VI_INVALID_LINK = VIETNAMESE["confirm.deadLinkBody"];

describe("an expired link still speaks the language its mail was sent in", () => {
  afterEach(() => {
    globalThis.location.hash = "";
  });

  it("answers a refused link in the language the link names", async () => {
    globalThis.location.hash = "#/confirm/tok-gone?lang=vi";
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse({ title: "Not found" }, 404),
    );

    render(<ConfirmDetailsScreen token="tok-gone" />);

    expect(await screen.findByText(VI_INVALID_LINK)).toBeInTheDocument();
    await waitFor(() => expect(document.documentElement.lang).toBe("vi"));
  });
});

describe("a privacy notice discloses who answers, why, what, to whom and for how long", () => {
  const FULL = {
    ...NOTICE_LISTS,
    kind: "privacy_notice",
    acquired_as: "public_or_business_source",
    controller: {
      identity: "Beispiel GmbH\nHauptstr. 1\n10115 Berlin",
      privacy_contact: "privacy@beispiel.test",
      objection_route: "Reply STOP",
    },
    purposes: ["Talks", "News"],
    purpose_keys: ["talks", "news"],
    data_categories: ["name", "email", "correspondence"],
    retention: [
      { scope: "activity", retain_days: 1095, action: "archive" },
      {
        scope: "raw_capture",
        retain_days: 90,
        action: "erase",
        kept_by_law: {
          name: "commercial_correspondence",
          keep: "P6Y",
          from_year_end: true,
        },
      },
    ],
    rights: ["access", "objection"],
  };

  it("names each part from the codes the server sent", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(jsonResponse(FULL));

    render(<ConfirmDetailsScreen token="tok-full" />);

    expect(await screen.findByText(/^Beispiel GmbH/)).toBeInTheDocument();
    expect(
      screen.getByText("Questions about your data: privacy@beispiel.test"),
    ).toBeInTheDocument();
    expect(
      screen.getByText(en["privacynotice.basis.subjectInitiated"]),
    ).toBeInTheDocument();
    expect(screen.getByText(/^Only with your agreement/)).toBeInTheDocument();
    expect(
      screen.getByText(en["privacynotice.category.email"]),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "Emails, meetings and calls with you: kept for 3 years from when they were recorded, " +
          "then moved to an archive with restricted access to answer legal claims and keep " +
          "business records. They are deleted when they are no longer needed for this purpose, " +
          "when you ask, or when your record is deleted.",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText(en["privacynotice.recipient.colleagues"]),
    ).toBeInTheDocument();
    expect(
      screen.getByText(
        "By law, mail about an order or a contract is kept for at least 6 years from the end of the calendar year, even where this says sooner.",
      ),
    ).toBeInTheDocument();
  });

  it("states the right to object apart from the other rights", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(jsonResponse(FULL));

    render(<ConfirmDetailsScreen token="tok-object" />);

    expect(
      await screen.findByRole("heading", {
        name: en["privacynotice.objection.title"],
      }),
    ).toBeInTheDocument();
    expect(screen.getByText("To object: Reply STOP")).toBeInTheDocument();
    expect(screen.queryByText(en["privacynotice.right.objection"])).toBeNull();
  });
});

describe("the confirm pages name the controller and sit in the public frame", () => {
  const CONTROLLER = {
    legal_name: "Example Trading GmbH",
    identity: "Example Trading GmbH\nMusterstraße 1\n10115 Berlin",
    privacy_contact: "privacy@example.test",
  };
  const NOTICE = {
    ...NOTICE_LISTS,
    kind: "privacy_notice",
    acquired_as: "referral",
    rights: ["access"],
  };

  it("names the controller on the record page, not the software", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse({ ...RECORD, controller: CONTROLLER }),
    );

    render(<ConfirmDetailsScreen token="tok-record-named" />);

    expect(
      await screen.findByText(
        /^You can correct the information Example Trading GmbH holds about you/,
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText(/an AI system/)).toBeNull();
    expect(screen.getByText(en["prefs.sentVia"])).toBeInTheDocument();
  });

  it("names the controller on the subscription page", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse({ ...SUBSCRIPTION, controller: CONTROLLER }),
    );

    render(<ConfirmDetailsScreen token="tok-subscription-named" />);

    expect(
      await screen.findByRole("heading", {
        name: en["privacynotice.controller.title"],
      }),
    ).toBeInTheDocument();
    expect(screen.getByText(/^Example Trading GmbH/)).toBeInTheDocument();
    expect(screen.getByText(en["prefs.sentVia"])).toBeInTheDocument();
  });

  it("names every right and the controller's contact for them", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse({
        ...NOTICE,
        controller: CONTROLLER,
        rights: [
          "access",
          "portability",
          "withdraw_consent",
          "complain_to_authority",
        ],
      }),
    );

    render(<ConfirmDetailsScreen token="tok-rights" />);

    expect(
      await screen.findByText(/^Ask for the data you gave us/),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/^Withdraw a consent you gave/),
    ).toBeInTheDocument();
    expect(
      screen.getByText(/^Complain to a data protection supervisory authority/),
    ).toBeInTheDocument();
    expect(
      screen.getByText("To use any of these, contact us: privacy@example.test"),
    ).toBeInTheDocument();
  });

  it("says in German after how many years, in the dative", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse({
        ...NOTICE,
        retention: [
          { scope: "activity", retain_days: 1095, action: "archive" },
        ],
      }),
    );

    render(<ConfirmDetailsScreen token="tok-de-retention" />, "de");

    expect(
      await screen.findByText(
        /nach 3 Jahren ab der Erfassung in ein Archiv mit eingeschränktem Zugriff verschoben/,
      ),
    ).toBeInTheDocument();
  });
});

describe("a confirm page asks the question its link pinned", () => {
  const SERVED = {
    version: "v5",
    text: "Bestätigen Sie, dass Sie Produktneuigkeiten erhalten möchten.\nAbonnement bestätigen",
    ask: "Bestätigen Sie, dass Sie Produktneuigkeiten erhalten möchten.",
    answers: ["Abonnement bestätigen"],
  };

  function answering(page: unknown, reply: () => Response) {
    const submitted: string[] = [];
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      const request = input instanceof Request ? input : undefined;
      if ((request?.method ?? init?.method ?? "GET") === "GET") {
        return jsonResponse(page);
      }
      const body = request ? await request.text() : String(init?.body);
      submitted.push(JSON.parse(body).marketing_wording);
      return reply();
    });
    return submitted;
  }

  it("shows the served question and sends its whole text back", async () => {
    const user = userEvent.setup();
    const submitted = answering(
      { ...SUBSCRIPTION, purpose_key: "marketing_email", question: SERVED },
      () => jsonResponse({}),
    );

    render(<ConfirmDetailsScreen token="tok-served" />, "de");

    expect(await screen.findByText(SERVED.ask)).toBeInTheDocument();
    await user.click(
      screen.getByRole("button", { name: "Abonnement bestätigen" }),
    );
    await screen.findByText("Abonnement aktiv");
    expect(submitted).toEqual([SERVED.text]);
  });

  it("sends the record page's served question back with a yes", async () => {
    const user = userEvent.setup();
    const question = {
      version: "v5",
      text: "Occasional news?\nYes please\nNo thanks",
      ask: "Occasional news?",
      answers: ["Yes please", "No thanks"],
    };
    const submitted = answering({ ...RECORD, question }, () =>
      jsonResponse({ cases: [] }),
    );

    render(<ConfirmDetailsScreen token="tok-record-served" />);

    expect(await screen.findByText("Occasional news?")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Yes please" }));
    await user.click(screen.getByRole("button", { name: "Confirm" }));
    await screen.findByText("Thank you");
    expect(submitted).toEqual([question.text]);
  });

  it("asks a reader on a page older than its question to reload", async () => {
    const user = userEvent.setup();
    answering(
      { ...SUBSCRIPTION, purpose_key: "marketing_email", question: SERVED },
      () => jsonResponse({ title: "Conflict", code: "version_skew" }, 409),
    );

    render(<ConfirmDetailsScreen token="tok-skew" />, "de");

    await user.click(
      await screen.findByRole("button", { name: "Abonnement bestätigen" }),
    );
    expect(
      await screen.findByText(/^Die Frage auf dieser Seite hat sich geändert/),
    ).toBeInTheDocument();
  });
});

describe("the merge confirmation page", () => {
  it("asks before it spends the link, and spends it once on the press", async () => {
    const calls: string[] = [];
    vi.spyOn(globalThis, "fetch").mockImplementation(async (input, init) => {
      const request =
        input instanceof Request ? input : new Request(String(input), init);
      calls.push(`${request.method} ${new URL(request.url).pathname}`);
      return new Response(null, { status: 204 });
    });
    globalThis.location.hash = "#/confirm-merge?token=merge-token";
    render(<MergeConfirmScreen />);

    expect(calls).toEqual([]);
    await userEvent.click(
      await screen.findByRole("button", {
        name: en["users.mergeConfirm.action"],
      }),
    );
    expect(
      await screen.findByText(en["users.mergeConfirm.done"]),
    ).toBeInTheDocument();
    expect(calls).toEqual(["POST /v1/auth/confirm-member-merge"]);
  });

  it("names a refused link as dead, whichever way it was refused", async () => {
    vi.spyOn(globalThis, "fetch").mockResolvedValue(
      jsonResponse({ title: "unauthorized" }, 401),
    );
    globalThis.location.hash = "#/confirm-merge?token=spent-token";
    render(<MergeConfirmScreen />);

    await userEvent.click(
      await screen.findByRole("button", {
        name: en["users.mergeConfirm.action"],
      }),
    );
    expect(
      await screen.findByText(en["users.mergeConfirm.dead"]),
    ).toBeInTheDocument();
  });

  it("has no link to spend without a token", async () => {
    globalThis.location.hash = "#/confirm-merge";
    render(<MergeConfirmScreen />);
    expect(
      await screen.findByText(en["users.mergeConfirm.dead"]),
    ).toBeInTheDocument();
  });
});
