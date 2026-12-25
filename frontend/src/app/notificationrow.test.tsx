/** @vitest-environment happy-dom */
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { OpenSourceProvider } from "../lib/opensource";
import { NoticeRow } from "./notificationrow";

afterEach(cleanup);

it("opens the exact note flagged for manual review, settling the notice", async () => {
  const open = vi.fn();
  const settle = vi.fn();
  const activate = vi.fn();
  const user = userEvent.setup();
  render(
    <LocaleProvider initial="en">
      <OpenSourceProvider openSource={open}>
        <ul>
          <NoticeRow
            notice={{
              id: "review",
              kind: "privacy_review_required",
              subject: "Manual privacy review needed",
              created_at: "2026-10-01T12:00:00Z",
              counted: true,
              target: { type: "activity", id: "matching-note" },
            }}
            onSettle={settle}
            onActivate={activate}
            settling={false}
            now={new Date("2026-10-01T13:00:00Z")}
          />
        </ul>
      </OpenSourceProvider>
    </LocaleProvider>,
  );
  await user.click(
    screen.getByRole("button", {
      name: "Manual privacy review needed",
      description: englishCopy["tasks.openSource"],
    }),
  );
  expect(open).toHaveBeenCalledWith("matching-note");
  expect(activate).toHaveBeenCalledOnce();
  expect(settle).toHaveBeenCalledWith("review");
});

it("heads a stage move with the deal and where it went", () => {
  render(
    <LocaleProvider initial="en">
      <ul>
        <NoticeRow
          notice={{
            id: "move",
            kind: "automation",
            subject: "Northwind rollout moved to Won",
            body: "Previous stage: Proposal",
            system_display: {
              locale: "en",
              subject: "Northwind rollout moved to Won",
              body: "Previous stage: Proposal",
            },
            created_at: "2026-10-01T12:00:00Z",
            counted: false,
            read_at: "2026-10-01T12:30:00Z",
            target: {
              type: "deal",
              id: "33333333-3333-4333-8333-333333333333",
            },
            origin: {
              event_id: "44444444-4444-4444-8444-444444444444",
              actor_type: "user",
              actor_id: "user:1",
              occurred_at: "2026-10-01T12:00:00Z",
              stage_change: { from_name: "Proposal", to_name: "Won" },
            },
          }}
          onSettle={vi.fn()}
          onActivate={vi.fn()}
          settling={false}
          now={new Date("2026-10-01T13:00:00Z")}
        />
      </ul>
    </LocaleProvider>,
  );
  expect(
    screen.getByRole("link", { name: "Northwind rollout moved to Won" }),
  ).toBeTruthy();
  expect(screen.getByText(/from Proposal/)).toBeTruthy();
  expect(screen.queryByText("Previous stage: Proposal")).toBeNull();
  expect(
    screen.getByText(englishCopy["notifications.kind.stageMove"]),
  ).toBeTruthy();
  expect(screen.queryByRole("button", { name: "Mark read" })).toBeNull();
});

const websiteLead = {
  id: "web",
  kind: "website_lead",
  subject: "New lead from Contact form: Jonas Weber",
  created_at: "2026-10-01T12:00:00Z",
  counted: true,
  assignable: true,
  target: { type: "lead", id: "55555555-5555-4555-8555-555555555555" },
} as const;

function websiteRow(
  notice: Parameters<typeof NoticeRow>[0]["notice"],
  onSettle = vi.fn(),
) {
  render(
    <LocaleProvider initial="en">
      <ul>
        <NoticeRow
          notice={notice}
          onSettle={onSettle}
          onActivate={vi.fn()}
          settling={false}
          now={new Date("2026-10-01T13:00:00Z")}
        />
      </ul>
    </LocaleProvider>,
  );
}

it.each(["website_lead", "lead_sla"])(
  "offers a waiting lead to be opened first and handed on second (%s)",
  async (kind) => {
    const settle = vi.fn();
    websiteRow({ ...websiteLead, kind }, settle);
    const page = `/#/leads/${websiteLead.target.id}`;
    const choices = screen
      .getAllByRole("link")
      .filter((link) => link.classList.contains("btn"));
    expect(
      choices.map((link) => [link.textContent, link.getAttribute("href")]),
    ).toEqual([
      [englishCopy["notifications.action.openLead"], page],
      [englishCopy["record.assign.action"], `${page}?action=assign`],
    ]);
    await userEvent.setup().click(choices[1]);
    expect(settle).toHaveBeenCalledWith("web");
  },
);

it("asks for nothing once somebody has the lead", () => {
  websiteRow({
    ...websiteLead,
    assignable: undefined,
    counted: false,
    read_at: "2026-10-01T12:30:00Z",
  });
  expect(
    screen.queryByRole("link", { name: englishCopy["record.assign.action"] }),
  ).toBeNull();
});

it("keeps both choices on a lead that was only looked at", async () => {
  const settle = vi.fn();
  websiteRow(
    { ...websiteLead, counted: false, read_at: "2026-10-01T12:30:00Z" },
    settle,
  );
  await userEvent
    .setup()
    .click(
      screen.getByRole("link", { name: englishCopy["record.assign.action"] }),
    );
  expect(settle).not.toHaveBeenCalled();
});
