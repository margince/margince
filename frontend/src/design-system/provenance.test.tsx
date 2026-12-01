/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { ProvenanceTag } from "./provenance";

afterEach(cleanup);

describe("ProvenanceTag", () => {
  it("says in Vietnamese who logged it elsewhere, and in which tool", async () => {
    render(
      <LocaleProvider initial="vi">
        <ProvenanceTag
          provenance={{
            kind: "human",
            self: false,
            author: { display_name: "Mutaz Suleiman", via: "hubspot" },
          }}
        />
      </LocaleProvider>,
    );

    expect(
      await screen.findByText("Mutaz Suleiman đã ghi nhận trong HubSpot"),
    ).toBeVisible();
  });
});
