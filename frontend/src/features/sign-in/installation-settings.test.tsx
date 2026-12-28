/** @vitest-environment happy-dom */
import { QueryClient } from "@tanstack/react-query";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, type MockInstance, vi } from "vitest";
import { DateFormatsProvider } from "../../app/dateformats";
import { UnsavedGuard, useHasUnsavedChanges } from "../../components/unsaved";
import { pickOption } from "../../design-system/select-testing";
import { formatDate } from "../../format/format";
import { useLocale } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { LANGUAGE_DEPENDENT_QUERY_PREFIXES } from "../../lib/aicaches";
import { InstallationSettingsCard } from "./installation-settings";
import {
  backendFor,
  openFrom,
  render,
  SETTINGS_EDITOR,
} from "./installation-settings.testkit";

// Settings → Installation: the company's name, reporting zone and base
// currency. Every role READS them as three rows showing what is set; only
// installation_settings:update opens the dialog that changes them, so everyone
// else gets the rows without the verb, and one sentence saying why.
//
// The base currency's lock: the row and the field both carry the server's
// reason. So nobody types a value they cannot save.

function UnsavedProbe() {
  return (
    <span data-testid="unsaved-probe">
      {useHasUnsavedChanges() ? "dirty" : "clean"}
    </span>
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("InstallationSettingsCard", () => {
  it("shows the installation's values to a role that cannot change them, without the verb and with one reason", async () => {
    const { fetchMock } = backendFor({});
    vi.stubGlobal("fetch", fetchMock);

    render(<InstallationSettingsCard />);

    // Read by every role: a rep reading amounts benefits from knowing which
    // currency they are in, and hiding the facts would buy nothing the server
    // does not already enforce.
    expect(await screen.findByText("Europe/Berlin")).toBeTruthy();
    expect(screen.getByText("EUR")).toBeTruthy();

    expect(
      await screen.findAllByText(englishCopy["installationSettings.readOnly"]),
    ).toHaveLength(1);
    expect(screen.queryByRole("button", { name: /^edit /i })).toBeNull();

    // No form to submit: it lives behind a verb nobody here may press.
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.queryByRole("button", { name: /^save$/i })).toBeNull();
  });

  it("sends only the fields that changed", async () => {
    const user = userEvent.setup();
    const { fetchMock, patch } = backendFor(SETTINGS_EDITOR);
    vi.stubGlobal("fetch", fetchMock);

    render(<InstallationSettingsCard />);

    const dialog = await openFrom(user, /edit company time zone/i);
    const zone = within(dialog).getByLabelText(/company time zone/i);
    await user.clear(zone);
    await user.type(zone, "Europe/Vilnius");
    await user.click(within(dialog).getByRole("button", { name: /^save$/i }));

    // The currency was never touched, so it must not appear in the patch. An
    // unchanged base currency may be frozen, and the server would refuse it.
    await waitFor(() =>
      expect(patch()).toEqual({ timezone: "Europe/Vilnius" }),
    );
  });

  it("edits the Likely threshold from its own row, and sends it alone", async () => {
    const user = userEvent.setup();
    const { fetchMock, patch } = backendFor(SETTINGS_EDITOR);
    vi.stubGlobal("fetch", fetchMock);

    render(<InstallationSettingsCard part="forecast" />);

    expect(await screen.findByText("90%")).toBeTruthy();
    const dialog = await openFrom(user, /edit likely threshold/i);
    const threshold = within(dialog).getByLabelText(/likely threshold/i);
    await waitFor(() => expect(document.activeElement).toBe(threshold));
    await user.clear(threshold);
    await user.type(threshold, "75");
    await user.click(within(dialog).getByRole("button", { name: /^save$/i }));

    await waitFor(() =>
      expect(patch()).toEqual({ forecast_likely_threshold: 75 }),
    );
  });

  it("says on a cleared Likely threshold what it takes, in percent, and sends nothing", async () => {
    const user = userEvent.setup();
    const { fetchMock, patch } = backendFor(SETTINGS_EDITOR);
    vi.stubGlobal("fetch", fetchMock);

    render(<InstallationSettingsCard part="forecast" />);
    const dialog = await openFrom(user, /edit likely threshold/i);
    const threshold = within(dialog).getByLabelText(/likely threshold/i);
    await user.clear(threshold);
    await user.click(within(dialog).getByRole("button", { name: /^save$/i }));

    expect(
      await within(dialog).findByText(
        "Likely threshold must be from 1% to 100%.",
      ),
    ).toBeTruthy();
    await waitFor(() => expect(document.activeElement).toBe(threshold));
    expect(patch()).toBeNull();
    await user.type(threshold, "80");
    expect(
      within(dialog).queryByText("Likely threshold must be from 1% to 100%."),
    ).toBeNull();
  });

  // The company profile owns the name; a second editor here would let the two drift.
  it("does not offer the installation name", async () => {
    const { fetchMock } = backendFor(SETTINGS_EDITOR);
    vi.stubGlobal("fetch", fetchMock);

    render(<InstallationSettingsCard />);

    expect(await screen.findByText("Europe/Berlin")).toBeTruthy();
    expect(screen.queryByText("Brandt Automotive")).toBeNull();
    expect(screen.queryByRole("button", { name: /name/i })).toBeNull();
  });

  // The row's Edit is beside a fact, so it has to land on that fact. Three
  // verbs opening one dialog that always focuses its first field would make
  // two of the three lie about what they lead to.
  it("focuses the field whose row was edited", async () => {
    const user = userEvent.setup();
    const { fetchMock } = backendFor(SETTINGS_EDITOR);
    vi.stubGlobal("fetch", fetchMock);

    render(<InstallationSettingsCard />);

    const dialog = await openFrom(user, /edit company time zone/i);
    await waitFor(() =>
      expect(document.activeElement).toBe(
        within(dialog).getByLabelText(/company time zone/i),
      ),
    );
  });

  // The two Select rows, which the text-field case above cannot stand in for.
  // A `Select` is a button and a portalled listbox rather than an input, so it
  // is reached by a different path — and that path used to query
  // `[role="combobox"]`, which returns whichever combobox the form renders
  // FIRST. With one Select that was right by luck; with two it sent every
  // fiscal-year Edit to the language picker instead, and a third would have
  // moved it again with nothing failing.
  it("focuses the right picker when two rows are both Selects", async () => {
    const user = userEvent.setup();
    const { fetchMock } = backendFor(SETTINGS_EDITOR);
    vi.stubGlobal("fetch", fetchMock);

    render(<InstallationSettingsCard />);

    const dialog = await openFrom(user, /edit fiscal year starts/i);
    await waitFor(() =>
      expect(document.activeElement).toBe(
        within(dialog).getByLabelText(/fiscal year starts/i),
      ),
    );
  });

  it("still focuses the language picker, which is the earlier of the two", async () => {
    const user = userEvent.setup();
    const { fetchMock } = backendFor(SETTINGS_EDITOR);
    vi.stubGlobal("fetch", fetchMock);

    render(<InstallationSettingsCard />);

    const dialog = await openFrom(user, /edit base language/i);
    await waitFor(() =>
      expect(document.activeElement).toBe(
        within(dialog).getByLabelText(/base language/i),
      ),
    );
  });

  it("renders the base currency read-only with the server's reason once it is locked", async () => {
    const user = userEvent.setup();
    const reason =
      "3 deal(s) have already frozen a conversion rate against it, so changing the base would re-mean every roll-up built on them";
    const { fetchMock } = backendFor(SETTINGS_EDITOR, {
      locked: true,
      lockedReason: reason,
    });
    vi.stubGlobal("fetch", fetchMock);

    render(<InstallationSettingsCard />);

    // The server's own sentence, not a generic "locked" — it names how much
    // history is at stake, which is what tells the operator why. On the ROW, so
    // it is read before the dialog is opened over a field nobody can type in.
    expect(await screen.findByText(reason)).not.toBeNull();

    // A frozen currency has nothing to edit, so its row offers no Edit.
    expect(
      screen.queryByRole("button", { name: /edit base currency/i }),
    ).toBeNull();
    const dialog = await openFrom(user, /edit company time zone/i);
    const currency = within(dialog).getByLabelText(
      /base currency/i,
    ) as HTMLInputElement;
    expect(currency.disabled).toBe(true);
    // The same sentence inside the dialog, where the refused field is.
    expect(within(dialog).getByText(reason)).not.toBeNull();
    // The editor can still change everything else.
    const zone = within(dialog).getByLabelText(
      /company time zone/i,
    ) as HTMLInputElement;
    expect(zone.disabled).toBe(false);
  });

  it("discards the dialog's draft on Cancel, so reopening shows the saved value and leaving asks nothing", async () => {
    const user = userEvent.setup();
    const { fetchMock, patch } = backendFor(SETTINGS_EDITOR);
    vi.stubGlobal("fetch", fetchMock);
    render(
      <UnsavedGuard address="settings" onKeep={() => undefined}>
        {() => (
          <>
            <InstallationSettingsCard />
            <UnsavedProbe />
          </>
        )}
      </UnsavedGuard>,
    );

    let dialog = await openFrom(user, /edit company time zone/i);
    const zone = within(dialog).getByLabelText(/company time zone/i);
    await user.clear(zone);
    await user.type(zone, "Europe/Vienna");
    expect(screen.getByTestId("unsaved-probe").textContent).toBe("dirty");
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }));

    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByTestId("unsaved-probe").textContent).toBe("clean");
    dialog = await openFrom(user, /edit company time zone/i);
    expect(
      (within(dialog).getByLabelText(/company time zone/i) as HTMLInputElement)
        .value,
    ).toBe("Europe/Berlin");
    expect(patch()).toBeNull();
  });

  it("asks before Escape throws away a changed draft, and closes at once when nothing changed", async () => {
    const user = userEvent.setup();
    const { fetchMock } = backendFor(SETTINGS_EDITOR);
    vi.stubGlobal("fetch", fetchMock);
    render(<InstallationSettingsCard />);

    await openFrom(user, /edit company time zone/i);
    await user.keyboard("{Escape}");
    expect(screen.queryByRole("dialog")).toBeNull();

    const dialog = await openFrom(user, /edit company time zone/i);
    const zone = within(dialog).getByLabelText(/company time zone/i);
    await user.clear(zone);
    await user.type(zone, "Europe/Vienna");
    await user.keyboard("{Escape}");
    const question = await screen.findByRole("dialog", {
      name: englishCopy["unsaved.title"],
    });
    await user.click(
      within(question).getByRole("button", {
        name: englishCopy["unsaved.discard"],
      }),
    );

    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    const reopened = await openFrom(user, /edit company time zone/i);
    expect(
      (
        within(reopened).getByLabelText(
          /company time zone/i,
        ) as HTMLInputElement
      ).value,
    ).toBe("Europe/Berlin");
  });

  it("opens a dialog with only the tab's own facts, titled for the tab", async () => {
    const user = userEvent.setup();
    const { fetchMock } = backendFor(SETTINGS_EDITOR);
    vi.stubGlobal("fetch", fetchMock);
    render(<InstallationSettingsCard part="forecast" />);
    const forecast = await openFrom(user, /edit likely threshold/i);
    expect(
      within(forecast).getByRole("heading", {
        name: englishCopy["installationSettings.forecastTitle"],
      }),
    ).toBeTruthy();
    expect(within(forecast).getByLabelText(/likely threshold/i)).toBeTruthy();
    expect(within(forecast).queryByLabelText(/company time zone/i)).toBeNull();
    expect(within(forecast).queryByLabelText(/base currency/i)).toBeNull();
    cleanup();

    render(<InstallationSettingsCard part="regional" />);
    const regional = await openFrom(user, /edit fiscal year starts/i);
    expect(
      within(regional).getByRole("heading", {
        name: englishCopy["settings.part.company.regional"],
      }),
    ).toBeTruthy();
    expect(within(regional).getByLabelText(/company time zone/i)).toBeTruthy();
    expect(within(regional).queryByLabelText(/likely threshold/i)).toBeNull();
    expect(
      within(regional).queryByText(
        englishCopy["installationSettings.forwardMeasure"],
      ),
    ).toBeNull();
  });

  it("offers no verb on a boot-set fact to a role that cannot change it", async () => {
    const { fetchMock } = backendFor(
      {},
      {
        locks: [
          {
            key: "installation.base_language",
            origin: {
              source: "env",
              name: "MARGINCE_INSTALLATION_BASE_LANGUAGE",
            },
          },
        ],
      },
    );
    vi.stubGlobal("fetch", fetchMock);

    render(<InstallationSettingsCard />);

    await screen.findByText(englishCopy["installationSettings.readOnly"]);
    expect(screen.queryByRole("button", { name: /^edit /i })).toBeNull();
  });

  it("refuses a fact a boot source sets, says where to change it, and saves the rest", async () => {
    const user = userEvent.setup();
    const reason =
      "Set by MARGINCE_INSTALLATION_BASE_LANGUAGE (environment). Change it there.";
    const { fetchMock, patch } = backendFor(SETTINGS_EDITOR, {
      locks: [
        {
          key: "installation.base_language",
          origin: {
            source: "env",
            name: "MARGINCE_INSTALLATION_BASE_LANGUAGE",
          },
        },
      ],
    });
    vi.stubGlobal("fetch", fetchMock);

    render(<InstallationSettingsCard />);

    // The row's own verb is refused with the reason, before any dialog opens.
    const languageEdit = await screen.findByRole<HTMLButtonElement>("button", {
      name: /edit base language/i,
    });
    expect(languageEdit.disabled).toBe(true);
    expect(screen.getByText(reason)).toBeTruthy();

    const dialog = await openFrom(user, /edit company time zone/i);
    expect(
      within(dialog).getByLabelText<HTMLButtonElement>(/base language/i)
        .disabled,
    ).toBe(true);
    expect(within(dialog).getByText(reason)).toBeTruthy();
    const zone =
      within(dialog).getByLabelText<HTMLInputElement>(/company time zone/i);
    expect(zone.disabled).toBe(false);
    await user.clear(zone);
    await user.type(zone, "Europe/Vienna");
    await user.click(within(dialog).getByRole("button", { name: /^save/i }));
    await waitFor(() => expect(patch()).toEqual({ timezone: "Europe/Vienna" }));
  });

  // Three facts, ONE record, one save. The server takes ONE sparse PATCH, so
  // the three fields are submitted together: a save per row would promise three
  // independent writes that do not exist. The card is therefore three ANSWERS
  // and one verb, and the form lives in the dialog that verb opens — which is
  // what keeps every row scannable and the commit next to the fields it writes.
  it("reads as three rows on the card and edits as one form with one save", async () => {
    const user = userEvent.setup();
    const { fetchMock, patch } = backendFor(SETTINGS_EDITOR);
    vi.stubGlobal("fetch", fetchMock);

    render(<InstallationSettingsCard />);

    // "Installation", not "Company": this surface sits under a nav group
    // heading that already reads Company, and a card repeating its own
    // heading names nothing.
    const panel = (
      await screen.findByRole("heading", { name: /^installation$/i })
    ).closest("section");
    if (!panel) {
      throw new Error("the Installation heading is not inside a card");
    }
    // No input on the card itself: a row is an answer, and the three of them
    // line up in one column for a reader auditing the installation.
    expect(panel.querySelectorAll("input")).toHaveLength(0);
    for (const value of ["Europe/Berlin", "EUR"]) {
      expect(within(panel).getByText(value)).toBeTruthy();
    }

    const dialog = await openFrom(user, /edit company time zone/i);
    expect(within(dialog).getByLabelText(/company time zone/i)).toBeTruthy();
    expect(within(dialog).getByLabelText(/base currency/i)).toBeTruthy();

    // The currency keeps a heading of its own, one level down: the lock rule is
    // its own subject and an unheaded field in a list of fields does not say so.
    const currency = within(dialog).getByRole("heading", {
      name: /^currency$/i,
    });
    expect(currency.tagName).toBe("H3");

    // One button, and it is on the surface that holds the fields.
    const saves = screen.getAllByRole("button", { name: /^save$/i });
    expect(saves).toHaveLength(1);
    expect(dialog.contains(saves[0])).toBe(true);

    const zone = within(dialog).getByLabelText(/company time zone/i);
    await user.clear(zone);
    await user.type(zone, "Europe/Vilnius");
    const base = within(dialog).getByLabelText(/base currency/i);
    await user.clear(base);
    await user.type(base, "CHF");
    await user.click(saves[0]);

    await waitFor(() =>
      expect(patch()).toEqual({
        timezone: "Europe/Vilnius",
        base_currency: "CHF",
      }),
    );
    // The write landing closes the form and puts the new answers on the rows,
    // which is the only visible confirmation a sparse patch can give.
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(await screen.findByText("Europe/Vilnius")).toBeTruthy();
  });

  // An editable field must LOOK editable. `.input` is what carries the border,
  // fill and padding that separate a control from the static text beside it, so
  // a field that renders without it reads as a caption: the value is there, the
  // affordance is not, and an operator concludes the setting is read-only. The
  // class is the observable proof the control came from the design system
  // rather than being hand-rolled again.
  it("renders every field as a design-system input", async () => {
    const user = userEvent.setup();
    const { fetchMock } = backendFor(SETTINGS_EDITOR);
    vi.stubGlobal("fetch", fetchMock);

    render(<InstallationSettingsCard />);

    const dialog = await openFrom(user, /edit company time zone/i);
    for (const label of [/company time zone/i, /base currency/i]) {
      const control = within(dialog).getByLabelText(label);
      expect(control.className.split(/\s+/)).toContain("input");
    }
  });
});

