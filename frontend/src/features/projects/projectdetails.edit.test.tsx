/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import {
  cleanup,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it } from "vitest";
import type { Project } from "../../components/projectform";
import { en } from "../../i18n/en";
import { project, project360 } from "../../testing/projects.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ProjectDetails } from "./projectdetails";

const TEAM_SECTION = en["record.details.team"];

// Each details section offers one Edit, whose dialog holds that section's
// fields and saves through the project's one record write.

afterEach(cleanup);

type Sent = Readonly<{ body: unknown; ifMatch: string | null }>;

function mount(
  grant: ("read" | "update")[],
  current: Project = project({
    description: "Old words",
    target_end_date: "2026-12-01",
  }),
) {
  const sent: Sent[] = [];
  const bodies: unknown[] = [];
  installFetchStub({
    "GET /me": meRoute({ project: grant }, { seat: "full" }),
    "GET /users": () => jsonResponse({ data: [], page: { has_more: false } }),
    "PATCH /projects/pr-1": (body) => {
      bodies.push(body);
      return jsonResponse({ ...current, version: 4 });
    },
  });
  const stubbed = globalThis.fetch;
  const tap: typeof fetch = async (input, init) => {
    const answer = await stubbed(input, init);
    if (input instanceof Request && input.method === "PATCH") {
      sent.push({
        body: bodies.at(-1),
        ifMatch: input.headers.get("If-Match"),
      });
    }
    return answer;
  };
  globalThis.fetch = tap;
  render(
    <StoryProviders>
      <ProjectDetails view={project360({ project: current })} />
    </StoryProviders>,
  );
  return sent;
}

it("offers one Edit per section, and rests every value as a reading", async () => {
  mount(["read", "update"]);
  for (const name of ["Edit About", `Edit ${TEAM_SECTION}`]) {
    expect(await screen.findByRole("button", { name })).toHaveTextContent(
      en["record.edit"],
    );
  }
  expect(screen.queryByRole("button", { name: /^Change / })).toBeNull();
  expect(document.querySelector(".editable-value")).toBeNull();
});

it("offers no Edit to a reader without the update grant", async () => {
  mount(["read"]);
  await screen.findByText("Owner");
  expect(screen.queryByRole("button", { name: /^Edit / })).toBeNull();
});

it("holds only About's fields and saves the changed description alone, under the version", async () => {
  const user = userEvent.setup();
  const sent = mount(["read", "update"]);
  await user.click(await screen.findByRole("button", { name: "Edit About" }));
  const dialog = within(await screen.findByRole("dialog", { name: "About" }));
  expect(dialog.getByLabelText(en["project.targetEnd"])).toBeTruthy();
  expect(dialog.queryByRole("textbox", { name: /^Project name/ })).toBeNull();
  expect(dialog.queryByLabelText(/^Owner/)).toBeNull();
  const description = dialog.getByRole("textbox", { name: "Description" });
  await user.clear(description);
  await user.type(description, "New words");
  await user.click(dialog.getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(sent).toEqual([
      { body: { description: "New words" }, ifMatch: "3" },
    ]),
  );
  await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
});

it("holds only the owner in the team dialog", async () => {
  const user = userEvent.setup();
  mount(["read", "update"]);
  await user.click(
    await screen.findByRole("button", { name: `Edit ${TEAM_SECTION}` }),
  );
  const dialog = within(
    await screen.findByRole("dialog", { name: TEAM_SECTION }),
  );
  expect(dialog.getByLabelText(/^Owner/)).toBeTruthy();
  expect(dialog.queryByRole("textbox", { name: "Description" })).toBeNull();
  expect(dialog.queryByLabelText(en["project.targetEnd"])).toBeNull();
});

it("saves a start date from About as that field alone", async () => {
  const user = userEvent.setup();
  const sent = mount(["read", "update"]);
  await user.click(await screen.findByRole("button", { name: "Edit About" }));
  const dialog = within(await screen.findByRole("dialog", { name: "About" }));
  await user.type(dialog.getByLabelText(en["project.startDate"]), "2026-10-20");
  await user.click(dialog.getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(sent).toEqual([
      { body: { started_at: "2026-10-20" }, ifMatch: "3" },
    ]),
  );
});

it("offers the end date in About once the project is closed", async () => {
  const user = userEvent.setup();
  mount(
    ["read", "update"],
    project({ phase: "closed", closed_reason: "Done" }),
  );
  await user.click(await screen.findByRole("button", { name: "Edit About" }));
  const dialog = within(await screen.findByRole("dialog", { name: "About" }));
  expect(dialog.getByLabelText(en["project.endDate"])).toBeTruthy();
});

it("leaves the end date out of an open project's About", async () => {
  const user = userEvent.setup();
  mount(["read", "update"]);
  await user.click(await screen.findByRole("button", { name: "Edit About" }));
  const dialog = within(await screen.findByRole("dialog", { name: "About" }));
  expect(dialog.queryByLabelText(en["project.endDate"])).toBeNull();
});
