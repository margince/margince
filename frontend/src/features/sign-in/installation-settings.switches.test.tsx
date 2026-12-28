/** @vitest-environment happy-dom */
import { QueryClient } from "@tanstack/react-query";
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { meFixture } from "../../testing/mefixture";
import { InstallationSettingsCard } from "./installation-settings";
import {
  backendFor,
  render,
  SETTINGS_EDITOR,
} from "./installation-settings.testkit";

// The individual-performance switch and the refusal of a calling switch, read
// through the card the way a reader meets them.

const SWITCH = "Show individual performance";

// The session is seeded, so the switches are enabled for the editor from the
// first render instead of after the /me read answers.
function editorClient() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  client.setQueryData(["me"], meFixture({ allow: SETTINGS_EDITOR }));
  return client;
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("the individual performance switch", () => {
  it("turns off with a patch of its own key and says what off means", async () => {
    const user = userEvent.setup();
    const { fetchMock, patch } = backendFor(SETTINGS_EDITOR);
    vi.stubGlobal("fetch", fetchMock);
    render(<InstallationSettingsCard part="forecast" />, editorClient());

    const control = await screen.findByRole("switch", { name: SWITCH });
    expect(control.getAttribute("aria-checked")).toBe("true");
    await user.click(control);

    await waitFor(() =>
      expect(patch()).toEqual({ individual_performance: false }),
    );
    await waitFor(() =>
      expect(control.getAttribute("aria-checked")).toBe("false"),
    );
    expect(
      screen.getByText(englishCopy["installationSettings.individualOff"]),
    ).toBeTruthy();
  });

  it("is refused to a role that cannot change it", async () => {
    const { fetchMock } = backendFor({});
    vi.stubGlobal("fetch", fetchMock);
    render(<InstallationSettingsCard part="forecast" />);

    const reason = await screen.findByText(
      englishCopy["installationSettings.readOnly"],
    );
    const control = screen.getByRole<HTMLButtonElement>("switch", {
      name: SWITCH,
    });
    expect(control.disabled).toBe(true);
    expect(control.getAttribute("aria-describedby") ?? "").toContain(reason.id);
  });

  it("is described by no refusal while the session is unanswered", async () => {
    const { fetchMock } = backendFor({});
    vi.stubGlobal("fetch", (request: Request) =>
      new URL(request.url).pathname.endsWith("/me")
        ? new Promise<Response>(() => undefined)
        : fetchMock(request),
    );
    render(<InstallationSettingsCard part="forecast" />);

    const control = await screen.findByRole("switch", { name: SWITCH });
    const ids = control.getAttribute("aria-describedby")?.split(" ") ?? [];
    expect(ids.filter((id) => document.getElementById(id) === null)).toEqual(
      [],
    );
  });

  it("is locked when a boot source sets it", async () => {
    const { fetchMock } = backendFor(SETTINGS_EDITOR, {
      locks: [
        {
          key: "installation.individual_performance",
          origin: {
            source: "env",
            name: "MARGINCE_INSTALLATION_INDIVIDUAL_PERFORMANCE",
          },
        },
      ],
    });
    vi.stubGlobal("fetch", fetchMock);
    render(<InstallationSettingsCard part="forecast" />);

    const lock = await screen.findByText(
      "Set by MARGINCE_INSTALLATION_INDIVIDUAL_PERFORMANCE (environment). Change it there.",
    );
    const control = screen.getByRole<HTMLButtonElement>("switch", {
      name: SWITCH,
    });
    expect(control.disabled).toBe(true);
    expect(control.getAttribute("aria-describedby") ?? "").toContain(lock.id);
  });

  it("stays on and says the save failed when the server refuses it", async () => {
    const user = userEvent.setup();
    const { fetchMock } = backendFor(SETTINGS_EDITOR, {
      refuse: [
        {
          field: "installation.individual_performance",
          code: "setting_invalid",
          message: "Refused.",
        },
      ],
    });
    vi.stubGlobal("fetch", fetchMock);
    render(<InstallationSettingsCard part="forecast" />, editorClient());

    const control = await screen.findByRole("switch", { name: SWITCH });
    await user.click(control);

    await screen.findByText(englishCopy["installationSettings.saveFailed"]);
    expect(control.getAttribute("aria-checked")).toBe("true");
  });
});

describe("a refused calling switch", () => {
  it("stays on, says so and is described by the refusal", async () => {
    const user = userEvent.setup();
    const { fetchMock } = backendFor(SETTINGS_EDITOR, {
      refuse: [
        {
          field: "installation.call_whatsapp",
          code: "setting_invalid",
          message: "Refused.",
        },
      ],
    });
    vi.stubGlobal("fetch", fetchMock);
    render(<InstallationSettingsCard />, editorClient());

    const whatsapp = await screen.findByRole("switch", {
      name: englishCopy["installationSettings.callWhatsApp"],
    });
    await user.click(whatsapp);

    const refusal = await screen.findByText(
      englishCopy["installationSettings.saveFailed"],
    );
    const callout = refusal.closest("[id]");
    expect(whatsapp.getAttribute("aria-checked")).toBe("true");
    expect(whatsapp.getAttribute("aria-describedby") ?? "").toContain(
      callout?.id ?? "no refusal id",
    );
  });
});
