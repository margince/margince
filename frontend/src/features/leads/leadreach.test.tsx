/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import type { components } from "../../api/schema";
import { RecordDetails } from "../../design-system/recorddetails";
import { useT } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { installFetchStub, StoryProviders } from "../../testing/story-utils";
import { EmailValue, reachRows } from "./leadreach";
import { lead as testLead } from "./leads.testkit";

afterEach(cleanup);

type Lead = components["schemas"]["Lead"];

const lead: Lead = { ...testLead, phone: "+49 30 1234567" };

function ReachRows({ shown }: Readonly<{ shown: Lead }>) {
  const t = useT();
  const rows = reachRows(shown, t, {
    email: <EmailValue lead={shown} />,
    phone: <span>{shown.phone}</span>,
  });
  return <RecordDetails sections={[{ key: "reach", label: "Reach", rows }]} />;
}

function reach(shown: Lead) {
  installFetchStub({});
  render(
    <StoryProviders>
      <ReachRows shown={shown} />
    </StoryProviders>,
  );
}

const showEmpty = async () =>
  userEvent.click(
    await screen.findByRole("button", { name: /^Show \d+ empty fields?$/ }),
  );

it("shows the address as a link with its copy glyph, and the number, with nothing unset", async () => {
  reach(lead);
  expect(
    await screen.findByRole("link", { name: "jonas@nordwind.example" }),
  ).toBeVisible();
  expect(
    screen.getByRole("button", { name: englishCopy["contactLink.copyEmail"] }),
  ).toBeVisible();
  expect(screen.getByText("+49 30 1234567")).toBeVisible();
  expect(screen.queryByText("Not set")).toBeNull();
});

it("keeps a long address whole in its link", async () => {
  const email = "jonas.petersen.logistik@nordwind-logistik.example";
  reach({ ...lead, email });
  expect(await screen.findByRole("link", { name: email })).toBeVisible();
  expect(screen.getByText("+49 30 1234567")).toBeVisible();
});

it("folds an unset address under the empty-fields toggle and reads it Not set there", async () => {
  reach({ ...lead, email: undefined });
  expect(await screen.findByText("+49 30 1234567")).toBeVisible();
  await showEmpty();
  expect(await screen.findByText("Not set")).toBeVisible();
});

it("folds both rows under the empty-fields toggle when neither is set", async () => {
  reach({ ...lead, email: undefined, phone: undefined });
  await showEmpty();
  expect(await screen.findAllByText("Not set")).toHaveLength(2);
  expect(screen.getByText("Email")).toBeVisible();
  expect(screen.getByText("Phone")).toBeVisible();
});
