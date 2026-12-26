/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  render as rtlRender,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { PageSaveBar, SavePageProvider } from "../../design-system/savepage";
import { pickOption } from "../../design-system/select-testing";
import { type Locale, LocaleProvider } from "../../i18n";
import { en } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { NotificationSettingsCard } from "./notification-settings";

// Settings → Me → Notifications: where each class of notice reaches this seat.
// No grant fixture appears below on purpose — the page reads and writes the
// reader's own rows, so there is no seat that could be refused one.

type Preference = { class: string; delivery: string; chosen: boolean };

function jsonResponse(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

// The whole set, as the server always answers it: one row per class, every
// class, so a screen never has to remember the rows it is not looking at.
function everyClass(): Preference[] {
  return [
    { class: "approval_pending", delivery: "email", chosen: false },
    { class: "website_lead", delivery: "email", chosen: false },
    { class: "customer_chat", delivery: "in_app", chosen: false },
    { class: "meeting_booking", delivery: "email", chosen: false },
    { class: "automation", delivery: "in_app", chosen: false },
    { class: "lead_sla", delivery: "email", chosen: false },
    { class: "overnight", delivery: "email", chosen: false },
    { class: "project_health", delivery: "in_app", chosen: false },
    { class: "capture", delivery: "in_app", chosen: false },
    { class: "system", delivery: "in_app", chosen: false },
    { class: "coach", delivery: "in_app", chosen: false },
  ];
}

// backendFor answers the preference list with the given rows and applies a PUT
// the way the server does — writing the one class named, marking it chosen, and
// answering with the WHOLE set, which is the behaviour the cache update
// depends on.
function backendFor(
  rows: Preference[],
  { mailSends = true, roles = ["admin"] } = {},
) {
  let state = rows;
  let mailing = mailSends;
  const puts: unknown[] = [];
  const fetchMock = vi.fn(
    async (input: RequestInfo | URL, init?: RequestInit) => {
      const req =
        input instanceof Request ? input : new Request(String(input), init);
      if (req.url.endsWith("/v1/me")) {
        return jsonResponse(meFixture({ roles }));
      }
      if (req.url.includes("/me/notification-preferences")) {
        if (req.method === "PUT") {
          const body = (await req.json()) as {
            class: string;
            delivery: string;
          };
          puts.push(body);
          state = state.map((row) =>
            row.class === body.class
              ? { ...row, delivery: body.delivery, chosen: true }
              : row,
          );
        }
        return jsonResponse({
          items: state,
          email_delivery_available: mailing,
        });
      }
      throw new Error(`unexpected request: ${req.method} ${req.url}`);
    },
  );
  return {
    fetchMock,
    puts: () => puts,
    withdrawMail: () => {
      mailing = false;
    },
  };
}

const render = (ui: ReactNode, locale: Locale = "en") => {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const view = rtlRender(
    <QueryClientProvider client={client}>
      <LocaleProvider initial={locale}>
        <SavePageProvider>
          {ui}
          <PageSaveBar />
        </SavePageProvider>
      </LocaleProvider>
    </QueryClientProvider>,
  );
  return { ...view, client };
};

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("NotificationSettingsCard", () => {
  it("offers one choice per class the product sends", async () => {
    vi.stubGlobal("fetch", backendFor(everyClass()).fetchMock);
    render(<NotificationSettingsCard />);

    expect(await screen.findAllByRole("combobox")).toHaveLength(11);
  });

  // The server's order is its own; the reader meets who waits on them first,
  // under heads, and the product's housekeeping last.
  it("groups the classes under their heads, in reading order", async () => {
    vi.stubGlobal("fetch", backendFor(everyClass()).fetchMock);
    render(<NotificationSettingsCard />);

    await screen.findAllByRole("combobox");
    const sections = screen
      .getAllByRole("heading", { level: 3 })
      .map((head) => {
        const list = head.closest(".panel-grouphead")?.nextElementSibling;
        const rows = [...(list?.querySelectorAll("[data-testid]") ?? [])];
        return [
          head.textContent,
          rows.map((row) => row.getAttribute("data-testid")),
        ];
      });
    expect(sections).toEqual([
      [
        en["notifications.group.waiting"],
        [
          "notification-delivery-approval_pending",
          "notification-delivery-customer_chat",
          "notification-delivery-coach",
        ],
      ],
      [
        en["notifications.group.leads"],
        [
          "notification-delivery-website_lead",
          "notification-delivery-lead_sla",
          "notification-delivery-meeting_booking",
        ],
      ],
      [
        en["notifications.group.updates"],
        [
          "notification-delivery-overnight",
          "notification-delivery-project_health",
          "notification-delivery-system",
          "notification-delivery-automation",
          "notification-delivery-capture",
        ],
      ],
    ]);
  });

  // A newer server may send a class this build has no words for. A row with no
  // label is not a decision anybody can make, so it is left out.
  it("leaves out a class this build cannot name", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor([
        ...everyClass(),
        { class: "future_class", delivery: "in_app", chosen: false },
      ]).fetchMock,
    );
    render(<NotificationSettingsCard />);

    expect(await screen.findAllByRole("combobox")).toHaveLength(11);
    expect(
      screen.queryByTestId("notification-delivery-future_class"),
    ).toBeNull();
  });

  // A row the seat has never decided still shows what happens TODAY. The
  // default is the answer, so the control sits on it rather than on a blank or
  // an invented "Default" option — and approvals default to email while
  // everything else defaults to the app, so a screen showing one value for both
  // would be wrong about one of them.
  it("shows the standing default as the answer, not as a placeholder", async () => {
    vi.stubGlobal("fetch", backendFor(everyClass()).fetchMock);
    render(<NotificationSettingsCard />);

    const approvals = await screen.findByRole("combobox", {
      name: en["notifications.class.approval_pending.label"],
    });
    expect(approvals.textContent).toContain("Email");
    expect(
      screen.getByRole("combobox", {
        name: en["notifications.class.automation.label"],
      }).textContent,
    ).toContain("In the app");
  });

  // A label alone does not say what a class holds: buyer replies sit under
  // "System notices". Every row names what it carries.
  it("names what each class carries under its label", async () => {
    vi.stubGlobal("fetch", backendFor(everyClass()).fetchMock);
    render(<NotificationSettingsCard />);

    await screen.findAllByRole("combobox");
    for (const row of everyClass()) {
      const key = row.class as keyof typeof CLASS_HELP;
      expect(
        screen.getByRole("combobox", {
          name: en[`notifications.class.${key}.label`],
        }),
      ).toHaveAccessibleDescription(en[CLASS_HELP[key]]);
    }
  });

  // Once a day is an email, so the row says when it goes.
  it("says when a once-a-day email goes out", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor(
        everyClass().map((row) =>
          row.class === "system" ? { ...row, delivery: "digest" } : row,
        ),
      ).fetchMock,
    );
    render(<NotificationSettingsCard />);

    expect(
      await screen.findByRole("combobox", {
        name: en["notifications.class.system.label"],
      }),
    ).toHaveAccessibleDescription(
      `${en["notifications.class.system.help"]} ${en["notifications.note.onceADay"]}`,
    );
    expect(
      screen.getByRole("combobox", {
        name: en["notifications.class.automation.label"],
      }),
    ).toHaveAccessibleDescription(en["notifications.class.automation.help"]);
  });

  // THE SERVER REFUSES `off` FOR COACHING with a 422, so the option is not
  // offered. Showing a choice that cannot be made is worse than not showing it:
  // the reader picks it, is refused, and learns nothing about why.
  it("does not offer to switch coaching off", async () => {
    vi.stubGlobal("fetch", backendFor(everyClass()).fetchMock);
    const user = userEvent.setup();
    render(<NotificationSettingsCard />);

    await user.click(
      await screen.findByRole("combobox", {
        name: en["notifications.class.coach.label"],
      }),
    );
    const listbox = screen.getByRole("listbox");
    expect(within(listbox).queryByRole("option", { name: "Off" })).toBeNull();
    for (const offered of ["In the app", en["notifications.delivery.digest"]]) {
      expect(
        within(listbox).getByRole("option", { name: offered }),
      ).not.toBeNull();
    }
  });

  // THE SERVER REFUSES `email` FOR EVERY CLASS BUT APPROVALS, for the same
  // reason and with the same 422: it is the only class a producer stages a
  // message for, so the word would record a choice the product does not keep
  // and the reader would stop watching the screen.
  //
  // `Daily digest` is still offered, which is the half that keeps this a
  // statement about the ROUTE: every class can still reach a mailbox.
  it("offers immediate email on approvals and website leads, and the batch everywhere", async () => {
    vi.stubGlobal("fetch", backendFor(everyClass()).fetchMock);
    const user = userEvent.setup();
    render(<NotificationSettingsCard />);

    await user.click(
      await screen.findByRole("combobox", {
        name: en["notifications.class.automation.label"],
      }),
    );
    const automations = screen.getByRole("listbox");
    expect(
      within(automations).queryByRole("option", { name: "Email" }),
    ).toBeNull();
    expect(
      within(automations).getByRole("option", {
        name: en["notifications.delivery.digest"],
      }),
    ).not.toBeNull();
    await user.keyboard("{Escape}");

    await user.click(
      screen.getByRole("combobox", {
        name: en["notifications.class.approval_pending.label"],
      }),
    );
    expect(
      within(screen.getByRole("listbox")).getByRole("option", {
        name: "Email",
      }),
    ).not.toBeNull();
  });

  it("lets a website lead owner keep the notice in the app", async () => {
    const backend = backendFor(everyClass());
    vi.stubGlobal("fetch", backend.fetchMock);
    const user = userEvent.setup();
    render(<NotificationSettingsCard />);
    await pickOption(
      user,
      await screen.findByRole("combobox", {
        name: en["notifications.class.website_lead.label"],
      }),
      en["notifications.delivery.in_app"],
    );
    await user.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() =>
      expect(backend.puts()).toContainEqual({
        class: "website_lead",
        delivery: "in_app",
      }),
    );
  });

  // With no relay, a mailed choice reaches no mailbox. The page says so once,
  // stops offering both, and a row already on one says it is not sent.
  it("says the installation sends no notification email, and offers no mailed choice", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor(everyClass(), { mailSends: false }).fetchMock,
    );
    const user = userEvent.setup();
    render(<NotificationSettingsCard />);

    expect(
      await screen.findByText(en["notifications.noMailTitle"]),
    ).toBeInTheDocument();
    await user.click(
      await screen.findByRole("combobox", {
        name: en["notifications.class.automation.label"],
      }),
    );
    const automations = screen.getByRole("listbox");
    expect(
      within(automations).queryByRole("option", {
        name: en["notifications.delivery.digest"],
      }),
    ).toBeNull();
    expect(
      within(automations).getByRole("option", { name: "In the app" }),
    ).not.toBeNull();
    await user.keyboard("{Escape}");

    const approvals = screen.getByRole("combobox", {
      name: en["notifications.class.approval_pending.label"],
    });
    expect(approvals.textContent).toContain("Email");
    expect(approvals).toHaveAccessibleDescription(
      `${en["notifications.class.approval_pending.help"]} ${en["notifications.note.mailOff"]}`,
    );
    await user.click(approvals);
    expect(
      within(screen.getByRole("listbox")).queryByRole("option", {
        name: en["notifications.delivery.digest"],
      }),
    ).toBeNull();
  });

  // A dropdown of one reads as a choice. Nudges cannot be off and, with no
  // mail, cannot be emailed: the row states its one answer as words.
  it("shows a class with one choice as its value, not a dropdown", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor(everyClass(), { mailSends: false }).fetchMock,
    );
    render(<NotificationSettingsCard />);

    expect(await screen.findAllByRole("combobox")).toHaveLength(10);
    const coach = screen.getByTestId("notification-delivery-coach");
    expect(within(coach).queryByRole("combobox")).toBeNull();
    expect(coach).toHaveTextContent(en["notifications.delivery.in_app"]);
  });

  // Where mail sends, nudges keep two choices, so they keep the dropdown.
  it("keeps the dropdown while a class has two choices", async () => {
    vi.stubGlobal("fetch", backendFor(everyClass()).fetchMock);
    render(<NotificationSettingsCard />);

    const coach = await screen.findByTestId("notification-delivery-coach");
    expect(within(coach).getByRole("combobox")).not.toBeNull();
  });

  // Mail can go away while a pick is drafted. The control keeps showing the pick
  // that Save would write, rather than a blank face over a hidden value.
  it("keeps a drafted digest showing when the server withdraws mail", async () => {
    const backend = backendFor(everyClass());
    vi.stubGlobal("fetch", backend.fetchMock);
    const user = userEvent.setup();
    const { client } = render(<NotificationSettingsCard />);

    await pickOption(
      user,
      await screen.findByRole("combobox", {
        name: en["notifications.class.automation.label"],
      }),
      en["notifications.delivery.digest"],
    );
    backend.withdrawMail();
    await client.invalidateQueries();

    expect(
      await screen.findByText(en["notifications.noMailTitle"]),
    ).toBeInTheDocument();
    expect(
      screen.getByRole("combobox", {
        name: en["notifications.class.automation.label"],
      }).textContent,
    ).toContain(en["notifications.delivery.digest"]);
  });

  it("points an administrator at the mail setup, and a rep at nothing", async () => {
    vi.stubGlobal(
      "fetch",
      backendFor(everyClass(), { mailSends: false }).fetchMock,
    );
    render(<NotificationSettingsCard />);
    expect(
      await screen.findByRole("link", {
        name: en["notifications.noMailGuide"],
      }),
    ).toBeInTheDocument();
    cleanup();

    vi.stubGlobal(
      "fetch",
      backendFor(everyClass(), { mailSends: false, roles: ["rep"] }).fetchMock,
    );
    render(<NotificationSettingsCard />);
    expect(
      await screen.findByText(en["notifications.noMailTitle"]),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("link", { name: en["notifications.noMailGuide"] }),
    ).toBeNull();
  });

  it("says nothing about mail where the installation sends it", async () => {
    vi.stubGlobal("fetch", backendFor(everyClass()).fetchMock);
    render(<NotificationSettingsCard />);
    await screen.findAllByRole("combobox");
    expect(screen.queryByText(en["notifications.noMailTitle"])).toBeNull();
  });

  // Every other class MAY be switched off, so the coach rule above is a
  // statement about coaching and not about the control.
  it("offers Off on a class the server accepts it for", async () => {
    vi.stubGlobal("fetch", backendFor(everyClass()).fetchMock);
    const user = userEvent.setup();
    render(<NotificationSettingsCard />);

    await user.click(
      await screen.findByRole("combobox", {
        name: en["notifications.class.automation.label"],
      }),
    );
    expect(
      within(screen.getByRole("listbox")).getByRole("option", { name: "Off" }),
    ).not.toBeNull();
  });

  it("sends the class it was set on once Save is pressed, and shows the server's answer", async () => {
    const backend = backendFor(everyClass());
    vi.stubGlobal("fetch", backend.fetchMock);
    const user = userEvent.setup();
    render(<NotificationSettingsCard />);

    await pickOption(
      user,
      await screen.findByRole("combobox", {
        name: en["notifications.class.automation.label"],
      }),
      en["notifications.delivery.digest"],
    );
    expect(backend.puts()).toEqual([]);
    await user.click(screen.getByRole("button", { name: "Save" }));

    // The class on the wire is the row's, not the first row's: the bug a
    // shared handler closing over the list would produce.
    await waitFor(() =>
      expect(backend.puts()).toEqual([
        { class: "automation", delivery: "digest" },
      ]),
    );
    await waitFor(() =>
      expect(screen.queryByRole("button", { name: "Save" })).toBeNull(),
    );
    expect(
      screen.getByRole("combobox", {
        name: en["notifications.class.automation.label"],
      }).textContent,
    ).toContain(en["notifications.delivery.digest"]);
    // The set came back whole and the untouched rows came back with it.
    expect(
      screen.getByRole("combobox", {
        name: en["notifications.class.approval_pending.label"],
      }).textContent,
    ).toContain("Email");
  });

  it("writes two changed classes one after the other on one Save", async () => {
    const backend = backendFor(everyClass());
    vi.stubGlobal("fetch", backend.fetchMock);
    const user = userEvent.setup();
    render(<NotificationSettingsCard />);

    await pickOption(
      user,
      await screen.findByRole("combobox", {
        name: en["notifications.class.automation.label"],
      }),
      "Off",
    );
    await pickOption(
      user,
      screen.getByRole("combobox", {
        name: en["notifications.class.approval_pending.label"],
      }),
      "In the app",
    );
    await user.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() =>
      expect(backend.puts()).toEqual([
        { class: "approval_pending", delivery: "in_app" },
        { class: "automation", delivery: "off" },
      ]),
    );
  });

  it("puts the stored delivery back on Discard and sends nothing", async () => {
    const backend = backendFor(everyClass());
    vi.stubGlobal("fetch", backend.fetchMock);
    const user = userEvent.setup();
    render(<NotificationSettingsCard />);
    await pickOption(
      user,
      await screen.findByRole("combobox", {
        name: en["notifications.class.automation.label"],
      }),
      en["notifications.delivery.digest"],
    );
    await user.click(screen.getByRole("button", { name: "Discard" }));

    expect(
      screen.getByRole("combobox", {
        name: en["notifications.class.automation.label"],
      }).textContent,
    ).toContain("In the app");
    expect(backend.puts()).toEqual([]);
  });

  it("says why when the server refuses the choice, and keeps it drafted", async () => {
    // A reader who sets a delivery and is refused must be told. A page that
    // swallowed the problem would leave them believing a class is muted when
    // the server still sends it.
    const fetchMock = vi.fn(
      async (input: RequestInfo | URL, init?: RequestInit) => {
        const req =
          input instanceof Request ? input : new Request(String(input), init);
        if (req.url.endsWith("/v1/me")) {
          return jsonResponse(meFixture({}));
        }
        if (req.method === "PUT") {
          return jsonResponse(
            {
              type: "about:blank",
              title: "Unprocessable Entity",
              status: 422,
              code: "validation_error",
              detail: "coaching cannot be switched off",
            },
            422,
          );
        }
        return jsonResponse({ items: everyClass() });
      },
    );
    vi.stubGlobal("fetch", fetchMock);
    const user = userEvent.setup();
    render(<NotificationSettingsCard />);

    await pickOption(
      user,
      await screen.findByRole("combobox", {
        name: en["notifications.class.automation.label"],
      }),
      en["notifications.delivery.digest"],
    );
    await user.click(screen.getByRole("button", { name: "Save" }));

    const alerts = await screen.findAllByRole("alert");
    // The bar carries the summary; the refused row also names itself, and its
    // control points at that notice.
    expect(alerts).toHaveLength(2);
    const select = screen.getByRole("combobox", {
      name: en["notifications.class.automation.label"],
    });
    const notice = alerts.find((alert) =>
      (select.getAttribute("aria-describedby") ?? "")
        .split(" ")
        .includes(alert.id),
    );
    expect(notice?.textContent).toContain(
      `“${en["notifications.class.automation.label"]}”`,
    );
    expect(notice?.textContent).toContain("was not saved");
    expect(notice?.textContent).toContain("coaching cannot be switched off");
    // A row outside the refused write must not point at its notice.
    expect(
      screen
        .getByRole("combobox", {
          name: en["notifications.class.approval_pending.label"],
        })
        .getAttribute("aria-describedby") ?? "",
    ).not.toContain(notice?.id);
    expect(
      alerts.some((alert) =>
        alert.textContent?.includes("coaching cannot be switched off"),
      ),
    ).toBe(true);
    // The refused pick stays on the control and the bar stays open to retry.
    expect(
      screen.getByRole("combobox", {
        name: en["notifications.class.automation.label"],
      }).textContent,
    ).toContain(en["notifications.delivery.digest"]);
    expect(screen.getByRole("button", { name: "Save" })).not.toBeNull();
  });

  it("reads the rows in the reader's own language", async () => {
    vi.stubGlobal("fetch", backendFor(everyClass()).fetchMock);
    render(<NotificationSettingsCard />, "de");

    expect(
      await screen.findByRole("combobox", { name: /Freigaben/i }),
    ).not.toBeNull();
  });
});

