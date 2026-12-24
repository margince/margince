/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { type ComponentProps, useState } from "react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../../testing/story-utils";
import { DestinationFields, FormOwnerCell } from "./webformowner";

const NAMES = {
  "u-anna": "Anna Weber",
  "u-tom": "Tom Becker",
  "u-rita": "Rita Santos",
  "u-mia": "Mia Keller",
};

afterEach(cleanup);

beforeEach(() => {
  const colleagues = Object.entries(NAMES).map(([id, display_name]) => ({
    id,
    display_name,
    email: `${id}@company.example`,
    status: "active",
    is_agent: false,
    departed: false,
  }));
  installFetchStub({
    "GET /users": () =>
      jsonResponse({
        data: colleagues,
        page: { next_cursor: null, has_more: false },
      }),
    "GET /teams": () =>
      jsonResponse({
        data: [{ id: "t-desk", name: "Front desk" }],
        page: { next_cursor: null, has_more: false },
      }),
    "GET /users/names": () =>
      jsonResponse({
        data: [
          ...colleagues,
          { id: "u-lena", display_name: "Lena Hoffmann", departed: true },
        ],
      }),
  });
});

type Fields = ComponentProps<typeof DestinationFields>;

function Drawer({
  colleagues = [],
  claimTeamId = "",
  notifyOwner = false,
  form,
  errors = new Map(),
}: Partial<Fields["draft"]> & Partial<Pick<Fields, "form" | "errors">>) {
  const [draft, setDraft] = useState({ colleagues, claimTeamId, notifyOwner });
  return (
    <StoryProviders>
      <DestinationFields
        form={form}
        draft={draft}
        errors={errors}
        onChange={(patch) => setDraft((held) => ({ ...held, ...patch }))}
      />
    </StoryProviders>
  );
}

const notify = () =>
  screen.queryByRole<HTMLInputElement>("checkbox", {
    name: en["webForms.field.notifyOwner"],
  });
const tick = (name: RegExp) => screen.findByRole("checkbox", { name });
const remove = (name: string) =>
  screen.findByRole("button", { name: `Remove ${name}` });
const group = () =>
  screen.getByRole("group", { name: en["webForms.field.owner"] });

describe("who gets a form's new leads", () => {
  it("lets a second colleague join, who are then always told", async () => {
    const user = userEvent.setup();
    render(<Drawer colleagues={["u-anna"]} />);
    expect(await remove("Anna Weber")).toBeTruthy();
    expect(screen.getByText(en["webForms.field.ownerHint"])).toBeTruthy();
    expect(notify()?.checked).toBe(false);

    await user.click(
      screen.getByRole("button", { name: en["webForms.field.claimantsAdd"] }),
    );
    await user.click(await tick(/^Tom Becker/));
    await user.click(screen.getByRole("button", { name: "Done" }));

    expect(await remove("Tom Becker")).toBeTruthy();
    expect(screen.getByText(en["webForms.field.claimantsHint"])).toBeTruthy();
    expect(notify()).toBeNull();
  });

  it("offers no teams", async () => {
    const user = userEvent.setup();
    render(<Drawer />);
    expect(screen.getByText(en["webForms.field.ownerNoneHint"])).toBeTruthy();
    await user.click(
      screen.getByRole("button", { name: en["webForms.field.claimantsAdd"] }),
    );
    await tick(/^Anna Weber/);
    expect(screen.queryByText(/Front desk/)).toBeNull();
  });

  it("keeps the last of several told once they own the leads alone", async () => {
    const user = userEvent.setup();
    render(
      <Drawer
        colleagues={["u-anna", "u-tom"]}
        form={{ claimant_ids: ["u-anna", "u-tom"] }}
      />,
    );
    await user.click(await remove("Tom Becker"));
    expect(notify()?.checked).toBe(true);
  });

  it("leaves the notice off when a second colleague was only tried", async () => {
    const user = userEvent.setup();
    render(<Drawer colleagues={["u-anna"]} form={{ claimant_ids: [] }} />);
    await user.click(
      screen.getByRole("button", { name: en["webForms.field.claimantsAdd"] }),
    );
    await user.click(await tick(/^Tom Becker/));
    await user.click(screen.getByRole("button", { name: "Done" }));
    await user.click(await remove("Tom Becker"));
    expect(notify()?.checked).toBe(false);
  });

  it("names who can no longer take leads and who still can", async () => {
    render(
      <Drawer
        colleagues={["u-anna", "u-lena", "u-rita"]}
        form={{ idle_owner_ids: ["u-lena", "u-rita"] }}
      />,
    );
    expect(await screen.findByText("Lena Hoffmann (left)")).toBeTruthy();
    expect(
      await screen.findByText("Rita Santos (may not edit leads)"),
    ).toBeTruthy();
    expect(
      screen.getByText(
        "Lena Hoffmann and Rita Santos can no longer take new leads. Anna Weber can still keep each lead or assign it to a colleague.",
      ),
    ).toBeTruthy();
  });

  it("reads the hint and a refusal with the field's name", async () => {
    render(
      <Drawer
        colleagues={["u-anna", "u-rita"]}
        errors={new Map([["claimant_ids", "Rita Santos may not edit leads."]])}
      />,
    );
    await remove("Rita Santos");
    const told = (group().getAttribute("aria-describedby") ?? "")
      .split(" ")
      .map((id) => document.getElementById(id)?.textContent);
    expect(told).toEqual([
      en["webForms.field.claimantsHint"],
      "Rita Santos may not edit leads.",
    ]);
  });

  it("keeps several colleagues removable under a handling plan", async () => {
    const user = userEvent.setup();
    render(
      <Drawer
        colleagues={["u-anna", "u-tom"]}
        form={{
          claimant_ids: ["u-anna", "u-tom"],
          handling_automation_id: "p-1",
        }}
      />,
    );
    expect(
      screen.getByText(en["webForms.field.claimantsPlanned"]),
    ).toBeTruthy();
    await user.click(await remove("Tom Becker"));
    expect(screen.queryByText("Tom Becker")).toBeNull();
    expect(notify()?.checked).toBe(false);
  });

  it("keeps the last colleague removable under a handling plan", async () => {
    const user = userEvent.setup();
    render(
      <Drawer
        colleagues={["u-anna"]}
        form={{ owner_id: "u-anna", handling_automation_id: "p-1" }}
      />,
    );
    expect(screen.getByText(en["webForms.field.ownerPlanned"])).toBeTruthy();
    await user.click(await remove("Anna Weber"));
    expect(screen.queryByText("Anna Weber")).toBeNull();
  });

  it("hides the field under a handling plan with nobody to remove", () => {
    render(<Drawer form={{ handling_automation_id: "p-1" }} />);
    expect(
      screen.queryByRole("group", { name: en["webForms.field.owner"] }),
    ).toBeNull();
  });

  it("shows a saved team until colleagues replace it", async () => {
    const user = userEvent.setup();
    render(<Drawer claimTeamId="t-desk" form={{ claim_team_id: "t-desk" }} />);
    expect(await screen.findByText("Front desk (team)")).toBeTruthy();
    expect(notify()).toBeNull();
    await user.click(
      screen.getByRole("button", { name: en["webForms.field.claimantsAdd"] }),
    );
    await user.click(await tick(/^Anna Weber/));
    await user.click(screen.getByRole("button", { name: "Done" }));
    expect(await remove("Anna Weber")).toBeTruthy();
    expect(screen.queryByText("Front desk (team)")).toBeNull();
  });
});

