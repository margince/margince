// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { leadRow } from "../testing/home.fixtures";
import { WRITES_RECORDS } from "../testing/mefixture";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../testing/story-utils";
import { LeadDealReview } from "./leaddealreview";

const meta: Meta<typeof LeadDealReview> = {
  title: "Records/Leads/Review for a deal",
  component: LeadDealReview,
  decorators: [
    (Story) => {
      installFetchStub({ "GET /me": meRoute(WRITES_RECORDS) });
      return (
        <StoryProviders>
          <Story />
        </StoryProviders>
      );
    },
  ],
};
export default meta;
export const Buyer: StoryObj<typeof LeadDealReview> = {
  args: {
    lead: leadRow("l-1", {
      lead_intent: "buyer",
      suggest_deal: true,
      assessment_reason: "The buyer asked for a quote.",
    }),
  },
};
