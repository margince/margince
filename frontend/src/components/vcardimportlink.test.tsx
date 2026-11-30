// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { type GrantSpec, meFixture } from "../testing/mefixture";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
  storyQueryClient,
} from "../testing/story-utils";
import { CompanyVCardImport } from "./vcardimportlink";

afterEach(cleanup);

function onSeat(allow: GrantSpec) {
  installFetchStub({ "GET /me": meRoute(allow) });
  const client = storyQueryClient();
  client.setQueryData(["me"], meFixture({ allow }));
  render(
    <StoryProviders client={client}>
      <CompanyVCardImport companyId="c-acme" />
    </StoryProviders>,
  );
}

describe("the vCard import verb on a company", () => {
  it("names the company in the address it opens", async () => {
    onSeat({ contact: ["create", "update"] });

    const verb = await screen.findByTestId("vcard-import");

    expect(verb.getAttribute("href")).toContain("company=c-acme");
  });

  it("is a refused button for a seat that may not write contacts", async () => {
    onSeat({ contact: ["read"] });

    await waitFor(() =>
      expect(screen.getByTestId("vcard-import").tagName).toBe("BUTTON"),
    );
  });
});