it("saves regional formats together and updates existing date readers", async () => {
  const user = userEvent.setup();
  const { fetchMock, patch } = backendFor(SETTINGS_EDITOR);
  vi.stubGlobal("fetch", fetchMock);
  function DateReading() {
    const { locale } = useLocale();
    return <p>{formatDate("2026-09-23T17:30:00Z", locale, "UTC")}</p>;
  }
  render(
    <DateFormatsProvider>
      <InstallationSettingsCard />
      <DateReading />
    </DateFormatsProvider>,
  );
  const dialog = await openFrom(user, /edit date format/i);
  await user.click(
    within(dialog).getByRole("combobox", { name: /date format/i }),
  );
  await user.click(screen.getByRole("option", { name: /DD.MM.YYYY/ }));
  await user.click(
    within(dialog).getByRole("combobox", { name: /time format/i }),
  );
  await user.click(screen.getByRole("option", { name: /24-hour/ }));
  await user.click(within(dialog).getByRole("button", { name: /^save$/i }));
  await waitFor(() =>
    expect(patch()).toEqual({ date_format: "dmy", time_format: "24h" }),
  );
  expect(await screen.findByText("23.09.2026")).toBeTruthy();
});

function serverTextRefetches(
  invalidate: MockInstance<QueryClient["invalidateQueries"]>,
): unknown[] {
  const prefixes = new Set(
    LANGUAGE_DEPENDENT_QUERY_PREFIXES.map((prefix) => JSON.stringify(prefix)),
  );
  return invalidate.mock.calls
    .map(([filters]) => JSON.stringify(filters?.queryKey))
    .filter((key) => prefixes.has(key));
}

