// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { afterEach, expect, it, vi } from "vitest";
import { installFetchStub, jsonResponse } from "../testing/story-utils";
import { searchBookableContacts } from "./meetingattendees";

afterEach(() => vi.unstubAllGlobals());

const contact = (id: string, attachable: boolean) => ({
  id,
  full_name: `Contact ${id}`,
  attachable,
});

it("reads past a page of contacts the reader may only view", async () => {
  installFetchStub({
    "GET /contacts": (_body, url) =>
      url.searchParams.get("cursor") === "next"
        ? jsonResponse({
            data: [contact("own", true)],
            page: { has_more: false, next_cursor: null },
          })
        : jsonResponse({
            data: [contact("theirs", false)],
            page: { has_more: true, next_cursor: "next" },
          }),
  });
  expect(await searchBookableContacts("o-1", "")).toEqual([
    { id: "own", name: "Contact own" },
  ]);
});

it("matches a typed term against the employer's name too", async () => {
  const asked: (string | null)[] = [];
  installFetchStub({
    "GET /contacts": (_body, url) => {
      asked.push(url.searchParams.get("with_employees"));
      return jsonResponse({
        data: [contact("own", true)],
        page: { has_more: false, next_cursor: null },
      });
    },
  });
  await searchBookableContacts("o-1", "Own Automotive");
  await searchBookableContacts("o-1", " ");
  expect(asked).toEqual(["true", null]);
});

it("stops reading once the list is full", async () => {
  let reads = 0;
  installFetchStub({
    "GET /contacts": () => {
      reads += 1;
      return jsonResponse({
        data: Array.from({ length: 30 }, (_, n) => contact(`c-${n}`, true)),
        page: { has_more: true, next_cursor: "next" },
      });
    },
  });
  expect(await searchBookableContacts("o-1", "")).toHaveLength(20);
  expect(reads).toBe(1);
});
