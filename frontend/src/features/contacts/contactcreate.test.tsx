// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import {
  installFetchStub,
  meRoute,
  StoryProviders,
} from "../../testing/story-utils";
import { ContactCreateAction } from "./contactcreate";

afterEach(cleanup);

function show(startCreating: boolean) {
  installFetchStub({ "GET /me": meRoute({ contact: ["read", "create"] }) });
  render(
    <StoryProviders>
      <ContactCreateAction startCreating={startCreating} />
    </StoryProviders>,
  );
}

it("names C, the key that opens it, on the filled New contact button", async () => {
  show(false);

  const verb = await screen.findByRole("button", { name: "New contact" });
  expect(verb).toHaveAttribute("aria-keyshortcuts", "c");
  expect(verb).toHaveClass("btn-primary");
});

it("opens the New contact dialog when the address started a create", async () => {
  show(true);

  expect(
    await screen.findByRole("dialog", { name: "New contact" }),
  ).toBeInTheDocument();
});
