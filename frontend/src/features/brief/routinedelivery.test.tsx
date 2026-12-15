/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { PageSaveBar, SavePageProvider } from "../../design-system/savepage";
import { en, type MessageKey } from "../../i18n/en";
import { jsonResponse, render, stubApi } from "../../testing/brief.testkit";
import { meFixture } from "../../testing/mefixture";
import { BriefDeliveryPanel } from "./briefdelivery";

// A pick is a draft that the page's one save bar sends.
function Page() {
  return (
    <SavePageProvider>
      <BriefDeliveryPanel mailSends />
      <PageSaveBar />
    </SavePageProvider>
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("lets a chosen personal time return to working hours without resetting other choices", async () => {
  const calls = stubApi({
    "GET /me/brief-delivery": () =>
      jsonResponse({
        routine_delivery_time: "23:00",
        morning_brief_delivery: "none",
      }),
    "PUT /me/brief-delivery": () =>
      jsonResponse({
        routine_delivery_time: "working",
        morning_brief_delivery: "none",
      }),
  });
  render(<Page />);
  const user = userEvent.setup();
  const row = await screen.findByTestId("delivery-time");
  await user.click(within(row).getByRole("combobox"));
  await user.click(
    await screen.findByRole("option", { name: en["delivery.workingStart"] }),
  );
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(
      calls.filter((call) => call.method === "PUT").map((call) => call.body),
    ).toEqual([{ routine_delivery_time: "working" }]),
  );
});

it("keeps a refused routine choice drafted and says so on the save bar", async () => {
  stubApi({
    "GET /me/brief-delivery": () => jsonResponse({}),
    "PUT /me/brief-delivery": () =>
      jsonResponse({ title: "Unavailable", status: 503 }, 503),
  });
  render(<Page />);
  const user = userEvent.setup();
  const row = await screen.findByTestId("delivery-time");
  const refused = within(row).getByRole("combobox");
  await user.click(refused);
  await user.click(await screen.findByRole("option", { name: "07:00" }));
  await user.click(screen.getByRole("button", { name: "Save" }));
  const alerts = await screen.findAllByRole("alert");
  expect(refused).toHaveTextContent("07:00");
  // The refused control points at the notice that names the failed write.
  const named = (refused.getAttribute("aria-describedby") ?? "").split(" ");
  expect(alerts.some((alert) => named.includes(alert.id))).toBe(true);
});

it("does not offer inbox choices until the stored choices are known", async () => {
  let resolve: ((response: Response) => void) | undefined;
  stubApi({
    "GET /me/brief-delivery": () =>
      new Promise<Response>((answer) => {
        resolve = answer;
      }),
  });
  render(<BriefDeliveryPanel mailSends />);
  expect(screen.queryByRole("switch")).toBeNull();
  await waitFor(() => expect(resolve).toBeDefined());
  resolve?.(jsonResponse({ morning_brief_delivery: "none" }));
  expect(
    await screen.findByRole("switch", { name: en["delivery.morningLabel"] }),
  ).not.toBeChecked();
});

it("decides the team choices from /me and never assembles the worklist to do it", async () => {
  const calls = stubApi({
    "GET /me/brief-delivery": () =>
      jsonResponse({ routine_mail_scope: "team" }),
  });
  render(<Page />);
  await screen.findByTestId("delivery-time");
  await waitFor(() =>
    expect(calls.some((call) => call.path.startsWith("/me"))).toBe(true),
  );
  expect(calls.filter((call) => call.path.startsWith("/worklist"))).toEqual([]);
});

const ledTeam = { id: "00000000-0000-4000-8000-000000000001", name: "Berlin" };
const otherTeam = { id: "00000000-0000-4000-8000-000000000002", name: "Hanoi" };

async function teamChoices(teamWeek: string, myTeams: string[]) {
  stubApi({
    "GET /me": () =>
      jsonResponse({ ...meFixture(), team_week: teamWeek, teams: myTeams }),
    "GET /teams": () =>
      jsonResponse({ data: [ledTeam, otherTeam], page: { has_more: false } }),
    "GET /me/brief-delivery": () =>
      jsonResponse({ routine_mail_scope: "team" }),
  });
  render(<Page />);
  const row = await screen.findByTestId("delivery-team");
  await userEvent.setup().click(await within(row).findByRole("combobox"));
  return (await screen.findAllByRole("option")).map((o) => o.textContent);
}

it("offers a team lead only the teams they are on", async () => {
  expect(await teamChoices("teams_led", [ledTeam.id])).toEqual([
    en["delivery.noTeam"],
    "Berlin",
  ]);
});

it("offers management every team", async () => {
  expect(await teamChoices("every_team", [])).toEqual([
    en["delivery.noTeam"],
    "Berlin",
    "Hanoi",
  ]);
});

it("clears a chosen team and falls back to my work", async () => {
  const calls = stubApi({
    "GET /me": () =>
      jsonResponse({ ...meFixture(), team_week: "every_team", teams: [] }),
    "GET /teams": () =>
      jsonResponse({ data: [ledTeam, otherTeam], page: { has_more: false } }),
    "GET /me/brief-delivery": () =>
      jsonResponse({
        routine_mail_scope: "team",
        routine_mail_team_id: ledTeam.id,
      }),
    "PUT /me/brief-delivery": () =>
      jsonResponse({ routine_mail_scope: "personal" }),
  });
  render(<Page />);
  const user = userEvent.setup();
  const row = await screen.findByTestId("delivery-team");
  await user.click(await within(row).findByRole("combobox"));
  await user.click(
    await screen.findByRole("option", { name: en["delivery.noTeam"] }),
  );
  await user.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(
      calls.filter((call) => call.method === "PUT").map((call) => call.body),
    ).toEqual([
      { clear_routine_mail_team: true, routine_mail_scope: "personal" },
    ]),
  );
});