describe("the calling switches", () => {
  it("refetches no model-written text, since a messenger is no language", async () => {
    const user = userEvent.setup();
    const { fetchMock, patch } = backendFor(SETTINGS_EDITOR);
    vi.stubGlobal("fetch", fetchMock);
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    const invalidate = vi.spyOn(client, "invalidateQueries");
    render(<InstallationSettingsCard />, client);

    await user.click(await screen.findByRole("switch", { name: "Zalo chat" }));
    await waitFor(() => expect(patch()).toEqual({ call_zalo: false }));
    await waitFor(() =>
      expect(
        screen
          .getByRole("switch", { name: "Zalo chat" })
          .getAttribute("aria-checked"),
      ).toBe("false"),
    );
    expect(serverTextRefetches(invalidate)).toEqual([]);
  });

  it("refetches every model-written text when the base language is saved", async () => {
    const user = userEvent.setup();
    const { fetchMock, patch } = backendFor(SETTINGS_EDITOR);
    vi.stubGlobal("fetch", fetchMock);
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    const invalidate = vi.spyOn(client, "invalidateQueries");
    render(<InstallationSettingsCard />, client);

    const dialog = await openFrom(user, /edit base language/i);
    await user.click(
      within(dialog).getByRole("combobox", { name: /base language/i }),
    );
    await user.click(screen.getByRole("option", { name: "Deutsch" }));
    await user.click(within(dialog).getByRole("button", { name: /^save$/i }));
    await waitFor(() => expect(patch()).toEqual({ base_language: "de" }));
    await waitFor(() =>
      expect(serverTextRefetches(invalidate)).toHaveLength(
        LANGUAGE_DEPENDENT_QUERY_PREFIXES.length,
      ),
    );
  });

  it("refetches every model-written text when the reporting timezone is saved", async () => {
    const user = userEvent.setup();
    const { fetchMock, patch } = backendFor(SETTINGS_EDITOR);
    vi.stubGlobal("fetch", fetchMock);
    const client = new QueryClient({
      defaultOptions: { queries: { retry: false } },
    });
    const invalidate = vi.spyOn(client, "invalidateQueries");
    render(<InstallationSettingsCard />, client);

    const dialog = await openFrom(user, /edit company time zone/i);
    const zone = within(dialog).getByLabelText(/company time zone/i);
    await user.clear(zone);
    await user.type(zone, "Asia/Ho_Chi_Minh");
    await user.click(within(dialog).getByRole("button", { name: /^save$/i }));
    await waitFor(() =>
      expect(patch()).toEqual({ timezone: "Asia/Ho_Chi_Minh" }),
    );
    await waitFor(() =>
      expect(serverTextRefetches(invalidate)).toHaveLength(
        LANGUAGE_DEPENDENT_QUERY_PREFIXES.length,
      ),
    );
  });

  it("holds the other switches while one switch's write is out", async () => {
    const user = userEvent.setup();
    const { fetchMock } = backendFor(SETTINGS_EDITOR);
    let release: () => void = () => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    vi.stubGlobal(
      "fetch",
      vi.fn(async (input: RequestInfo | URL, init?: RequestInit) => {
        const req =
          input instanceof Request ? input : new Request(String(input), init);
        if (req.method === "PATCH") await held;
        return fetchMock(req);
      }),
    );
    render(<InstallationSettingsCard />);

    await user.click(
      await screen.findByRole("switch", {
        name: englishCopy["installationSettings.callWhatsApp"],
      }),
    );
    const telegram = screen.getByRole<HTMLButtonElement>("switch", {
      name: englishCopy["installationSettings.callTelegram"],
    });
    await waitFor(() => expect(telegram.disabled).toBe(true));
    expect(
      screen
        .getByRole("switch", {
          name: englishCopy["installationSettings.callWhatsApp"],
        })
        .getAttribute("aria-busy"),
    ).toBe("true");
    release();
    await waitFor(() => expect(telegram.disabled).toBe(false));
    expect(
      screen
        .getByRole("switch", {
          name: englishCopy["installationSettings.callWhatsApp"],
        })
        .getAttribute("aria-checked"),
    ).toBe("false");
  });

  it("turns one messenger off with a patch of its own key alone", async () => {
    const user = userEvent.setup();
    const { fetchMock, patch } = backendFor(SETTINGS_EDITOR);
    vi.stubGlobal("fetch", fetchMock);
    render(<InstallationSettingsCard />);

    const whatsapp = await screen.findByRole("switch", {
      name: englishCopy["installationSettings.callWhatsApp"],
    });
    expect(whatsapp.getAttribute("aria-checked")).toBe("true");
    await user.click(whatsapp);

    await waitFor(() => expect(patch()).toEqual({ call_whatsapp: false }));
    await waitFor(() =>
      expect(whatsapp.getAttribute("aria-checked")).toBe("false"),
    );
    for (const name of ["Telegram chat", "Zalo chat"]) {
      expect(
        screen.getByRole("switch", { name }).getAttribute("aria-checked"),
      ).toBe("true");
    }
  });

  it("refuses every switch to a role that cannot change them, and says why", async () => {
    const { fetchMock } = backendFor({});
    vi.stubGlobal("fetch", fetchMock);
    render(<InstallationSettingsCard />);

    await screen.findByRole("switch", {
      name: englishCopy["installationSettings.callWhatsApp"],
    });
    const reason = screen.getByText(
      englishCopy["installationSettings.readOnly"],
    );
    for (const name of ["WhatsApp chat", "Telegram chat", "Zalo chat"]) {
      const control = screen.getByRole<HTMLButtonElement>("switch", { name });
      expect(control.disabled).toBe(true);
      expect(control.getAttribute("aria-describedby") ?? "").toContain(
        reason.id,
      );
    }
  });

  it("locks the switch a boot source sets, and only that one", async () => {
    const reason =
      "Set by MARGINCE_INSTALLATION_CALL_ZALO (environment). Change it there.";
    const { fetchMock } = backendFor(SETTINGS_EDITOR, {
      locks: [
        {
          key: "installation.call_zalo",
          origin: { source: "env", name: "MARGINCE_INSTALLATION_CALL_ZALO" },
        },
      ],
    });
    vi.stubGlobal("fetch", fetchMock);
    render(<InstallationSettingsCard />);

    const zalo = await screen.findByRole<HTMLButtonElement>("switch", {
      name: "Zalo chat",
    });
    expect(zalo.disabled).toBe(true);
    const lock = screen.getByText(reason);
    expect(zalo.getAttribute("aria-describedby") ?? "").toContain(lock.id);
    expect(
      screen.getByRole<HTMLButtonElement>("switch", {
        name: englishCopy["installationSettings.callWhatsApp"],
      }).disabled,
    ).toBe(false);
  });
});

