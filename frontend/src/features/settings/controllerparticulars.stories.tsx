// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { PageSaveBar, SavePageProvider } from "../../design-system/savepage";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ControllerParticularsCard } from "./controllerparticulars";

// Who the controller is and how a data subject objects, as every notice names them.

const STORED = {
  legal_name: "Example Trading GmbH",
  postal_address: "Hauptstraße 1\n10115 Berlin",
  privacy_contact: "privacy@example.com",
  privacy_page: "https://example.com/privacy",
  objection_route: "Write to privacy@example.com.",
  advertiser_contact: "",
  archive_purpose:
    "Keep the business records the commercial code asks of us for ten years.",
  translations: [],
  disclosure_languages: [],
  objection_route_means: [],
};

function Card() {
  installFetchStub({
    "GET /me": meRoute({ installation_settings: ["read", "update"] }),
    "GET /privacy/controller-particulars": () => jsonResponse(STORED),
  });
  return (
    <StoryProviders>
      <SavePageProvider>
        <ControllerParticularsCard />
        <PageSaveBar />
      </SavePageProvider>
    </StoryProviders>
  );
}

const meta = {
  title: "Settings/Compliance/Privacy and retention/Controller particulars",
  component: Card,
} satisfies Meta<typeof Card>;
export default meta;
type Story = StoryObj<typeof meta>;

export const Stored: Story = {};