describe("the forms list", () => {
  const cell = (form: ComponentProps<typeof FormOwnerCell>["form"]) =>
    render(
      <StoryProviders>
        <FormOwnerCell form={form} />
      </StoryProviders>,
    );

  it("names two colleagues in full", async () => {
    cell({ claimant_ids: ["u-tom", "u-anna"] });
    expect(await screen.findByText("Tom Becker and Anna Weber")).toBeTruthy();
    expect(screen.getByText(en["webForms.row.claimants_other"])).toBeTruthy();
  });

  it("counts the rest from three on", async () => {
    cell({ claimant_ids: ["u-tom", "u-anna", "u-mia"] });
    expect(await screen.findByText("Tom Becker and 2 more")).toBeTruthy();
  });

  it("says who left beside whoever carries on", async () => {
    cell({ claimant_ids: ["u-tom", "u-lena"], idle_owner_ids: ["u-lena"] });
    expect(await screen.findByText("Tom Becker")).toBeTruthy();
    expect(
      screen.getByText("hands out the leads · Lena Hoffmann left"),
    ).toBeTruthy();
  });

  it("counts everybody while names cannot be read", async () => {
    installFetchStub({
      "GET /users/names": () => jsonResponse({ code: "internal" }, 500),
    });
    cell({ claimant_ids: ["u-tom", "u-anna"] });
    expect(await screen.findByText("2 colleagues")).toBeTruthy();
  });

  it("says so without names when they cannot be read", async () => {
    installFetchStub({
      "GET /users/names": () => jsonResponse({ code: "internal" }, 500),
    });
    cell({
      claimant_ids: ["u-rita", "u-lena"],
      idle_owner_ids: ["u-rita", "u-lena"],
    });
    expect(await screen.findByText(en["webForms.row.nobodyLeft"])).toBeTruthy();
  });

  it("says leads arrive unassigned once nobody can take them", async () => {
    cell({
      claimant_ids: ["u-rita", "u-lena"],
      idle_owner_ids: ["u-rita", "u-lena"],
    });
    expect(
      await screen.findByText(
        "Rita Santos may not edit leads and Lena Hoffmann left, so new leads arrive unassigned",
      ),
    ).toBeTruthy();
  });
});