// Before a new fiscal start is saved, the admin reads how much saved work it
// concerns and what happens to it. Nothing is counted until the start moves.
it("states how many saved questions and reports a new fiscal start concerns, before it is saved", async () => {
  const user = userEvent.setup();
  const { fetchMock } = backendFor(SETTINGS_EDITOR);
  vi.stubGlobal("fetch", fetchMock);
  const impactAsked = () =>
    fetchMock.mock.calls.some(([input]) =>
      String(input instanceof Request ? input.url : input).includes(
        "fiscal-year-impact",
      ),
    );

  render(<InstallationSettingsCard />);
  const dialog = await openFrom(user, /edit fiscal year starts/i);
  expect(impactAsked()).toBe(false);
  await pickOption(
    user,
    within(dialog).getByLabelText(/fiscal year starts/i),
    /^April/,
  );
  await waitFor(() => expect(impactAsked()).toBe(true));

  expect(
    await within(dialog).findByText(
      "14 saved questions filter on a period. They keep the dates they were saved with.",
    ),
  ).toBeTruthy();
  expect(
    within(dialog).getByText(
      "1 report has a card that filters on a period. It keeps its dates.",
    ),
  ).toBeTruthy();
  expect(
    within(dialog).getByText(
      "3 reports read this quarter, the last completed quarter or year, a fiscal-quarter target or a fiscal-quarter close window. They follow the new start.",
    ),
  ).toBeTruthy();
});
