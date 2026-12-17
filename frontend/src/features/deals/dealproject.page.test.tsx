// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { cleanup, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { pickOption } from "../../design-system/select-testing";
import { en as englishCopy } from "../../i18n/en";
import { jsonResponse } from "../../testing/company.fixtures";
import { project } from "../../testing/projects.fixtures";
import { dealProjectFields } from "./dealproject";
import {
  confirmDelivery,
  deal,
  dealBackend,
  inForm,
  openHistory,
  overviewDrawn,
  projectsReadSettled,
  render,
} from "./dealproject.testkit";
import { DealScreen } from "./deals";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
  window.location.hash = "";
});

describe("the deal page", () => {
  it("names the deal's project in a line linking to the project page", async () => {
    dealBackend({
      deals: [deal({ project_id: "pr-1" })],
      projects: [project({ id: "pr-1", name: "CRM rollout" })],
    });
    render(<DealScreen id="d1" />);
    const line = await screen.findByTestId("deal-project");
    await waitFor(() => expect(line.textContent).toBe("CRM rollout"));
    expect(line.getAttribute("href")).toBe("/#/projects/pr-1");
  });

  it("says a withheld project is withheld rather than drawing no line at all", async () => {
    // A withheld project is null with the field named in `masked_fields`.
    // Drawing nothing on a null id would read like a deal with no project. The
    // mask says there is one, with no link, because there is no id to send
    // anybody to.
    dealBackend({
      deals: [deal({ project_id: null, masked_fields: ["project_id"] })],
      projects: [project({ id: "pr-1", name: "CRM rollout" })],
    });
    render(<DealScreen id="d1" />);
    await screen.findByRole("heading", { name: "Fleet retrofit" });
    expect(
      await screen.findByLabelText(englishCopy["rbac.masked"]),
    ).toBeTruthy();
    expect(screen.queryByText("CRM rollout")).toBeNull();
  });

  it("offers a won deal with no project the company's one open project, and attaches it", async () => {
    const user = userEvent.setup();
    const writes = dealBackend({
      deals: [deal({ status: "won", stage_id: "s3", project_id: null })],
      projects: [project({ id: "pr-1", name: "CRM rollout", version: 3 })],
    });
    render(<DealScreen id="d1" />);
    await overviewDrawn();
    const start = await screen.findByTestId("deal-start-delivery");
    expect(
      screen.getByText(/Attach it to CRM rollout and move the project/),
    ).toBeTruthy();
    await user.click(start);
    expect(writes).toHaveLength(0);
    await confirmDelivery(user);
    await waitFor(() => expect(writes).toHaveLength(2));
    expect(writes[0]).toMatchObject({
      method: "PATCH",
      body: { project_id: "pr-1" },
      ifMatch: "7",
    });
    expect(writes[0].url.endsWith("/deals/d1")).toBe(true);
    expect(writes[1]).toMatchObject({
      method: "POST",
      body: { to_phase: "delivering", reason: null },
      ifMatch: "3",
    });
    expect(writes[1].url.endsWith("/projects/pr-1/advance")).toBe(true);
    await waitFor(() => expect(window.location.hash).toBe("#/projects/pr-1"));
  });

  it("makes no offer when the project is withheld or the deal is archived", async () => {
    dealBackend({
      deals: [
        deal({
          status: "won",
          stage_id: "s3",
          project_id: null,
          masked_fields: ["project_id"],
        }),
      ],
      projects: [project({ id: "pr-1", name: "CRM rollout" })],
    });
    render(<DealScreen id="d1" />);
    await overviewDrawn();
    expect(screen.queryByTestId("deal-start-delivery")).toBeNull();
    cleanup();

    dealBackend({
      deals: [
        deal({
          status: "won",
          stage_id: "s3",
          project_id: null,
          archived_at: "2026-07-01T09:00:00Z",
        }),
      ],
      projects: [project({ id: "pr-1", name: "CRM rollout" })],
    });
    render(<DealScreen id="d1" />);
    await overviewDrawn();
    expect(screen.queryByTestId("deal-start-delivery")).toBeNull();
  });

  it("after a failed advance, re-reads both records and offers only the advance", async () => {
    const user = userEvent.setup();
    let advances = 0;
    const writes = dealBackend({
      deals: [deal({ status: "won", stage_id: "s3", project_id: null })],
      projects: [project({ id: "pr-1", name: "CRM rollout", version: 3 })],
      onAdvance: () => {
        advances += 1;
        return advances === 1
          ? jsonResponse({ title: "version skew", code: "version_skew" }, 409)
          : null;
      },
      afterPatch: (row) => ({ ...row, project_id: "pr-1", version: 8 }),
    });
    render(<DealScreen id="d1" />);
    await overviewDrawn();
    await user.click(await screen.findByTestId("deal-start-delivery"));
    await confirmDelivery(user);
    // The PATCH landed, the advance did not: the deal re-reads as attached,
    // and the offer now says only the project is still owed.
    expect(
      await screen.findByText(/attached to CRM rollout, but the project/),
    ).toBeTruthy();
    await user.click(screen.getByTestId("deal-start-delivery"));
    await confirmDelivery(user);
    await waitFor(() => expect(advances).toBe(2));
    // One PATCH in total: the retry never attaches a second time.
    expect(writes.filter((write) => write.method === "PATCH")).toHaveLength(1);
  });

  it("draws the delivery offer once, on the Overview and not on History", async () => {
    dealBackend({
      deals: [deal({ status: "won", stage_id: "s3", project_id: null })],
      projects: [project({ id: "pr-1", name: "CRM rollout" })],
    });
    render(<DealScreen id="d1" />);
    expect(await screen.findAllByTestId("deal-start-delivery")).toHaveLength(1);
    await openHistory();
    await waitFor(() =>
      expect(screen.queryByTestId("deal-start-delivery")).toBeNull(),
    );
  });

  it("asks which of the company's several projects the deal belongs to", async () => {
    const user = userEvent.setup();
    const writes = dealBackend({
      deals: [deal({ status: "won", stage_id: "s3", project_id: null })],
      projects: [
        project({ id: "pr-1", name: "One", version: 3 }),
        project({ id: "pr-2", name: "Two", version: 4 }),
      ],
    });
    render(<DealScreen id="d1" />);
    await overviewDrawn();
    expect(
      await screen.findByText(/Pick the project to deliver it in/),
    ).toBeTruthy();
    expect(screen.queryByTestId("deal-start-delivery")).toBeNull();
    await pickOption(
      user,
      await screen.findByRole("combobox", { name: "Project" }),
      "Two",
    );
    await user.click(await screen.findByTestId("deal-start-delivery"));
    await confirmDelivery(user);
    await waitFor(() => expect(writes).toHaveLength(2));
    expect(writes[0]).toMatchObject({ body: { project_id: "pr-2" } });
    expect(writes[1].url.endsWith("/projects/pr-2/advance")).toBe(true);
  });

  it("keeps the project picker after a pick, so the reader can change it", async () => {
    const user = userEvent.setup();
    const writes = dealBackend({
      deals: [deal({ status: "won", stage_id: "s3", project_id: null })],
      projects: [
        project({ id: "pr-1", name: "One", version: 3 }),
        project({ id: "pr-2", name: "Two", version: 4 }),
      ],
    });
    render(<DealScreen id="d1" />);
    await overviewDrawn();
    const picker = await screen.findByRole("combobox", { name: "Project" });
    await pickOption(user, picker, "One");
    await screen.findByText(/Attach it to One/);
    await pickOption(
      user,
      screen.getByRole("combobox", { name: "Project" }),
      "Two",
    );
    await user.click(await screen.findByTestId("deal-start-delivery"));
    await confirmDelivery(user);
    await waitFor(() => expect(writes).toHaveLength(2));
    expect(writes[0]).toMatchObject({ body: { project_id: "pr-2" } });
  });

  it("offers no new project in the choice when the reader may not create one", async () => {
    dealBackend({
      deals: [deal({ status: "won", stage_id: "s3", project_id: null })],
      projects: [
        project({ id: "pr-1", name: "One" }),
        project({ id: "pr-2", name: "Two" }),
      ],
      allow: { deal: ["read", "update"], project: ["read", "update"] },
    });
    render(<DealScreen id="d1" />);
    await overviewDrawn();
    expect(
      await screen.findByText(englishCopy["deal.startDeliveryChooseNoRight"]),
    ).toBeTruthy();
    expect(screen.queryByText(/or start a new one/)).toBeNull();
  });

  it("starts a new project for the deal when the company has none", async () => {
    const user = userEvent.setup();
    const writes = dealBackend({
      deals: [
        deal({
          status: "won",
          stage_id: "s3",
          project_id: null,
          owner_id: "u-other",
        }),
      ],
      projects: [],
      users: [
        { id: "u-me", display_name: "Rita Rep", is_agent: false },
        { id: "u-other", display_name: "Olaf Owner", is_agent: false },
      ],
    });
    render(<DealScreen id="d1" />);
    await overviewDrawn();
    expect(await screen.findByText(/company has no live project/)).toBeTruthy();
    await user.click(await screen.findByTestId("deal-start-delivery"));
    await screen.findByRole("dialog");
    const dialog = inForm();
    expect(
      (
        dialog.getByRole("textbox", {
          name: new RegExp(englishCopy["project.name"]),
        }) as HTMLInputElement
      ).value,
    ).toBe("Fleet retrofit");
    await user.click(dialog.getByRole("button", { name: "Create" }));
    await waitFor(() => expect(writes).toHaveLength(1));
    expect(writes[0].method).toBe("POST");
    expect(writes[0].url.endsWith("/projects")).toBe(true);
    expect(writes[0].body).toMatchObject({
      name: "Fleet retrofit",
      company_id: "o-1",
      owner_id: "u-other",
      phase: "delivering",
      deal_id: "d1",
    });
    await waitFor(() =>
      expect(window.location.hash).toBe("#/projects/pr-born"),
    );
  });

  it("starts a new project from the several-projects choice", async () => {
    const user = userEvent.setup();
    dealBackend({
      deals: [deal({ status: "won", stage_id: "s3", project_id: null })],
      projects: [
        project({ id: "pr-1", name: "One" }),
        project({ id: "pr-2", name: "Two" }),
      ],
    });
    render(<DealScreen id="d1" />);
    await overviewDrawn();
    await screen.findByText(/Pick the project to deliver it in/);
    await pickOption(
      user,
      await screen.findByRole("combobox", { name: "Project" }),
      "New project",
    );
    await user.click(await screen.findByTestId("deal-start-delivery"));
    await screen.findByRole("dialog");
    expect(
      (
        inForm().getByRole("textbox", {
          name: new RegExp(englishCopy["project.name"]),
        }) as HTMLInputElement
      ).value,
    ).toBe("Fleet retrofit");
  });

  it("makes no offer while the project list was cut short, even with closed projects first", async () => {
    dealBackend({
      deals: [deal({ status: "won", stage_id: "s3", project_id: null })],
      projects: [project({ id: "pr-old", name: "Old", phase: "closed" })],
      projectsHasMore: true,
    });
    const { client } = render(<DealScreen id="d1" />);
    await overviewDrawn();
    await projectsReadSettled(client);
    expect(screen.queryByText(/company has no live project/)).toBeNull();
    expect(screen.queryByTestId("deal-start-delivery")).toBeNull();
  });

  it("offers nothing over a readable project the reader may not write", async () => {
    dealBackend({
      deals: [deal({ status: "won", stage_id: "s3", project_id: null })],
      projects: [project({ id: "pr-1", name: "Locked", writable: false })],
    });
    const { client } = render(<DealScreen id="d1" />);
    await overviewDrawn();
    await projectsReadSettled(client);
    expect(screen.queryByTestId("deal-start-delivery")).toBeNull();
    expect(screen.queryByText(/company has no live project/)).toBeNull();
  });

  it("lists only the writable projects among several", async () => {
    const user = userEvent.setup();
    dealBackend({
      deals: [deal({ status: "won", stage_id: "s3", project_id: null })],
      projects: [
        project({ id: "pr-1", name: "Locked", writable: false }),
        project({ id: "pr-2", name: "Mine" }),
        project({ id: "pr-3", name: "Also mine" }),
      ],
    });
    render(<DealScreen id="d1" />);
    await overviewDrawn();
    await user.click(await screen.findByRole("combobox", { name: "Project" }));
    const names = (await screen.findAllByRole("option")).map(
      (option) => option.textContent,
    );
    expect(names).toEqual(["Mine", "Also mine", "New project"]);
  });

  it("does not shortcut to the one writable project when others are readable", async () => {
    dealBackend({
      deals: [deal({ status: "won", stage_id: "s3", project_id: null })],
      projects: [
        project({ id: "pr-1", name: "Locked", writable: false }),
        project({ id: "pr-2", name: "Mine" }),
      ],
    });
    render(<DealScreen id="d1" />);
    await overviewDrawn();
    expect(
      await screen.findByText(/Pick the project to deliver it in/),
    ).toBeTruthy();
  });

  it("names who can start delivery when the reader may not create projects", async () => {
    dealBackend({
      deals: [deal({ status: "won", stage_id: "s3", project_id: null })],
      projects: [],
      allow: { deal: ["read", "update"], project: ["read"] },
    });
    render(<DealScreen id="d1" />);
    await overviewDrawn();
    expect(
      await screen.findByText(/Someone who may create projects/),
    ).toBeTruthy();
    expect(screen.queryByTestId("deal-start-delivery")).toBeNull();
  });

  it("makes no offer to a reader who may not edit the deal", async () => {
    dealBackend({
      deals: [
        deal({
          status: "won",
          stage_id: "s3",
          project_id: null,
          writable: false,
        }),
      ],
      projects: [],
    });
    render(<DealScreen id="d1" />);
    await overviewDrawn();
    expect(screen.queryByText(/company has no live project/)).toBeNull();
    expect(screen.queryByTestId("deal-start-delivery")).toBeNull();
  });

  it("says nothing about projects while the read is in flight or after it failed", async () => {
    dealBackend({
      deals: [deal({ status: "won", stage_id: "s3", project_id: null })],
      projectsRead: "hangs",
    });
    render(<DealScreen id="d1" />);
    await overviewDrawn();
    expect(screen.queryByText(/company has no live project/)).toBeNull();
    cleanup();

    dealBackend({
      deals: [deal({ status: "won", stage_id: "s3", project_id: null })],
      projectsRead: "fails",
    });
    const { client } = render(<DealScreen id="d1" />);
    await overviewDrawn();
    await projectsReadSettled(client);
    expect(screen.queryByText(/company has no live project/)).toBeNull();
    expect(screen.queryByTestId("deal-start-delivery")).toBeNull();
  });

  // Many projects exist, yet editing a deal offers only "New project…".
  //
  // The picker used to fetch every project and filter on company_id, which
  // names a project's customer. A deal on a company that is on the project as
  // a partner matched nothing, so the list came back empty.
  //
  // Both forms now ask the server for one company's projects. The server
  // matches any of a project's companies, and the answer names the company it
  // was asked about. That stops a second filter here from undoing the answer.
  // The create form follows the answers the open form publishes
  // (CreateAction's onValuesChange), which a pure `optionsFor` cannot do.
  it("does not re-filter a list the server already narrowed to one company", () => {
    const partnerProject = project({
      id: "pr-1",
      name: "Joint rollout",
      // The CUSTOMER is a different company: this deal's company is on the
      // project as a partner, which company_id cannot say.
      company_id: "o-customer",
    });
    const t = (key: string) => key;

    const narrowed = dealProjectFields(
      t,
      [partnerProject],
      undefined,
      "o-partner",
    );
    const asked = narrowed.find((field) => field.key === "project_id");
    expect(
      asked?.optionsFor?.({ company_id: "o-partner" }).map((o) => o.label),
    ).toContain("Joint rollout");

    // A list read for no company answers about no company. That is the state
    // before the form has named one, and not a list to filter. A project row
    // cannot support that filter. company_id names only the customer, so
    // filtering on it hides every project this company is on as a partner.
    // That is the defect above in the other direction.
    const unread = dealProjectFields(t, [partnerProject]);
    const client = unread.find((field) => field.key === "project_id");
    expect(
      client?.optionsFor?.({ company_id: "o-partner" }).map((o) => o.label),
    ).not.toContain("Joint rollout");
  });

  it("offers nothing once the form names a company the list was not read for", () => {
    const partnerProject = project({
      id: "pr-1",
      name: "Joint rollout",
      company_id: "o-customer",
    });
    const t = (key: string) => key;
    // The list was read for o-partner; the reader has since changed the form's
    // company to o-other and the read for it is still in flight. Nothing on a
    // project row says whether o-other is on this project, so the only
    // correct answer for that moment is none. Offering the old company's projects lets
    // a save carry a pairing the server refuses
    // (deal_project_same_company, 422).
    const fields = dealProjectFields(
      t,
      [partnerProject],
      { id: "pr-1", label: "Joint rollout" },
      "o-partner",
    );
    const asked = fields.find((field) => field.key === "project_id");
    const labels = asked
      ?.optionsFor?.({ company_id: "o-other" })
      .map((o) => o.label);
    expect(labels).not.toContain("Joint rollout");
    // The current-project fallback is withdrawn too, so `submittedValues`
    // blanks it rather than carrying it into the new company.
    expect(labels).toEqual(["deal.projectNew"]);

    // Same list, same company it was read for: still offered.
    const same = asked?.optionsFor?.({ company_id: "o-partner" });
    expect(same?.map((o) => o.label)).toContain("Joint rollout");
  });
});
