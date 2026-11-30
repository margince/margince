/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { meFixture } from "../testing/mefixture";
import { PORTRAIT } from "../testing/seatphotos";
import { AccountMenu } from "./account";

afterEach(cleanup);

function mountWith(avatarUrl: string | undefined) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  const me = meFixture();
  client.setQueryData(["me"], {
    ...me,
    user: { ...me.user, avatar_url: avatarUrl },
  });
  render(
    <QueryClientProvider client={client}>
      <LocaleProvider initial="en">
        <AccountMenu />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

const trigger = () => screen.getByRole("button", { name: /account$/i });

describe("the account block's picture", () => {
  it("draws a seat's picture in the trigger and in the menu's head", async () => {
    mountWith(PORTRAIT);

    expect(trigger().querySelector(".avatar-photo img")).not.toBeNull();
    await userEvent.setup().click(trigger());
    await screen.findByRole("menu", { name: "Account" });
    expect(
      document.querySelector(".acctmenuwho .avatar-photo img"),
    ).not.toBeNull();
  });

  it("draws initials, with no picture, for a seat that has none", async () => {
    mountWith(undefined);

    expect(trigger().querySelector(".avatar-photo")).toBeNull();
    await userEvent.setup().click(trigger());
    await screen.findByRole("menu", { name: "Account" });
    expect(document.querySelector(".acctmenuwho .avatar-photo")).toBeNull();
  });
});
