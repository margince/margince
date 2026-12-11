// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { stable } from "../../src/format/collate";
import { plantedFindings, srcDir, treeOf } from "../tree";
import { bannedFormatters, rule } from "./list-format.census";

// The formatters src/format/ exports, as the rule reads them.
const FORMAT = {
  path: join(srcDir, "format", "format.ts"),
  area: "src" as const,
  text: [
    "export function formatDate(v: string) { return v; }",
    "export function formatMoney(v: number) { return String(v); }",
    "export function formatDayMonthNearYear(v: string) { return v; }",
    "export function formatDateTime(v: string) { return v; }",
    "export function formatDaysShort(v: number) { return String(v); }",
    "export function formatNumber(v: number) { return String(v); }",
  ].join("\n"),
};

const CONTRACT = {
  path: join(srcDir, "format", "listformat.ts"),
  area: "src" as const,
  text: "export function listDay(v: string) { return v; }",
};

const module = (name: string, text: string) => ({
  path: join(srcDir, "features", "probe", name),
  area: "src" as const,
  text,
});

describe("the list-format rule", () => {
  it("fails a list module that formats a day or an amount itself, called or handed on", () => {
    expect(
      plantedFindings(rule, [
        FORMAT,
        CONTRACT,
        module(
          "probe.columns.tsx",
          [
            'import type { ListColumn } from "../../design-system/listtable";',
            'import { formatDate, formatMoney } from "../../format/format";',
            "export const columns: ListColumn<Row>[] = [];",
            "const day = formatDate(row.at);",
            "const money = pick(row.amount, formatMoney);",
            "const told = at.toLocaleDateString();",
          ].join("\n"),
        ),
      ]),
    ).toEqual([
      "src/features/probe/probe.columns.tsx:4: formatDate",
      "src/features/probe/probe.columns.tsx:5: formatMoney",
      "src/features/probe/probe.columns.tsx:6: toLocaleDateString",
    ]);
  });

  it("spares the contract, a time of day, a count of days, and a module that draws no list", () => {
    expect(
      plantedFindings(rule, [
        FORMAT,
        CONTRACT,
        module(
          "probe.columns.tsx",
          [
            "export const columns: ListColumn<Row>[] = [];",
            "const day = listDay(row.at);",
            "const sent = formatDateTime(row.sent_at);",
            "const age = formatDaysShort(3);",
            "// formatDate(row.at) is what this replaced",
          ].join("\n"),
        ),
        module("probe.page.tsx", "const day = formatDate(row.at);"),
      ]),
    ).toEqual([]);
  });

  it("reads its banned formatters from the format modules, not from a list of its own", () => {
    expect(
      [...bannedFormatters(treeOf([FORMAT, CONTRACT]))].sort(stable),
    ).toEqual([
      "dateTimeFormat",
      "formatDate",
      "formatDayMonthNearYear",
      "formatMoney",
      "toLocaleDateString",
    ]);
  });

  it("states a floor when a list module escapes the subject scan or the formatter scan comes up short", () => {
    const tree = treeOf([
      module("probe.list.tsx", "const columns = [{ key: 'n', fixed: true }];"),
      module("probe.columns.tsx", "export const c: ListColumn<Row>[] = [];"),
    ]);
    expect(rule.floors?.(rule.corpus(tree), tree)).toEqual([
      "the formatter scan of src/format/ missed formatDate",
      "the formatter scan of src/format/ missed formatMoney",
      "the formatter scan of src/format/ missed formatDayMonthNearYear",
      "src/format/listformat.ts is missing",
      "src/features/probe/probe.list.tsx declares a list column the subject scan missed",
    ]);
  });
});
