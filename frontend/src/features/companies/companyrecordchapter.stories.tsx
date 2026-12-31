// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Chapters } from "../../design-system/chapter";
import {
  installFetchStub,
  jsonResponse,
  type RouteMap,
  StoryProviders,
} from "../../testing/story-utils";
import {
  companyFact,
  companyFacts,
  profiledCompany,
  profileField,
  profileRoutes,
} from "./companyprofilechapter.fixtures";
import { RecordChapter } from "./companyrecordchapter";

const meta: Meta<typeof RecordChapter> = {
  title: "Records/Company 360/Record keeping chapter",
  component: RecordChapter,
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

const at = (path: string) => `GET /companies/${profiledCompany.id}/${path}`;

const FILLED: RouteMap = {
  [at("profile-fields")]: () =>
    jsonResponse({
      data: [profileField("registered_address", "Kaiserdamm 1, 14057 Berlin")],
    }),
  [at("facts")]: () =>
    jsonResponse({
      data: [
        ...companyFacts,
        companyFact("mail_provider", "Microsoft 365", "signal"),
        companyFact("technology", "Shopware", "signal"),
        companyFact("technology", "Matomo", "signal"),
      ],
    }),
  [at("capture-triage")]: () =>
    jsonResponse({
      company_id: profiledCompany.id,
      domains: [
        {
          domain: "brandt.example",
          rung: {
            stage: "company_check",
            order: 40,
            subject_kind: "domain",
            status: "done",
            reason: "matched_domain",
            at: "2026-06-01T08:00:00Z",
          },
        },
      ],
    }),
};

function chapter(over: RouteMap = {}, company = profiledCompany) {
  installFetchStub(profileRoutes(over));
  return (
    <StoryProviders>
      <Chapters>
        <RecordChapter company={company} />
      </Chapters>
    </StoryProviders>
  );
}

export const Filled: Story = { render: () => chapter(FILLED) };
export const FilledDark: Story = { ...Filled, globals: { theme: "dark" } };
export const FilledPhone: Story = {
  ...Filled,
  globals: { viewport: { value: "phone" } },
  tags: ["uat-phone"],
};

// No website, so there is no domain a hold could name.
export const NothingRecorded: Story = {
  render: () =>
    chapter(
      {
        [at("profile-fields")]: () => jsonResponse({ data: [] }),
        [at("facts")]: () => jsonResponse({ data: [] }),
      },
      { ...profiledCompany, legal_name: null, website_url: null },
    ),
};

export const Archived: Story = {
  render: () =>
    chapter(FILLED, {
      ...profiledCompany,
      archived_at: "2026-07-15T00:00:00Z",
    }),
};

const pending = () => new Promise<Response>(() => undefined);
const failed = () => jsonResponse({ title: "unavailable", status: 503 }, 503);
const READS = [
  at("profile-fields"),
  at("facts"),
  at("capture-triage"),
  "GET /capture/counterparty-holds",
];

export const Loading: Story = {
  render: () =>
    chapter(Object.fromEntries(READS.map((read) => [read, pending]))),
};
export const Unavailable: Story = {
  render: () =>
    chapter(Object.fromEntries(READS.map((read) => [read, failed]))),
};
