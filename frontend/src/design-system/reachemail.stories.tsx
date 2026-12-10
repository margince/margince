// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { Globe, Mail, Phone } from "lucide-react";
import { CallStartProvider } from "../lib/callstart";
import { WriteToProvider } from "../lib/writeto";
import {
  callMessengersRoute,
  installFetchStub,
  StoryProviders,
} from "../testing/story-utils";
import { ContactLink } from "./contactlink";
import { OffsiteLink } from "./offsitelink";
import { ReachEmail } from "./reachemail";
import { RecordDetails } from "./recorddetails";

// The Reach rows every record kind draws: a glyph, then the handle with its own
// actions. The address writes and copies; the number dials and offers chats.
const meta: Meta<typeof ReachEmail> = {
  title: "Components/Text and data display/Reach email",
  component: ReachEmail,
  parameters: { layout: "padded" },
  decorators: [
    (Story) => {
      installFetchStub({
        "GET /installation/settings": callMessengersRoute(),
      });
      return (
        <StoryProviders>
          <WriteToProvider writeTo={() => {}}>
            <CallStartProvider start={() => {}}>
              <div style={{ maxWidth: 320 }}>
                <Story />
              </div>
            </CallStartProvider>
          </WriteToProvider>
        </StoryProviders>
      );
    },
  ],
};
export default meta;

type Story = StoryObj<typeof ReachEmail>;

const dana = { entityType: "contact", entityId: "p-1" } as const;

function Reach({
  address,
  kind,
}: Readonly<{ address: string; kind?: string }>) {
  return (
    <RecordDetails
      sections={[
        {
          key: "reach",
          tier: "reach",
          label: "Reach",
          rows: [
            {
              key: "phone",
              term: "Phone",
              icon: <Phone />,
              value: (
                <ContactLink kind="phone" value="+493012345678" record={dana} />
              ),
            },
            {
              key: "email",
              term: "Email",
              icon: <Mail />,
              value: <ReachEmail address={address} record={dana} />,
              meta: kind,
            },
            {
              key: "website",
              term: "Website",
              icon: <Globe />,
              value: (
                <OffsiteLink href="https://brandt.example">
                  brandt.example
                </OffsiteLink>
              ),
            },
          ],
        },
      ]}
    />
  );
}

/** A number, an address and a site, one row each. */
export const InReach: Story = {
  render: () => <Reach address="dana@brandt.example" />,
};

/**
 * An address too long for the column keeps one line, cut with an ellipsis;
 * the tip and the copy glyph carry the whole address.
 */
export const LongAddress: Story = {
  render: () => <Reach address="dana.buyer@brandt-automotive-group.example" />,
};

/** The address's kind on the quiet line under it, so the value keeps its line. */
export const KindUnderTheValue: Story = {
  render: () => (
    <Reach address="dana.buyer@brandt-automotive-group.example" kind="Work" />
  ),
};

/** A record that takes no writes keeps the address as text it can copy. */
export const ReadOnly: Story = {
  render: () => (
    <ReachEmail address="dana@brandt.example" record={dana} readOnly />
  ),
};
