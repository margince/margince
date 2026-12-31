// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { expect, userEvent, waitFor, within } from "storybook/test";
import { Chapter, Chapters } from "../../design-system/chapter";
import { en } from "../../i18n/en";
import {
  installFetchStub,
  jsonResponse,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import { DossierSummary, DossierVerb, useDossier } from "./companydossier";
import {
  profiledCompany,
  profileRoutes,
  writtenDossier,
} from "./companyprofilechapter.fixtures";

const meta: Meta = {
  title: "Records/Company 360/Dossier",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const PATH = `/companies/${profiledCompany.id}/dossier`;

function SummaryChapter() {
  const dossier = useDossier(profiledCompany.id);
  return (
    <Chapters>
      <Chapter
        id="co-profile"
        title="Profile"
        action={<DossierVerb dossier={dossier} />}
      >
        <DossierSummary dossier={dossier} onOpenReceipt={() => undefined} />
      </Chapter>
    </Chapters>
  );
}

function summary(stored: unknown, over: RouteMap = {}) {
  installFetchStub(
    profileRoutes({ [`GET ${PATH}`]: () => jsonResponse(stored), ...over }),
  );
  return (
    <StoryProviders>
      <SummaryChapter />
    </StoryProviders>
  );
}

export const ModelWritten: Story = { render: () => summary(writtenDossier) };
export const ModelWrittenDark: Story = {
  ...ModelWritten,
  globals: { theme: "dark" },
};

export const Stale: Story = {
  render: () => summary({ ...writtenDossier, needs_refresh: true }),
};

// A text put together by a rule repeats the fields, so only the verb shows.
export const WrittenByRule: Story = {
  render: () => summary({ ...writtenDossier, generated_by: "deterministic" }),
};

const press: Story["play"] = async ({ canvasElement }) => {
  // state: the outcome follows a press of the verb, which no prop makes
  await userEvent.click(
    await within(canvasElement).findByRole("button", {
      name: en["co.profile.rewriteSummary"],
    }),
  );
};

export const Writing: Story = {
  render: () =>
    summary(writtenDossier, {
      [`POST ${PATH}`]: () => new Promise<Response>(() => undefined),
    }),
  play: press,
};

export const RewriteFailed: Story = {
  render: () =>
    summary(writtenDossier, {
      [`POST ${PATH}`]: () =>
        jsonResponse({ title: "unavailable", status: 503 }, 503),
    }),
  play: async (context) => {
    // state: a refused write is held by the mutation, which no prop makes
    await press(context);
    await waitFor(() =>
      expect(within(context.canvasElement).getByRole("alert")).toBeVisible(),
    );
  },
};
