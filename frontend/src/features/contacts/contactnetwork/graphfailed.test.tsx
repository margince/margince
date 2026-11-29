// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import {
  installFetchStub,
  jsonResponse,
  meRoute,
  StoryProviders,
} from "../../../testing/story-utils";
import { ContactNetworkTab } from ".";

afterEach(cleanup);

const CONTACT = "018f3a1b-0000-7000-8000-000000000010";
const GRAPH_REFUSED =
  "The contact graph is being rebuilt. Try again in a minute.";

it("shows the server's own sentence in the alert when the graph read fails", async () => {
  installFetchStub({
    "GET /me": meRoute({ contact: ["read"], introduction: ["read", "create"] }),
    [`GET /contacts/${CONTACT}/graph`]: () =>
      jsonResponse({ title: "unavailable", detail: GRAPH_REFUSED }, 503),
    [`GET /contacts/${CONTACT}/intro-requests`]: () => jsonResponse([]),
  });
  render(
    <StoryProviders>
      <ContactNetworkTab contactId={CONTACT} />
    </StoryProviders>,
  );

  expect(await screen.findByRole("alert")).toHaveTextContent(GRAPH_REFUSED);
});
