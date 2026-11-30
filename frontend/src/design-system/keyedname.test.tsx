/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { en } from "../i18n/en";
import { DataTable } from "./datatable";
import { KeyCode, KeyedName } from "./keyedname";

afterEach(cleanup);

const inLocale = (node: React.ReactNode) =>
  render(<LocaleProvider initial="en">{node}</LocaleProvider>);

it("sets the key in code under the name", () => {
  inLocale(<KeyedName name="Overnight cleanup" code="cheap_cloud" />);
  expect(screen.getByText("Overnight cleanup")).toBeTruthy();
  expect(screen.getByText("cheap_cloud").tagName).toBe("CODE");
});

it("shows a key with no name of its own once", () => {
  inLocale(<KeyedName name="nightly_batch" code="nightly_batch" />);
  expect(screen.getAllByText("nightly_batch")).toHaveLength(1);
});

it("names a key under a field as a key", () => {
  inLocale(<KeyCode code="cheap_cloud" />);
  const key = screen.getByText("cheap_cloud");
  expect(key.tagName).toBe("CODE");
  expect(key.parentElement?.textContent).toBe(
    en["keyCode.label"].replace("{key}", "cheap_cloud"),
  );
});

it("keeps the key of each row beside its name in a table", () => {
  inLocale(
    <DataTable
      label="Model tiers"
      rows={[{ name: "Small local", key: "local_small", model: "gemma3" }]}
      rowKey={(row) => row.key}
      columns={[
        {
          key: "tier",
          header: "Tier",
          render: (row) => <KeyedName name={row.name} code={row.key} />,
        },
        { key: "model", header: "Model", render: (row) => row.model },
      ]}
    />,
  );
  expect(screen.getByRole("table", { name: "Model tiers" })).toBeTruthy();
  expect(screen.getByText("local_small").tagName).toBe("CODE");
});
