/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { PageSaveBar, SavePageProvider } from "../../design-system/savepage";
import { en } from "../../i18n/en";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { BriefDeliveryPanel } from "./briefdelivery";

// What a reader may switch off, and what the control must not claim on their
// behalf. The server tells "never chose" from "chose none", and the screen has
// to keep that distinction honest in both directions.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function renderRows() {
  return renderPage(true);
}

function renderPage(mailSends: boolean | undefined) {
  return render(
    <SavePageProvider>
      <BriefDeliveryPanel mailSends={mailSends} />
      <PageSaveBar />
    </SavePageProvider>,
  );
}

async function pickWeeklyNone(user: ReturnType<typeof userEvent.setup>) {
  await user.click(
    await screen.findByRole("checkbox", { name: en["delivery.weeklyLabel"] }),
  );
}

describe("the delivery settings", () => {
  it("shows what happens today for a reader who has never chosen", async () => {
    // No stored choice: the endpoint answers an empty object, and today's
    // behaviour for an unchosen setting is that the mail is sent. A blank
    // control would tell the reader nothing about what actually happens.
    stubApi({ "GET /me/brief-delivery": () => jsonResponse({}) });
    renderRows();

    expect(
      await screen.findByRole("checkbox", {
        name: en["delivery.morningLabel"],
      }),
    ).toBeChecked();
  });

  // Only the touched setting goes out. A body carrying the other too would turn
  // its standing default into a decision the reader never made.
  it("sends only the setting that was touched, once Save is pressed", async () => {
    const calls = stubApi({
      "GET /me/brief-delivery": () =>
        jsonResponse({
          morning_brief_delivery: "email",
          weekly_delivery: "email",
        }),
      "PUT /me/brief-delivery": () => jsonResponse({}),
    });
    renderRows();
    const user = userEvent.setup();
    await pickWeeklyNone(user);

    expect(calls.filter((call) => call.method === "PUT")).toHaveLength(0);
    await user.click(screen.getByRole("button", { name: en["saveBar.save"] }));

    await waitFor(() => {
      const saves = calls.filter((call) => call.method === "PUT");
      expect(saves).toHaveLength(1);
      expect(saves[0].body).toEqual({ weekly_delivery: "none" });
    });
  });

  it("puts the stored choice back on Discard and sends nothing", async () => {
    const calls = stubApi({
      "GET /me/brief-delivery": () =>
        jsonResponse({ weekly_delivery: "email" }),
    });
    renderRows();
    const user = userEvent.setup();
    await pickWeeklyNone(user);
    await user.click(
      screen.getByRole("button", { name: en["saveBar.discard"] }),
    );

    expect(
      screen.getByRole("checkbox", { name: en["delivery.weeklyLabel"] }),
    ).toBeChecked();
    expect(calls.filter((call) => call.method === "PUT")).toHaveLength(0);
  });

  it("points the refused row at the notice that answers the refused write", async () => {
    stubApi({
      "GET /me/brief-delivery": () =>
        jsonResponse({ morning_brief_delivery: "email" }),
      "PUT /me/brief-delivery": () =>
        jsonResponse({ status: 503, code: "service_unavailable" }, 503),
    });
    renderRows();
    const user = userEvent.setup();
    await pickWeeklyNone(user);
    await user.click(screen.getByRole("button", { name: en["saveBar.save"] }));

    const alerts = await screen.findAllByRole("alert");
    const weekly = screen.getByRole("checkbox", {
      name: en["delivery.weeklyLabel"],
    });
    const describes = weekly.getAttribute("aria-describedby") ?? "";
    expect(
      alerts.some(
        (alert) => alert.id !== "" && describes.split(" ").includes(alert.id),
      ),
    ).toBe(true);
  });

  // A row that only matters while its email goes out shows only then.
  it("shows the weekday and the quiet-morning rows only while their email is on", async () => {
    stubApi({
      "GET /me/brief-delivery": () =>
        jsonResponse({
          morning_brief_delivery: "none",
          weekly_delivery: "email",
        }),
    });
    renderRows();
    const user = userEvent.setup();

    expect(await screen.findByTestId("delivery-weekday")).toBeInTheDocument();
    expect(screen.queryByTestId("delivery-quiet")).toBeNull();

    await user.click(
      screen.getByRole("checkbox", { name: en["delivery.morningLabel"] }),
    );
    await pickWeeklyNone(user);

    expect(screen.getByTestId("delivery-quiet")).toBeInTheDocument();
    expect(screen.queryByTestId("delivery-weekday")).toBeNull();
  });

  // No mail leaves: a control would change an email that never goes out.
  it("states each choice as words, under one line, while email is off", async () => {
    stubApi({
      "GET /me/brief-delivery": () =>
        jsonResponse({ weekly_delivery: "none", quiet_day_notice: true }),
    });
    renderPage(false);

    expect(await screen.findByText(en["delivery.mailOff"])).toBeInTheDocument();
    expect(screen.queryByRole("checkbox")).toBeNull();
    expect(screen.queryByRole("combobox")).toBeNull();
    expect(screen.getByTestId("delivery-morning")).toHaveTextContent(
      en["delivery.byEmail"],
    );
    expect(screen.getByTestId("delivery-weekly")).toHaveTextContent(
      en["delivery.none"],
    );
    expect(screen.getByTestId("delivery-quiet")).toHaveTextContent(
      en["delivery.quietAlso"],
    );
    expect(screen.queryByText(en["delivery.quietHelp"])).toBeNull();
    expect(screen.queryByTestId("delivery-weekday")).toBeNull();
  });

  // Until the page knows whether mail sends, the rows could claim either.
  it("waits for the mail answer before drawing a row", async () => {
    stubApi({ "GET /me/brief-delivery": () => jsonResponse({}) });
    const { rerender, client } = renderPage(undefined);

    await waitFor(() =>
      expect(client.getQueryState(["me", "brief-delivery"])?.status).toBe(
        "success",
      ),
    );
    expect(
      screen
        .getAllByRole("status")
        .some((region) => region.getAttribute("aria-busy") === "true"),
    ).toBe(true);
    expect(screen.queryByTestId("delivery-morning")).toBeNull();
    rerender(
      <SavePageProvider>
        <BriefDeliveryPanel mailSends />
        <PageSaveBar />
      </SavePageProvider>,
    );
    expect(await screen.findByTestId("delivery-morning")).toBeInTheDocument();
  });

  it("says the summaries did not load, and offers Retry", async () => {
    stubApi({
      "GET /me/brief-delivery": () =>
        jsonResponse({ status: 503, code: "service_unavailable" }, 503),
    });
    renderRows();

    const alert = await screen.findByRole("alert");
    expect(alert).toHaveTextContent(en["delivery.loadFailed"]);
    expect(
      screen.getByRole("button", { name: en["common.retry"] }),
    ).toBeInTheDocument();
  });
});
