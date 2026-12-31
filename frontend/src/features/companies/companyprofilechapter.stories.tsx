// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, screen, userEvent, waitFor, within } from "storybook/test";
import { Chapters } from "../../design-system/chapter";
import { type Locale, translate } from "../../i18n";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { ProfileChapter } from "./companyprofilechapter";
import {
  companyFact,
  companyFacts,
  profiledCompany,
  profileField,
  profileFields,
  profileRoutes,
  writtenDossier,
} from "./companyprofilechapter.fixtures";

const meta: Meta<typeof ProfileChapter> = {
  title: "Records/Company 360/Profile chapter",
  component: ProfileChapter,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const at = (path: string) => `GET /companies/${profiledCompany.id}/${path}`;

function chapter(
  over: RouteMap = {},
  company = profiledCompany,
  locale: Locale = "en",
) {
  installFetchStub(profileRoutes(over));
  return (
    <StoryProviders locale={locale}>
      <Chapters>
        <ProfileChapter company={company} onOpenReceipt={() => undefined} />
      </Chapters>
    </StoryProviders>
  );
}

export const Filled: Story = { render: () => chapter() };
export const FilledGerman: Story = {
  render: () => chapter({}, profiledCompany, "de"),
};
export const FilledPhone: Story = {
  ...Filled,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

const WRITTEN: RouteMap = {
  [at("dossier")]: () => jsonResponse(writtenDossier),
};

export const SummaryWrittenByAModel: Story = { render: () => chapter(WRITTEN) };
export const SummaryWrittenByAModelDark: Story = {
  ...SummaryWrittenByAModel,
  globals: { theme: "dark" },
};

// Fields on one side only take the whole width at a readable measure.
export const OneSideOnly: Story = {
  render: () =>
    chapter({
      [at("profile-fields")]: () =>
        jsonResponse({ data: profileFields.slice(0, 2) }),
    }),
};

export const Archived: Story = {
  render: () =>
    chapter({}, { ...profiledCompany, archived_at: "2026-07-15T00:00:00Z" }),
};

export const NothingFilled: Story = {
  render: () =>
    chapter(
      {
        [at("profile-fields")]: () => jsonResponse({ data: [] }),
        [at("facts")]: () => jsonResponse({ data: [] }),
      },
      { ...profiledCompany, description: null },
    ),
};

export const LongValues: Story = {
  render: () =>
    chapter({
      [at("profile-fields")]: () =>
        jsonResponse({
          data: [
            ...profileFields,
            profileField(
              "usp",
              "Ladeinfrastrukturplanungsgesellschaft.".repeat(6),
            ),
          ],
        }),
      [at("facts")]: () =>
        jsonResponse({
          data: [
            ...companyFacts,
            companyFact("employee_range", "about 120 in three countries"),
          ],
        }),
    }),
};

export const Loading: Story = {
  render: () =>
    chapter({
      [at("profile-fields")]: () => new Promise<Response>(() => undefined),
    }),
};

export const Unavailable: Story = {
  render: () =>
    chapter({
      [at("profile-fields")]: () =>
        jsonResponse({ title: "unavailable", status: 503 }, 503),
    }),
};

export const AddingAField: Story = {
  render: () => chapter(),
  play: async ({ canvasElement }) => {
    // state: the editor opens from the add button, which no prop presses
    await userEvent.click(
      await within(canvasElement).findByRole("button", {
        name: translate("en", "co.profile.addField", {
          field: en["co.profileField.buying_intents"],
        }),
      }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: en["co.profileField.buying_intents"],
    });
    await waitFor(() => expect(dialog).toBeVisible());
  },
};
