// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { type Area, plantedFindings, srcDir, treeOf } from "../tree";
import { rule } from "./loadmore-pending.census";

const at = (name: string) => join(srcDir, "features", "x", name);
const planted = (files: Record<string, string>) =>
  Object.entries(files).map(
    ([name, text]): { path: string; area: Area; text: string } => ({
      path: at(name),
      area: "src",
      text,
    }),
  );

describe("the loadmore-pending rule", () => {
  it("fails a disabled that reads the flag, and passes pending", () => {
    const text = [
      "export const A = ({ q }) => <Button disabled={q.isFetchingNextPage}>More</Button>;",
      "export const B = ({ q }) => <Button pending={q.isFetchingNextPage}>More</Button>;",
      "export const C = ({ q }) => <Button disabled={!q.hasNextPage || q?.isFetchingNextPage}>More</Button>;",
    ].join("\n");
    expect(plantedFindings(rule, planted({ "list.tsx": text }))).toEqual([
      "src/features/x/list.tsx:1: disabled={q.isFetchingNextPage} reads a next-page flag",
      "src/features/x/list.tsx:3: disabled={!q.hasNextPage || q?.isFetchingNextPage} reads a next-page flag",
    ]);
  });

  it("follows the flag through a local and a destructured read", () => {
    const text = [
      "export function A({ q }) {",
      "  const busy = q.isFetchingNextPage ?? false;",
      "  const { isFetchingNextPage } = q;",
      "  return <><Button disabled={busy}>A</Button><Button disabled={isFetchingNextPage}>B</Button></>;",
      "}",
    ].join("\n");
    expect(plantedFindings(rule, planted({ "list.tsx": text }))).toEqual([
      "src/features/x/list.tsx:4: disabled={busy} reads a next-page flag",
      "src/features/x/list.tsx:4: disabled={isFetchingNextPage} reads a next-page flag",
    ]);
  });

  it("follows a prop that carries the flag into the component it reaches", () => {
    const findings = plantedFindings(
      rule,
      planted({
        "page.tsx": [
          'import { Foot } from "./index";',
          "export const Page = ({ q }) => <Foot loadingMore={q.isFetchingNextPage} />;",
        ].join("\n"),
        "index.ts": 'export { Foot } from "./foot";\n',
        "foot.tsx": [
          "export function Foot({ loadingMore: busy, other }) {",
          "  return <><Button disabled={busy}>A</Button><Button disabled={other.loadingMore}>B</Button></>;",
          "}",
        ].join("\n"),
        "props.tsx": [
          "export const Rest = (props) => <Button disabled={props.loadingMore}>C</Button>;",
          "export const Other = ({ q }) => <Rest loadingMore={q.isFetchingNextPage} />;",
        ].join("\n"),
      }),
    );
    expect(findings).toEqual([
      "src/features/x/foot.tsx:2: disabled={busy} reads a next-page flag",
      "src/features/x/props.tsx:1: disabled={props.loadingMore} reads a next-page flag",
    ]);
  });

  it("leaves a disabled the flag never reaches", () => {
    const text = [
      "export function A({ q, loading }) {",
      "  return <><Button disabled={loading}>A</Button><Button disabled={q.isFetching && !q.hasNextPage}>B</Button></>;",
      "}",
    ].join("\n");
    expect(plantedFindings(rule, planted({ "list.tsx": text }))).toEqual([]);
  });

  it("fails a short census that reads no load-more button", () => {
    const empty = treeOf(
      planted({ "list.tsx": "export const A = () => <p />;\n" }),
    );
    expect(rule.floors?.(rule.corpus(empty), empty)).toHaveLength(2);
    const fed = treeOf(
      planted({
        "page.tsx": [
          'import { Foot } from "./foot";',
          "export const Page = ({ q }) => <Foot pending={q.isFetchingNextPage} />;",
        ].join("\n"),
        "foot.tsx": "export function Foot({ pending }) {\n  return <p />;\n}\n",
      }),
    );
    expect(rule.floors?.(rule.corpus(fed), fed)).toEqual([]);
  });
});
