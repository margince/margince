// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import type { Meta, StoryObj } from "@storybook/react-vite";
import { meFixture } from "../testing/mefixture";
import {
  installFetchStub,
  jsonResponse,
  StoryProviders,
} from "../testing/story-utils";
import { SecurityReleaseBanner } from "./securityreleasebanner";

const meta: Meta = { title: "Shell/Security release" };
export default meta;
export const Default: StoryObj<typeof meta> = {
  render: () => {
    installFetchStub({
      "GET /me": () =>
        jsonResponse({
          ...meFixture({ allow: {} }),
          security_release: {
            version: "1.2.3",
            severity: "high",
            advisory: "GHSA-2345-6789-cfgh",
          },
        }),
    });
    return (
      <StoryProviders>
        <SecurityReleaseBanner />
      </StoryProviders>
    );
  },
};
