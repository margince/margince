// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import type { components } from "../../api/schema";
import {
  NOTICE_DUTY,
  NOTICE_DUTY_GRANTS,
  noticeDutyRoutes,
} from "../../testing/noticeduty.fixtures";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
  stubWithSession,
} from "../../testing/story-utils";
import { OtherItemFocus } from "./home.otherfocus";
import "./home.css";
import "./home.drawer.css";

// A row of the Worklist that is no deal, lead or task, in the drawer's pane.

const meta: Meta = {
  title: "Shell/Home/Other work focus",
  parameters: { layout: "padded" },
};
export default meta;
type Story = StoryObj;

type WorklistItem = components["schemas"]["WorklistItem"];

const MAIL = "018f3a1b-0000-7000-8000-0000000013a1";
const AT = "2026-08-30T18:20:00Z";

const waitingMail: WorklistItem = {
  id: "w1",
  source: "customer_waiting",
  category: "customer_waiting",
  level: 1,
  consequence: "buyer_waits",
  because: [],
  actions: ["snooze"],
  title: "Question about the offer",
  occurred_at: AT,
  occurred_precision: "instant",
  subject: { type: "deal", id: "d1", label: "Pilot rollout" },
  contact: {
    id: "c1",
    label: "Ana Kessler",
    employer: { company_id: "co1", company_name: "Kessler Maschinenbau" },
  },
};

/** A legal duty: what it rests on, by when, and the three ways to discharge it. */
export const APrivacyDuty: Story = {
  render: () => {
    stubWithSession(noticeDutyRoutes, NOTICE_DUTY_GRANTS);
    return (
      <StoryProviders>
        <div className="home-focus">
          <div className="home-focus-body work-detail">
            <OtherItemFocus
              entry={{
                kind: "other",
                key: "notice_case:n1",
                item: NOTICE_DUTY,
              }}
            />
          </div>
        </div>
      </StoryProviders>
    );
  },
};

/** A customer waits for our reply: their words stand open over the verbs. */
export const ACustomerWaits: Story = {
  render: () => {
    installFetchStub({
      "GET /me": meRoute({ activity: ["read"], contact: ["read"] }),
      "GET /contacts/c1/360": () =>
        jsonResponse({
          contact: { id: "c1", title: "Head of Purchasing" },
          last_inbound_at: AT,
          last_outbound_at: "2026-08-27T09:00:00Z",
          sections_omitted: [],
        }),
      "GET /deals/d1": () =>
        jsonResponse({
          id: "d1",
          name: "Pilot rollout",
          expected_close_date: "2027-03-15",
        }),
      [`GET /activities/${MAIL}/email-presentation`]: () =>
        jsonResponse({}, 404),
      [`GET /activities/${MAIL}`]: () =>
        jsonResponse({
          id: MAIL,
          kind: "email",
          subject: "Question about the offer",
          body: "Is the discount from last week still open?",
          version: 1,
          occurred_at: AT,
          occurred_precision: "instant",
          links: [],
          source: "capture",
          is_done: false,
        }),
    });
    const item: WorklistItem = {
      ...waitingMail,
      email_summary: {
        activity_id: MAIL,
        counterparty: "Ana Kessler",
        counterparty_contact_id: "c1",
        occurred_at: AT,
        occurred_precision: "instant",
      } as WorklistItem["email_summary"],
    };
    return (
      <StoryProviders>
        <div className="home-focus">
          <div className="home-focus-body work-detail">
            <OtherItemFocus
              entry={{ kind: "other", key: "customer_waiting:w1", item }}
            />
          </div>
        </div>
      </StoryProviders>
    );
  },
};
