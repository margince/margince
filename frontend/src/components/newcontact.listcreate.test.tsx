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
} from "../testing/story-utils";
import { NewContactAction } from "./newcontact";

afterEach(cleanup);

function show(startCreating: boolean) {
  installFetchStub({ "GET /me": meRoute({ contact: ["read", "create"] }) });
  render(
    <StoryProviders>
      <NewContactAction listCreate={{ open: startCreating }} />
    </StoryProviders>,
  );
}

it("names C, the key that opens it, on the New contact button", async () => {
  show(false);

  expect(
    await screen.findByRole("button", { name: "New contact" }),
  ).toHaveAttribute("aria-keyshortcuts", "c");
});

it("draws a list's own create as its head's one filled verb", async () => {
  show(false);

  expect(
    await screen.findByRole("button", { name: "New contact" }),
  ).toHaveClass("btn-primary");
});

it("opens the New contact dialog when the address started a create", async () => {
  show(true);

  expect(
    await screen.findByRole("dialog", { name: "New contact" }),
  ).toBeInTheDocument();
});