it("says a team that is gone in the reader's words", async () => {
  stubApi({
    "GET /me": () =>
      jsonResponse({ ...meFixture(), team_week: "every_team", teams: [] }),
    "GET /teams": () =>
      jsonResponse({ data: [ledTeam], page: { has_more: false } }),
    "GET /me/brief-delivery": () =>
      jsonResponse({ routine_mail_scope: "team" }),
    "PUT /me/brief-delivery": () =>
      jsonResponse(
        {
          title: "Unprocessable",
          status: 422,
          code: "validation_error",
          detail: "this team no longer exists; choose another",
          details: {
            errors: [
              {
                field: "routine_mail_team_id",
                code: "delivery_team_gone",
                message: "this team no longer exists; choose another",
              },
            ],
          },
        },
        422,
      ),
  });
  render(<Page />);
  const user = userEvent.setup();
  const row = await screen.findByTestId("delivery-team");
  await user.click(await within(row).findByRole("combobox"));
  await user.click(await screen.findByRole("option", { name: "Berlin" }));
  await user.click(screen.getByRole("button", { name: "Save" }));
  const alerts = await screen.findAllByRole("alert");
  expect(
    alerts.some((alert) =>
      alert.textContent?.includes(en["delivery.teamGone"]),
    ),
  ).toBe(true);
});

it("says the team list failed instead of offering an empty choice", async () => {
  stubApi({
    "GET /me": () =>
      jsonResponse({ ...meFixture(), team_week: "every_team", teams: [] }),
    "GET /teams": () =>
      jsonResponse({ title: "Unavailable", status: 503 }, 503),
    "GET /me/brief-delivery": () =>
      jsonResponse({ routine_mail_scope: "team" }),
  });
  render(<Page />);
  const row = await screen.findByTestId("delivery-team");
  expect(await within(row).findByRole("alert")).toBeTruthy();
  expect(within(row).queryByRole("combobox")).toBeNull();
});

it("gives every summaries answer one width and, where its label is not enough, a description", async () => {
  stubApi({
    "GET /me": () =>
      jsonResponse({ ...meFixture(), team_week: "every_team", teams: [] }),
    "GET /teams": () =>
      jsonResponse({ data: [ledTeam], page: { has_more: false } }),
    "GET /me/brief-delivery": () =>
      jsonResponse({ routine_mail_scope: "team" }),
  });
  render(<Page />);
  const team = await screen.findByTestId("delivery-team");
  await within(team).findByRole("combobox");
  const controls = [
    ...screen.getAllByRole("combobox"),
    ...screen.getAllByRole("switch"),
  ];
  expect(controls).toHaveLength(SUMMARY_HELP.length + SELF_EXPLAINING.length);
  for (const control of screen.getAllByRole("combobox")) {
    expect(control.className).toContain("settingrow-measure");
  }
  for (const [label, help] of SUMMARY_HELP) {
    expect(answerNamed(en[label])).toHaveAccessibleDescription(en[help]);
  }
  for (const label of SELF_EXPLAINING) {
    expect(answerNamed(en[label])).not.toHaveAccessibleDescription();
  }
});

