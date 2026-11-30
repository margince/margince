// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

// Pressing the create-task move writes the task the server prepared, then names
// it with the way into it, or says why the write was refused.

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import { en as englishCopy } from "../../i18n/en";
import { DEAL, mountMove } from "./movebutton.testkit";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const create = (taskAnswer: Response) =>
  mountMove(
    {
      action: "create_task",
      arguments: { subject: "Send the revised offer", deal_id: DEAL },
    },
    { allow: ["read", "create", "update"], taskAnswer },
  );

const press = async () =>
  userEvent.click(
    await screen.findByRole("button", {
      name: englishCopy["deal360.createTask"],
    }),
  );

it("names the task it wrote, offers the way into it and stops offering to create", async () => {
  create(
    Response.json(
      { id: "task-9", subject: "Send the revised offer", deal_id: DEAL },
      { status: 201 },
    ),
  );
  await press();
  expect(await screen.findByRole("status")).toHaveTextContent(
    englishCopy["deal360.followUpCreated"],
  );
  expect(screen.getByRole("button", { name: "Open task" })).toBeVisible();
  expect(
    screen.queryByRole("button", { name: englishCopy["deal360.createTask"] }),
  ).toBeNull();
});

it("says what the server refused the task write for, and keeps the button", async () => {
  create(
    Response.json(
      {
        type: "about:blank",
        title: "Task refused",
        status: 422,
        detail: "The deal this task names is archived.",
      },
      { status: 422 },
    ),
  );
  await press();
  expect(await screen.findByRole("alert")).toHaveTextContent(
    "The deal this task names is archived.",
  );
  expect(
    screen.getByRole("button", { name: englishCopy["deal360.createTask"] }),
  ).toBeEnabled();
});
