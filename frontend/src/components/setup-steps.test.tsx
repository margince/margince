// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import type { SetupStep } from "../lib/setup-checklist";
import { SetupSteps } from "./setup-steps";

function calendarStep(fields: Pick<SetupStep, "page" | "blocked" | "reason">) {
  const step: SetupStep = {
    id: "connect",
    state: "current",
    later: false,
    account: null,
    connect: { part: "calendar", withCalendar: true },
    ...fields,
  };
  return step;
}

afterEach(cleanup);

it("sends the reader who sets up the company app to its page", async () => {
  globalThis.location.hash = "#/home";
  render(
    <LocaleProvider initial="en">
      <SetupSteps
        steps={[
          calendarStep({
            page: "authentication",
            blocked: false,
            reason: "registerApp",
          }),
        ]}
      />
    </LocaleProvider>,
  );

  expect(
    screen.getByText(englishCopy["setup.caption.registerApp"]),
  ).toBeTruthy();
  await userEvent.click(screen.getByRole("button", { name: "Set up app" }));
  expect(globalThis.location.hash).toBe("#/settings/authentication/apps");
});

it("offers no action to a reader who waits on an administrator", () => {
  render(
    <LocaleProvider initial="en">
      <SetupSteps
        steps={[
          calendarStep({
            page: "connections",
            blocked: true,
            reason: "waitsAdmin",
          }),
        ]}
      />
    </LocaleProvider>,
  );

  expect(
    screen.getByText(englishCopy["setup.caption.waitsAdmin"]),
  ).toBeTruthy();
  expect(screen.queryByRole("button")).toBeNull();
});

it("names mail and calendar as one step, and acts on the half still open", () => {
  render(
    <LocaleProvider initial="en">
      <SetupSteps
        steps={[
          calendarStep({ page: "connections", blocked: false, reason: null }),
          {
            ...calendarStep({
              page: "connections",
              blocked: false,
              reason: null,
            }),
            id: "connect",
            connect: { part: "mail", withCalendar: false },
            state: "open",
          },
        ]}
      />
    </LocaleProvider>,
  );

  const [both, mailOnly] = screen.getAllByRole("listitem");
  expect(both.textContent).toContain(englishCopy["setup.step.connect"]);
  expect(both.textContent).toContain(englishCopy["setup.caption.calendar"]);
  screen.getByRole("button", { name: englishCopy["setup.action.calendar"] });
  expect(mailOnly.textContent).toContain(englishCopy["setup.step.mail"]);
  screen.getByRole("button", { name: englishCopy["setup.action.mail"] });
});

it("draws the language and time zone step with its title and no caption", () => {
  const region: SetupStep = {
    id: "region",
    state: "current",
    later: false,
    account: null,
    page: "account",
    blocked: false,
    reason: null,
  };
  render(
    <LocaleProvider initial="en">
      <SetupSteps steps={[region]} />
    </LocaleProvider>,
  );

  expect(
    screen.getByText(englishCopy["setup.step.region"], { exact: false }),
  ).toBeTruthy();
  expect(
    screen.queryByText("Screens, times and bookings follow them."),
  ).toBeNull();
  expect(document.querySelector(".checklist-step .t-caption")).toBeNull();
});