// A summaries answer is a dropdown or, for a yes-or-no setting, a switch.
function answerNamed(name: string) {
  return (
    screen.queryByRole("combobox", { name }) ??
    screen.getByRole("switch", { name })
  );
}

// Controls whose label and options say everything, so no help sits under them.
const SELF_EXPLAINING: readonly MessageKey[] = ["delivery.scopeLabel"];

// Each other summaries control, by its label, and the help that describes it.
const SUMMARY_HELP: ReadonlyArray<readonly [MessageKey, MessageKey]> = [
  ["delivery.morningLabel", "delivery.morningHelp"],
  ["delivery.weeklyLabel", "delivery.weeklyHelp"],
  ["delivery.hourLabel", "delivery.scheduleHelp"],
  ["delivery.quietLabel", "delivery.quietHelp"],
  ["delivery.weekdayLabel", "delivery.weekdayHelp"],
  ["delivery.combineLabel", "delivery.combineHelp"],
  ["teamweekly.pickTeam", "delivery.teamHelp"],
];

it.each([
  { stored: false, saved: true },
  { stored: true, saved: false },
] as const)(
  "writes quiet_day_notice $saved when the quiet-day switch is turned from $stored",
  async ({ stored, saved }) => {
    const calls = stubApi({
      "GET /me/brief-delivery": () =>
        jsonResponse({ quiet_day_notice: stored }),
      "PUT /me/brief-delivery": () => jsonResponse({ quiet_day_notice: saved }),
    });
    render(<Page />);
    const user = userEvent.setup();
    await user.click(
      await screen.findByRole("switch", { name: en["delivery.quietLabel"] }),
    );
    await waitFor(() =>
      expect(
        calls.filter((call) => call.method === "PUT").map((call) => call.body),
      ).toEqual([{ quiet_day_notice: saved }]),
    );
  },
);

// A saved team the list no longer holds may be gone; "No team" would say the
// reader chose none.
it("names a saved team missing from the list as unavailable while email is off", async () => {
  stubApi({
    "GET /me": () =>
      jsonResponse({ ...meFixture(), team_week: "every_team", teams: [] }),
    "GET /teams": () =>
      jsonResponse({ data: [ledTeam], page: { has_more: false } }),
    "GET /me/brief-delivery": () =>
      jsonResponse({
        routine_mail_scope: "team",
        routine_mail_team_id: otherTeam.id,
      }),
  });
  render(<BriefDeliveryPanel mailSends={false} />);

  const row = await screen.findByTestId("delivery-team");
  await waitFor(() =>
    expect(row).toHaveTextContent(en["delivery.teamUnavailable"]),
  );
});

// The read-only name comes from every team the reader can see. A team they
// may not pick still shows by name.
it("names a saved team the reader may not pick while email is off", async () => {
  stubApi({
    "GET /me": () =>
      jsonResponse({
        ...meFixture(),
        team_week: "teams_led",
        teams: [ledTeam.id],
      }),
    "GET /teams": () =>
      jsonResponse({ data: [ledTeam, otherTeam], page: { has_more: false } }),
    "GET /me/brief-delivery": () =>
      jsonResponse({
        routine_mail_scope: "team",
        routine_mail_team_id: otherTeam.id,
      }),
  });
  render(<BriefDeliveryPanel mailSends={false} />);

  const row = await screen.findByTestId("delivery-team");
  await waitFor(() => expect(row).toHaveTextContent(otherTeam.name));
  expect(row).not.toHaveTextContent(en["delivery.teamUnavailable"]);
});

// The server keeps a legacy hour until a routine time is chosen, and that
// hour times the Morning brief alone, until midnight.
it("says what a legacy hour still times", async () => {
  stubApi({
    "GET /me/brief-delivery": () => jsonResponse({ delivery_hour_local: 7 }),
  });
  render(<Page />);
  const row = await screen.findByTestId("delivery-time");

  expect(within(row).getByRole("combobox")).toHaveAccessibleDescription(
    en["delivery.legacyHelp"],
  );
});
