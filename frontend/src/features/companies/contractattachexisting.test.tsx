// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, expect, it, vi } from "vitest";
import type { components } from "../../api/schema";
import { pickOption } from "../../design-system/select-testing";
import { LocaleProvider } from "../../i18n";
import { en as englishCopy } from "../../i18n/en";
import { AttachExistingDocument } from "./contractattachexisting";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

type Attachment = components["schemas"]["Attachment"];

function doc(id: string, title: string, contractId?: string): Attachment {
  return {
    id,
    filename: `${id}.pdf`,
    title,
    category: "email_attachment",
    entity_type: "company",
    entity_id: "co-1",
    contract_id: contractId,
    source: "upload",
    captured_by: "human:u-1",
    created_at: "2026-01-02T09:00:00Z",
  };
}

function stub(docs: Attachment[], put = vi.fn()) {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: Request | string | URL) => {
      const request = input instanceof Request ? input : null;
      if (request?.method === "PUT") {
        put(request.url, await request.json());
        return Response.json(docs[0]);
      }
      return Response.json({ data: docs, page: { has_more: false } });
    }),
  );
  return put;
}

function show() {
  render(
    <QueryClientProvider client={new QueryClient()}>
      <LocaleProvider initial="en">
        <AttachExistingDocument companyId="co-1" contractID="ct-1" />
      </LocaleProvider>
    </QueryClientProvider>,
  );
}

it("offers the company's documents except those filed on a contract, and files the one picked", async () => {
  const put = stub([
    doc("a-1", "Signed by mail"),
    doc("a-2", "Already here", "ct-1"),
    doc("a-3", "On another contract", "ct-2"),
  ]);
  const user = userEvent.setup();
  show();

  const picker = await screen.findByRole("combobox", {
    name: englishCopy["contracts.form.attachExisting"],
  });
  await user.click(picker);
  expect(
    await screen.findByRole("option", { name: "Signed by mail" }),
  ).toBeTruthy();
  expect(screen.queryByRole("option", { name: "Already here" })).toBeNull();
  expect(
    screen.queryByRole("option", { name: "On another contract" }),
  ).toBeNull();
  await user.keyboard("{Escape}");
  await pickOption(user, picker, "Signed by mail");

  await waitFor(() => expect(put).toHaveBeenCalledTimes(1));
  expect(put.mock.calls[0][0]).toContain("/attachments/a-1/contract");
  expect(put.mock.calls[0][1]).toEqual({ contract_id: "ct-1" });
});

it("draws nothing when every document is already on the contract", async () => {
  stub([doc("a-2", "Already here", "ct-1")]);
  show();
  await waitFor(() =>
    expect(
      screen.queryByRole("combobox", {
        name: englishCopy["contracts.form.attachExisting"],
      }),
    ).toBeNull(),
  );
});

it("reaches documents past the first page", async () => {
  vi.stubGlobal(
    "fetch",
    vi.fn(async (input: Request | string | URL) => {
      const url = new URL(
        input instanceof Request ? input.url : String(input),
        "http://x",
      );
      const second = url.searchParams.get("cursor") === "next";
      return Response.json({
        data: [second ? doc("a-9", "Older paper") : doc("a-1", "Newest")],
        page: { has_more: !second, next_cursor: second ? null : "next" },
      });
    }),
  );
  const user = userEvent.setup();
  show();
  const picker = await screen.findByRole("combobox", {
    name: englishCopy["contracts.form.attachExisting"],
  });
  await user.click(picker);
  expect(
    await screen.findByRole("option", { name: "Older paper" }),
  ).toBeTruthy();
});
