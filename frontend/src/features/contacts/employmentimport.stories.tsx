import type { Meta, StoryObj } from "@storybook/react-vite";
import { screen, userEvent } from "storybook/test";
import type { components } from "../../api/schema";
import { en as englishCopy } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import {
  ImportedEmploymentHistory,
  useEmploymentImport,
} from "./employmentimport";

const view: components["schemas"]["Contact360"] = {
  as_of: "2026-09-01T00:00:00Z",
  sections_omitted: [],
  contact: {
    id: "sample",
    full_name: "Sample Contact",
    source: "manual",
    captured_by: "human:sample",
    created_at: "2026-09-01T00:00:00Z",
    updated_at: "2026-09-01T00:00:00Z",
  },
  provider_profiles: [
    {
      provider: "surfe",
      state: "completed",
      categories_not_requested: [],
      emails: [],
      mobile_phones: [],
      departments: [],
      seniorities: [],
      job_history: [{ company_name: "History Co", job_title: "Advisor" }],
    },
  ],
};
const items: components["schemas"]["EmploymentImportItem"][] = [
  {
    key: "one",
    company_name: "History Co",
    role: "Advisor",
    provider: "surfe",
    employment_status: "unknown",
    state: "needs_match",
    started: "2020-02",
  },
  {
    key: "two",
    company_name: "History Co",
    role: "Engineer",
    provider: "surfe",
    employment_status: "former",
    state: "needs_match",
    started: "2015-01",
    ended: "2019-12",
  },
];
function History({ canEdit }: Readonly<{ canEdit: boolean }>) {
  const imported = useEmploymentImport(view, true);
  return (
    <ImportedEmploymentHistory
      view={view}
      canEdit={canEdit}
      imported={imported}
    />
  );
}

const meta: Meta<typeof History> = {
  title: "Records/Contact 360/Imported employment",
  component: History,
  args: { canEdit: true },
  decorators: [
    (Story) => {
      installFetchStub({
        "GET /me": meRoute({
          contact: ["read", "update"],
          company: ["read"],
          relationship: ["read", "create"],
        }),
        "GET /contacts/sample/employment-import": () =>
          jsonResponse({ contact_id: "sample", items }),
      });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
};
export default meta;
type Story = StoryObj<typeof meta>;
export const Unresolved: Story = {};
export const ReadOnly: Story = { args: { canEdit: false } };
export const MatchingACompany: Story = {
  play: async () => {
    // state: the dialog opens from the Match company button, which no prop presses
    const [match] = await screen.findAllByRole("button", {
      name: englishCopy["employment.resolve"],
    });
    if (!match) throw new Error("no row offers Match company");
    await userEvent.click(match);
    await screen.findByRole("dialog", {
      name: englishCopy["employment.resolve"],
    });
  },
};

export const MatchingACompanyDark: Story = {
  ...MatchingACompany,
  globals: { theme: "dark" },
};
