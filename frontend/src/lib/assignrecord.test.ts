// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { afterEach, expect, it, vi } from "vitest";
import { assignRecord } from "./assignrecord";

afterEach(() => vi.unstubAllGlobals());

type Write = Readonly<{ call: string; version: string | null; body: unknown }>;

/** Answers every write, and keeps what each one named. */
function writes(): Write[] {
  const seen: Write[] = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (request: Request) => {
      const text = await request.text();
      seen.push({
        call: `${request.method} ${new URL(request.url).pathname.replace(/^\/v1/, "")}`,
        version: request.headers.get("If-Match"),
        body: text ? JSON.parse(text) : undefined,
      });
      return new Response(JSON.stringify({ id: "r-1", version: 8 }), {
        status: 200,
        headers: { "Content-Type": "application/json" },
      });
    }),
  );
  return seen;
}

it("hands an unowned lead on in one write, at the version that was read", async () => {
  const seen = writes();
  await assignRecord("lead", { id: "r-1", version: 7 }, "u-2", "u-1");
  expect(seen).toEqual([
    {
      call: "PATCH /leads/r-1",
      version: expect.stringContaining("7"),
      body: { owner_id: "u-2" },
    },
  ]);
});

it("takes an unowned contact before handing it on, at the version the claim left", async () => {
  const seen = writes();
  await assignRecord("contact", { id: "r-1", version: 7 }, "u-2", "u-1");
  expect(seen.map(({ call, version }) => [call, version])).toEqual([
    ["POST /records/contact/r-1/claim", expect.stringContaining("7")],
    ["PATCH /contacts/r-1", expect.stringContaining("8")],
  ]);
});

it("hands the reader's own contact on without claiming it", async () => {
  const seen = writes();
  await assignRecord(
    "contact",
    { id: "r-1", version: 7, owner_id: "u-1" },
    "u-2",
    "u-1",
  );
  expect(seen.map(({ call }) => call)).toEqual(["PATCH /contacts/r-1"]);
});

it("claims an unowned record its reader picks themselves for", async () => {
  const seen = writes();
  await assignRecord("lead", { id: "r-1", version: 7 }, "u-1", "u-1");
  expect(seen.map(({ call }) => call)).toEqual([
    "POST /records/lead/r-1/claim",
  ]);
});
