// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useState } from "react";
import { StoryProviders } from "../../testing/story-utils";
import { PrivacyNoticeFields } from "./webformprivacy";

// The notice a website form shows where it collects, and the policy it links to.

function PrivacyDemo() {
  const [notice, setNotice] = useState(
    "We use your details to answer this enquiry and keep them for twelve months.",
  );
  const [policy, setPolicy] = useState("https://example.com/privacy");
  return (
    <StoryProviders>
      <div style={{ maxWidth: "36rem" }}>
        <PrivacyNoticeFields
          notice={notice}
          policy={policy}
          errors={new Map()}
          onChange={(patch) => {
            if (patch.privacyNotice !== undefined)
              setNotice(patch.privacyNotice);
            if (patch.privacyNoticeUrl !== undefined)
              setPolicy(patch.privacyNoticeUrl);
          }}
        />
      </div>
    </StoryProviders>
  );
}

const meta = {
  title: "Settings/Data/Website forms/Privacy notice fields",
  component: PrivacyDemo,
} satisfies Meta<typeof PrivacyDemo>;
export default meta;
type Story = StoryObj<typeof meta>;

export const Filled: Story = {};