const CLASS_HELP = {
  approval_pending: "notifications.class.approval_pending.help",
  website_lead: "notifications.class.website_lead.help",
  customer_chat: "notifications.class.customer_chat.help",
  meeting_booking: "notifications.class.meeting_booking.help",
  automation: "notifications.class.automation.help",
  lead_sla: "notifications.class.lead_sla.help",
  overnight: "notifications.class.overnight.help",
  project_health: "notifications.class.project_health.help",
  capture: "notifications.class.capture.help",
  system: "notifications.class.system.help",
  coach: "notifications.class.coach.help",
} as const;

describe("the summaries slot", () => {
  // The email summaries live in another feature and need this page's answer
  // about mail: nothing while it is asked, then the answer itself.
  it.each([
    { mailSends: true, said: "sends" },
    { mailSends: false, said: "off" },
  ])(
    "hands the summaries mail $said once the answer arrives",
    async ({ mailSends, said }) => {
      vi.stubGlobal("fetch", backendFor(everyClass(), { mailSends }).fetchMock);
      const summaries = vi.fn((sends: boolean | undefined) => (
        <p>{sends === undefined ? "asking" : sends ? "sends" : "off"}</p>
      ));
      render(<NotificationSettingsCard summaries={summaries} />);

      expect(screen.getByText("asking")).toBeInTheDocument();
      expect(await screen.findByText(said)).toBeInTheDocument();
    },
  );

  // A failed read is not "mail sends": the summaries wait on this panel's Retry.
  it("hands the summaries no answer, and the failure, when the read fails", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () =>
        jsonResponse({ status: 503, code: "service_unavailable" }, 503),
      ),
    );
    const summaries = vi.fn((sends: boolean | undefined, failed: boolean) => (
      <p>{failed && sends === undefined ? "waiting" : "answered"}</p>
    ));
    render(<NotificationSettingsCard summaries={summaries} />);

    expect(await screen.findByText("waiting")).toBeInTheDocument();
    expect(
      screen.getByRole("button", { name: en["common.retry"] }),
    ).toBeInTheDocument();
    expect(summaries).toHaveBeenLastCalledWith(undefined, true);
  });
});

