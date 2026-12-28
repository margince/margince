// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { pickOption } from "../../design-system/select-testing";
import { en as englishCopy } from "../../i18n/en";
import { project } from "../../testing/projects.fixtures";
import { steppedClock } from "../../testing/steppedclock";
import {
  dealBackend,
  inForm,
  pickCompany,
  render,
} from "./dealproject.testkit";
import { DealsScreen } from "./deals";

// Where a deal meets its project. The picker on the create form posts the
// chosen project's id. The inline "new project" answer is born on the deal's
// company before the deal is. The deal page names its project in a linked
// line. A won deal without one is offered the company's single open project
// once.

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

describe("the deal form's project picker", () => {
  it("posts the picked project's id with the deal", async () => {
    const user = steppedClock();
    const writes = dealBackend({
      projects: [
        project({ id: "pr-1", name: "CRM rollout" }),
        project({ id: "pr-closed", name: "Old one", phase: "closed" }),
        project({ id: "pr-other", name: "Elsewhere", company_id: "o-2" }),
      ],
    });
    render(<DealsScreen />);
    await user.click(await screen.findByTestId("new-record"));
    await user.type(screen.getByLabelText("Deal name *"), "Phase two");
    await pickCompany(user, "Brandt Automotive");
    // Only the chosen company's open projects are offered.
    await user.click(screen.getByLabelText("Project"));
    expect(screen.queryByRole("option", { name: /Old one/ })).toBeNull();
    expect(screen.queryByRole("option", { name: "Elsewhere" })).toBeNull();
    await user.click(screen.getByRole("option", { name: "CRM rollout" }));
    await user.click(screen.getByRole("button", { name: "Create" }));

    await waitFor(() =>
      expect(writes.some((write) => write.url.endsWith("/deals"))).toBe(true),
    );
    const posted = writes.find((write) => write.url.endsWith("/deals"));
    expect(posted?.body).toMatchObject({
      name: "Phase two",
      company_id: "o-1",
      project_id: "pr-1",
    });
    expect(writes.some((write) => write.url.endsWith("/projects"))).toBe(false);
  });

  it("starts a new project on the deal's company before the deal is born", async () => {
    const user = steppedClock();
    const writes = dealBackend({ projects: [] });
    render(<DealsScreen />);
    await user.click(await screen.findByTestId("new-record"));
    await user.type(screen.getByLabelText("Deal name *"), "Phase two");
    await pickCompany(user, "Brandt Automotive");
    await pickOption(user, screen.getByLabelText("Project"), "New project…");
    await user.type(screen.getByLabelText("Project name *"), "Born here");
    // No key field here either: the server mints one from the name.
    expect(screen.queryByLabelText("Key")).toBeNull();
    await user.click(screen.getByRole("button", { name: "Create" }));

    await waitFor(() => expect(writes).toHaveLength(2));
    expect(writes[0]).toMatchObject({
      method: "POST",
      body: {
        name: "Born here",
        company_id: "o-1",
        source: "manual",
      },
    });
    expect(writes[0].url.endsWith("/projects")).toBe(true);
    expect(writes[1].url.endsWith("/deals")).toBe(true);
    expect(writes[1].body).toMatchObject({ project_id: "pr-born" });
  });

  // An agent seat is never offered: the server refuses one as an owner.
  it("starts the new project owned by the colleague picked as its owner", async () => {
    const user = steppedClock();
    const writes = dealBackend({
      projects: [],
      users: [
        { id: "u-42", display_name: "Jane Doe", is_agent: false },
        { id: "agent-1", display_name: "Runner Bot", is_agent: true },
      ],
    });
    render(<DealsScreen />);
    await user.click(await screen.findByTestId("new-record"));
    await user.type(screen.getByLabelText("Deal name *"), "Phase two");
    await pickCompany(user, "Brandt Automotive");
    await pickOption(user, screen.getByLabelText("Project"), "New project…");
    await user.type(screen.getByLabelText("Project name *"), "Born here");
    await user.click(
      inForm().getByLabelText(englishCopy["deal.newProjectOwner"]),
    );
    await screen.findByRole("option", { name: "Jane Doe" });
    expect(screen.queryByRole("option", { name: "Runner Bot" })).toBeNull();
    await user.click(screen.getByRole("option", { name: "Jane Doe" }));
    await user.click(screen.getByRole("button", { name: "Create" }));

    await waitFor(() => expect(writes).toHaveLength(2));
    expect(writes[0].body).toMatchObject({ owner_id: "u-42" });
  });

  // The case the create form could not serve at all, and the reason
  // `optionsFor` was not enough. The newly chosen company is on the project as
  // a partner, so nothing on a project row says it belongs. Filtering a fetched
  // page in the browser can only match the anchor. The answer has to come from
  // a re-read that the form's own answers drive.
  it("repopulates the picker from the server when the form names a different company", async () => {
    const user = steppedClock();
    dealBackend({
      projects: [
        project({ id: "pr-1", name: "CRM rollout" }),
        // Anchored at a THIRD company. Nothing on this row names o-2.
        project({
          id: "pr-joint",
          name: "Joint rollout",
          company_id: "o-customer",
        }),
      ],
      projectCompanies: { "pr-1": ["o-1"], "pr-joint": ["o-customer", "o-2"] },
      companies: [
        { id: "o-1", display_name: "Brandt Automotive" },
        { id: "o-2", display_name: "Other GmbH" },
      ],
    });
    render(<DealsScreen />);
    await user.click(await screen.findByTestId("new-record"));
    await pickCompany(user, "Brandt Automotive");
    await user.click(screen.getByLabelText("Project"));
    expect(screen.getByRole("option", { name: "CRM rollout" })).toBeTruthy();
    expect(screen.queryByRole("option", { name: "Joint rollout" })).toBeNull();
    await user.keyboard("{Escape}");

    // The reader changes their mind mid-form. The picker used to go empty here
    // and stay empty until the deal was saved and reopened.
    await pickCompany(user, "Other GmbH");
    await user.click(screen.getByLabelText("Project"));
    await waitFor(() =>
      expect(
        screen.getByRole("option", { name: "Joint rollout" }),
      ).toBeTruthy(),
    );
    expect(screen.queryByRole("option", { name: "CRM rollout" })).toBeNull();
  });

  it("holds the picker until a company is chosen, and drops a pick the new company does not own", async () => {
    const user = steppedClock();
    dealBackend({
      projects: [
        project({ id: "pr-1", name: "CRM rollout" }),
        project({ id: "pr-other", name: "Elsewhere", company_id: "o-2" }),
      ],
      companies: [
        { id: "o-1", display_name: "Brandt Automotive" },
        { id: "o-2", display_name: "Other GmbH" },
      ],
    });
    render(<DealsScreen />);
    await user.click(await screen.findByTestId("new-record"));
    const picker = screen.getByLabelText("Project");
    expect(
      picker.hasAttribute("disabled") ||
        picker.getAttribute("aria-disabled") === "true",
    ).toBe(true);

    await pickCompany(user, "Brandt Automotive");
    await pickOption(user, screen.getByLabelText("Project"), "CRM rollout");
    expect(screen.getByLabelText("Project").textContent).toContain(
      "CRM rollout",
    );

    await pickCompany(user, "Other GmbH");
    expect(screen.getByLabelText("Project").textContent).not.toContain(
      "CRM rollout",
    );
    await user.click(screen.getByLabelText("Project"));
    expect(screen.getByRole("option", { name: "Elsewhere" })).toBeTruthy();
    expect(screen.queryByRole("option", { name: "CRM rollout" })).toBeNull();
  });
});

describe("the deal form's company picker", () => {
  it("finds a company past the first page by name and posts it with the deal", async () => {
    const user = steppedClock();
    const writes = dealBackend({
      farCompanies: [{ id: "o-77", display_name: "Wendt Logistik" }],
    });
    render(<DealsScreen />);
    await user.click(await screen.findByTestId("new-record"));
    await user.type(screen.getByLabelText("Deal name *"), "Phase two");
    await pickCompany(user, "Wendt Logistik");
    expect(inForm().getByDisplayValue("Wendt Logistik")).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Create" }));

    await waitFor(() =>
      expect(writes.some((write) => write.url.endsWith("/deals"))).toBe(true),
    );
    const posted = writes.find((write) => write.url.endsWith("/deals"));
    expect(posted?.body).toMatchObject({ company_id: "o-77" });
  });
});
