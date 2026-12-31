// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { translate } from "../../i18n";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  type RouteMap,
} from "../../testing/story-utils";
import { render } from "./companies.testkit";
import { ProfileChapter } from "./companyprofilechapter";
import {
  profiledCompany,
  profileField,
  profileFields,
  profileRoutes,
} from "./companyprofilechapter.fixtures";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

const FIELDS = `GET /companies/${profiledCompany.id}/profile-fields`;
const LATEST = `GET /companies/${profiledCompany.id}/site-reads/latest`;
const TRIGGERS = en["co.profileField.buying_intents"];
const changeName = (field: string, value: string) =>
  `${translate("en", "inlineChoice.change", { field })} ${value}`;
const addName = (field: string) =>
  translate("en", "co.profile.addField", { field });

function show(over: RouteMap = {}, company = profiledCompany) {
  installFetchStub(profileRoutes(over));
  return render(<ProfileChapter company={company} onOpenReceipt={vi.fn()} />);
}

describe("the fields", () => {
  it("draws the filled ones with their text and gathers the empty ones in one line", async () => {
    show();
    expect(
      await screen.findByText(
        "Depots go electric without a new grid connection.",
      ),
    ).toBeVisible();
    const missing = screen
      .getByText(en["co.profile.notFilled"])
      .closest("div") as HTMLElement;
    expect(
      within(missing)
        .getAllByRole("button")
        .map((add) => add.textContent),
    ).toEqual([
      en["co.profileField.usp"],
      en["co.profileField.sales_motion"],
      en["co.profileField.buying_center"],
      en["co.profileField.desired_outcomes"],
      TRIGGERS,
      en["co.profileField.common_objections"],
    ]);
  });

  it("says the website leaves them out once a read has finished", async () => {
    show({
      [LATEST]: () =>
        jsonResponse({
          read_id: "r-1",
          company_id: profiledCompany.id,
          seed_url: "https://brandt.example",
          status: "done",
          pages: [],
          skipped: [],
          proposal_ids: [],
          created_at: "2026-06-01T08:00:00Z",
        }),
    });
    expect(await screen.findByText(en["co.profile.notOnSite"])).toBeVisible();
  });

  it("offers no editor on an archived company and still names the empty fields", async () => {
    show({}, { ...profiledCompany, archived_at: "2026-07-13T00:00:00Z" });
    expect(await screen.findByText(new RegExp(TRIGGERS))).toBeVisible();
    expect(
      screen.queryByRole("button", { name: addName(TRIGGERS) }),
    ).toBeNull();
    expect(
      screen.queryByRole("button", {
        name: changeName(
          en["co.profileField.value_proposition"],
          "Depots go electric without a new grid connection.",
        ),
      }),
    ).toBeNull();
  });

  it.each([
    ["offers to read the website", "https://www.brandt.example", 1],
    ["offers no read without a website", null, 0],
  ])("%s when nothing is filled", async (_name, website_url, verbs) => {
    show(
      { [FIELDS]: () => jsonResponse({ data: [] }) },
      { ...profiledCompany, description: null, website_url },
    );
    expect(await screen.findByText(en["co.profile.empty"])).toBeVisible();
    expect(
      screen.queryAllByRole("button", { name: en["ob.gate.submit"] }),
    ).toHaveLength(verbs);
    expect(
      screen.queryByRole("heading", { name: en["co.profile.sells"] }),
    ).toBeNull();
  });

  it("reports a failed read rather than an empty profile", async () => {
    show({ [FIELDS]: () => jsonResponse({ title: "no", status: 500 }, 500) });
    expect(await screen.findByRole("alert")).toBeVisible();
    expect(screen.queryByText(en["co.profile.empty"])).toBeNull();
  });
});

describe("changing one", () => {
  type ProfileField = components["schemas"]["CompanyProfileField"];

  function serveWrites() {
    const stored = new Map(profileFields.map((one) => [one.field, one]));
    const writes: unknown[] = [];
    const patch = (field: ProfileField["field"]) => (body: unknown) => {
      writes.push(body);
      const { value } = body as { value: string };
      stored.set(field, profileField(field, value));
      return jsonResponse({});
    };
    const at = (field: string) =>
      `PATCH /companies/${profiledCompany.id}/profile-fields/${field}`;
    show({
      [FIELDS]: () => jsonResponse({ data: [...stored.values()] }),
      [at("buying_intents")]: patch("buying_intents"),
      [at("icp")]: patch("icp"),
    });
    return writes;
  }

  it("moves a field added from the line into the columns, and focus with it", async () => {
    const user = userEvent.setup();
    const writes = serveWrites();
    await user.click(
      await screen.findByRole("button", { name: addName(TRIGGERS) }),
    );
    const dialog = await screen.findByRole("dialog", { name: TRIGGERS });
    await user.type(within(dialog).getByRole("textbox"), "A new depot opens.");
    await user.click(
      within(dialog).getByRole("button", { name: en["record.save"] }),
    );

    const change = await screen.findByRole("button", {
      name: changeName(TRIGGERS, "A new depot opens."),
    });
    await waitFor(() => expect(change).toHaveFocus());
    expect(writes).toEqual([{ value: "A new depot opens." }]);
    expect(
      screen.queryByRole("button", { name: addName(TRIGGERS) }),
    ).toBeNull();
  });

  it("gives focus back to the add button when the reader cancels", async () => {
    const user = userEvent.setup();
    const writes = serveWrites();
    const add = await screen.findByRole("button", { name: addName(TRIGGERS) });
    await user.click(add);
    await user.click(
      await screen.findByRole("button", { name: en["create.cancel"] }),
    );
    await waitFor(() => expect(add).toHaveFocus());
    expect(writes).toEqual([]);
  });

  it("opens a filled field on its stored text", async () => {
    const user = userEvent.setup();
    const writes = serveWrites();
    const icp = en["co.profileField.icp"];
    const stored = "Haulage companies and city fleets with 50 to 500 vehicles.";
    await user.click(
      await screen.findByRole("button", { name: changeName(icp, stored) }),
    );
    const input = await screen.findByRole("textbox");
    expect(input).toHaveValue(stored);
    await user.clear(input);
    await user.type(input, "City fleets.");
    await user.click(screen.getByRole("button", { name: en["record.save"] }));
    expect(await screen.findByText("City fleets.")).toBeVisible();
    expect(writes).toEqual([{ value: "City fleets." }]);
  });
});
