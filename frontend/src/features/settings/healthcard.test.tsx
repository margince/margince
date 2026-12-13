/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";

import { cleanup, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import type { QueryLike } from "../../design-system/querystates";
import { meFixture } from "../../testing/mefixture";
import { jsonResponse, render } from "../../testing/settings.testkit";
import { HealthCard } from "./healthcard";

function reading(data: string | undefined): QueryLike<string> {
  return {
    isPending: false,
    isError: false,
    error: null,
    data,
    refetch: () => null,
  };
}

function QueueReport({
  canSee,
  data,
  intro,
}: Readonly<{ canSee: boolean; data?: string; intro?: string }>) {
  return (
    <HealthCard
      title="Queue"
      sub={intro}
      withheld="Admins only"
      canSee={canSee}
      query={reading(data)}
    >
      {(report) => <p>{report === "" ? "Nothing queued" : report}</p>}
    </HealthCard>
  );
}

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function stubMe() {
  vi.stubGlobal(
    "fetch",
    vi.fn(async () => jsonResponse(meFixture({ roles: ["member"] }))),
  );
}

it("opens straight on the report when it has no sub and no lead", async () => {
  stubMe();
  const { container } = render(<QueueReport canSee data="12 waiting" />);
  expect(await screen.findByText("12 waiting")).toBeInTheDocument();
  expect(container.querySelector(".panel-intro")).toBeNull();
  expect(container.querySelector(".panel-body:empty")).toBeNull();
});

it("tells a reader without the grant apart from an empty report", async () => {
  stubMe();
  const denied = render(<QueueReport canSee={false} />);
  expect(await screen.findByText("Admins only")).toBeInTheDocument();
  expect(screen.queryByText("Nothing queued")).toBeNull();
  denied.unmount();

  render(<QueueReport canSee data="" />);
  expect(await screen.findByText("Nothing queued")).toBeInTheDocument();
  expect(screen.queryByText("Admins only")).toBeNull();
});

it("still prints a sub when the card is given one", async () => {
  stubMe();
  render(<QueueReport canSee data="12 waiting" intro="What this reports" />);
  expect(await screen.findByText("What this reports")).toBeInTheDocument();
});