describe("Browser notifications", () => {
  function browserAnswering(permission: NotificationPermission) {
    const requestPermission = vi.fn(async () => "granted" as const);
    vi.stubGlobal("Notification", { permission, requestPermission });
    vi.stubGlobal("fetch", backendFor(everyClass()).fetchMock);
    return requestPermission;
  }

  it("asks the browser only when the reader presses Allow", async () => {
    const requestPermission = browserAnswering("default");
    render(<NotificationSettingsCard />);
    const row = await screen.findByTestId("notification-browser");
    // The browser's answer is about this device, not about a kind of notice.
    expect(
      within(
        screen.getByRole("region", { name: en["notifications.device.title"] }),
      ).getByTestId("notification-browser"),
    ).toBe(row);
    expect(requestPermission).not.toHaveBeenCalled();

    await userEvent.click(
      within(row).getByRole("button", {
        name: en["notifications.browser.allow"],
      }),
    );

    expect(requestPermission).toHaveBeenCalledTimes(1);
  });

  it("offers no Allow where the browser blocks notifications, and says how to change it", async () => {
    browserAnswering("denied");
    render(<NotificationSettingsCard />);
    const row = await screen.findByTestId("notification-browser");

    expect(within(row).queryByRole("button")).toBeNull();
    expect(row).toHaveTextContent(en["notifications.browser.denied"]);
  });
});
