/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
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

async function flipWeekly(user: ReturnType<typeof userEvent.setup>) {
  await user.click(
    await screen.findByRole("switch", { name: en["delivery.weeklyLabel"] }),
  );
}

async function pickTuesday(user: ReturnType<typeof userEvent.setup>) {
  const row = await screen.findByTestId("delivery-weekday");
  await user.click(within(row).getByRole("combobox"));
  await user.click(
    await screen.findByRole("option", { name: en["delivery.weekday2"] }),
  );
}

const puts = (calls: ReturnType<typeof stubApi>) =>
  calls.filter((call) => call.method === "PUT").map((call) => call.body);

describe("the delivery settings", () => {
  it("shows what happens today for a reader who has never chosen", async () => {
    // No stored choice: the endpoint answers an empty object, and today's
    // behaviour for an unchosen setting is that the mail is sent. A blank
    // control would tell the reader nothing about what actually happens.
    stubApi({ "GET /me/brief-delivery": () => jsonResponse({}) });
    renderRows();

    expect(
      await screen.findByRole("switch", { name: en["delivery.morningLabel"] }),
    ).toBeChecked();
  });

  // A switch is the action. Its body is that setting alone: one carrying the
  // other too would turn a standing default into a decision nobody made.
  it("writes a turned switch at once, and only its own setting", async () => {
    const calls = stubApi({
      "GET /me/brief-delivery": () =>
        jsonResponse({
          morning_brief_delivery: "email",
          weekly_delivery: "email",
        }),
      "PUT /me/brief-delivery": () => jsonResponse({}),
    });
    renderRows();
    await flipWeekly(userEvent.setup());

    await waitFor(() =>
      expect(puts(calls)).toEqual([{ weekly_delivery: "none" }]),
    );
    expect(
      screen.queryByRole("button", { name: en["saveBar.save"] }),
    ).toBeNull();
  });

  it("sends a picked day only once Save is pressed", async () => {
    const calls = stubApi({
      "GET /me/brief-delivery": () =>
        jsonResponse({ weekly_delivery: "email" }),
      "PUT /me/brief-delivery": () => jsonResponse({}),
    });
    renderRows();
    const user = userEvent.setup();
    await pickTuesday(user);

    expect(puts(calls)).toEqual([]);
    await user.click(screen.getByRole("button", { name: en["saveBar.save"] }));
    await waitFor(() =>
      expect(puts(calls)).toEqual([{ weekly_delivery_day: 2 }]),
    );
  });

  it("puts the stored day back on Discard and sends nothing", async () => {
    const calls = stubApi({
      "GET /me/brief-delivery": () =>
        jsonResponse({ weekly_delivery: "email", weekly_delivery_day: 1 }),
    });
    renderRows();
    const user = userEvent.setup();
    await pickTuesday(user);
    await user.click(
      screen.getByRole("button", { name: en["saveBar.discard"] }),
    );

    expect(screen.getByTestId("delivery-weekday")).toHaveTextContent(
      en["delivery.weekday1"],
    );
    expect(puts(calls)).toEqual([]);
  });

  it("turns a refused switch back and points it at the notice", async () => {
    stubApi({
      "GET /me/brief-delivery": () =>
        jsonResponse({ weekly_delivery: "email" }),
      "PUT /me/brief-delivery": () =>
        jsonResponse({ status: 503, code: "service_unavailable" }, 503),
    });
    renderRows();
    await flipWeekly(userEvent.setup());

    const alerts = await screen.findAllByRole("alert");
    const weekly = screen.getByRole("switch", {
      name: en["delivery.weeklyLabel"],
    });
    await waitFor(() => expect(weekly).toBeChecked());
    const describes = weekly.getAttribute("aria-describedby") ?? "";
    expect(
      alerts.some(
        (alert) => alert.id !== "" && describes.split(" ").includes(alert.id),
      ),
    ).toBe(true);
  });

  // A row that only matters while its email goes out shows only then.
  it("shows the weekday and the quiet-morning rows only while their email is on", async () => {
    let stored: Record<string, unknown> = {
      morning_brief_delivery: "none",
      weekly_delivery: "email",
    };
    stubApi({
      "GET /me/brief-delivery": () => jsonResponse(stored),
      "PUT /me/brief-delivery": (body) => {
        if (typeof body === "object" && body !== null) {
          stored = { ...stored, ...body };
        }
        return jsonResponse(stored);
      },
    });
    renderRows();
    const user = userEvent.setup();

    expect(await screen.findByTestId("delivery-weekday")).toBeInTheDocument();
    expect(screen.queryByTestId("delivery-quiet")).toBeNull();

    await user.click(
      screen.getByRole("switch", { name: en["delivery.morningLabel"] }),
    );
    expect(await screen.findByTestId("delivery-quiet")).toBeInTheDocument();
    await flipWeekly(user);
    await waitFor(() =>
      expect(screen.queryByTestId("delivery-weekday")).toBeNull(),
    );
  });

  // No mail leaves: a control would change an email that never goes out.
  it("states each choice as words, under one line, while email is off", async () => {
    stubApi({
      "GET /me/brief-delivery": () =>
        jsonResponse({ weekly_delivery: "none", quiet_day_notice: true }),
    });
    renderPage(false);

    expect(await screen.findByText(en["delivery.mailOff"])).toBeInTheDocument();
    expect(screen.queryByRole("switch")).toBeNull();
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

  // The page's Retry above reads the mail answer; a second Retry here would
  // ask the reader to fix one failure twice.
  it("waits on the page's failed read with one line and no Retry", async () => {
    stubApi({ "GET /me/brief-delivery": () => jsonResponse({}) });
    render(
      <SavePageProvider>
        <BriefDeliveryPanel mailSends={undefined} mailFailed />
      </SavePageProvider>,
    );

    expect(
      await screen.findByText(en["delivery.waitingOnSettings"]),
    ).toBeInTheDocument();
    expect(
      screen.queryByRole("button", { name: en["common.retry"] }),
    ).toBeNull();
    expect(screen.queryByTestId("delivery-morning")).toBeNull();
  });
});

// Each PUT waits until the test answers it, so two writes can be in flight.
function heldPuts() {
  const answers: ((response: Response) => void)[] = [];
  const route = () =>
    new Promise<Response>((answer) => {
      answers.push(answer);
    });
  return { route, answers };
}

const REFUSED = () =>
  jsonResponse({ status: 503, code: "service_unavailable" }, 503);

describe("switches written at once", () => {
  it("keeps two switches in flight on their new place, and names the refused one", async () => {
    const held = heldPuts();
    stubApi({
      "GET /me/brief-delivery": () => jsonResponse({}),
      "PUT /me/brief-delivery": held.route,
    });
    renderRows();
    const user = userEvent.setup();
    const quiet = await screen.findByRole("switch", {
      name: en["delivery.quietLabel"],
    });
    const combine = screen.getByRole("switch", {
      name: en["delivery.combineLabel"],
    });
    await user.click(quiet);
    await user.click(combine);
    await waitFor(() => expect(held.answers).toHaveLength(2));

    expect(quiet).toBeChecked();
    expect(combine).toBeChecked();
    expect(quiet).toHaveAttribute("aria-busy", "true");
    expect(combine).toHaveAttribute("aria-busy", "true");

    held.answers[0](REFUSED());
    const alert = await screen.findByRole("alert");
    await waitFor(() => expect(quiet).not.toBeChecked());
    expect(quiet.getAttribute("aria-describedby")?.split(" ")).toContain(
      alert.id,
    );
    expect(combine).toBeChecked();
  });

  it("keeps a switch in flight on its new place when Save sends a pick", async () => {
    const held = heldPuts();
    const calls = stubApi({
      "GET /me/brief-delivery": () =>
        jsonResponse({ weekly_delivery: "email" }),
      "PUT /me/brief-delivery": (body) =>
        typeof body === "object" && body !== null && "quiet_day_notice" in body
          ? held.route()
          : jsonResponse({}),
    });
    renderRows();
    const user = userEvent.setup();
    const quiet = await screen.findByRole("switch", {
      name: en["delivery.quietLabel"],
    });
    await user.click(quiet);
    await pickTuesday(user);
    await user.click(screen.getByRole("button", { name: en["saveBar.save"] }));

    await waitFor(() =>
      expect(puts(calls)).toEqual([
        { quiet_day_notice: true },
        { weekly_delivery_day: 2 },
      ]),
    );
    await waitFor(() =>
      expect(
        screen.queryByRole("button", { name: en["saveBar.save"] }),
      ).toBeNull(),
    );
    expect(quiet).toBeChecked();
    expect(quiet).toHaveAttribute("aria-busy", "true");
  });

  // A pick on a row its switch has hidden would send a change nobody sees.
  it("drops a hidden row's pick from the save", async () => {
    const calls = stubApi({
      "GET /me/brief-delivery": () =>
        jsonResponse({ weekly_delivery: "email" }),
      // Held open, so the weekly stays off without a re-read.
      "PUT /me/brief-delivery": heldPuts().route,
    });
    renderRows();
    const user = userEvent.setup();
    await pickTuesday(user);
    expect(
      screen.getByRole("button", { name: en["saveBar.save"] }),
    ).toBeInTheDocument();

    await flipWeekly(user);

    await waitFor(() =>
      expect(
        screen.queryByRole("button", { name: en["saveBar.save"] }),
      ).toBeNull(),
    );
    expect(puts(calls)).toEqual([{ weekly_delivery: "none" }]);
  });

  // A save clears only what it sent; the hidden pick returns with its row.
  it("keeps a hidden pick drafted through a save, for when its row returns", async () => {
    const held = heldPuts();
    const calls = stubApi({
      "GET /me/brief-delivery": () =>
        jsonResponse({ weekly_delivery: "email" }),
      "PUT /me/brief-delivery": (body) =>
        typeof body === "object" && body !== null && "weekly_delivery" in body
          ? held.route()
          : jsonResponse({}),
    });
    renderRows();
    const user = userEvent.setup();
    await pickTuesday(user);
    await flipWeekly(user);
    const time = await screen.findByTestId("delivery-time");
    await user.click(within(time).getByRole("combobox"));
    await user.click(await screen.findByRole("option", { name: "07:00" }));
    await user.click(screen.getByRole("button", { name: en["saveBar.save"] }));
    await waitFor(() =>
      expect(puts(calls)).toContainEqual({ routine_delivery_time: "07:00" }),
    );

    held.answers[0](REFUSED());

    expect(await screen.findByTestId("delivery-weekday")).toHaveTextContent(
      en["delivery.weekday2"],
    );
    expect(
      await screen.findByRole("button", { name: en["saveBar.save"] }),
    ).toBeInTheDocument();
  });
});
