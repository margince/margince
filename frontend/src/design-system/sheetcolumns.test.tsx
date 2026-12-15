/** @vitest-environment happy-dom */
import { cleanup, render } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { SheetColumns } from "./sheetcolumns";

afterEach(cleanup);

const piece = (key: string, phoneOrder: number) => ({
  key,
  phoneOrder,
  node: <p>{key}</p>,
});

const runs = (container: HTMLElement) =>
  [...container.querySelectorAll<HTMLElement>(".sheet-run")].map((run) => ({
    column: run.dataset.column,
    text: run.textContent,
    row2: run.style.getPropertyValue("--sheet-row-2"),
    end2: run.style.getPropertyValue("--sheet-end-2"),
    row3: run.style.getPropertyValue("--sheet-row-3"),
    end3: run.style.getPropertyValue("--sheet-end-3"),
  }));

it("keeps the phone's order in the document and counts the sides it has", () => {
  const { container } = render(
    <SheetColumns
      left={[piece("deals", 3)]}
      centre={[piece("lead", 1)]}
      right={[piece("tasks", 2)]}
    />,
  );
  expect(
    container.querySelector(".sheet-columns")?.getAttribute("data-sides"),
  ).toBe("2");
  expect(
    [...container.querySelectorAll(".sheet-piece")].map((p) => p.textContent),
  ).toEqual(["lead", "tasks", "deals"]);
});

it("moves pieces next to each other in one column as one block", () => {
  const { container } = render(
    <SheetColumns
      centre={[piece("lead", 1), piece("stories", 2)]}
      left={[piece("deals", 4), piece("leads", 5)]}
      right={[piece("tasks", 3), piece("payments", 6), piece("overnight", 7)]}
    />,
  );
  expect(runs(container)).toEqual([
    {
      column: "centre",
      text: "leadstories",
      row2: "1",
      end2: "-1",
      row3: "1",
      end3: "-1",
    },
    {
      column: "right",
      text: "tasks",
      row2: "1",
      end2: "auto",
      row3: "1",
      end3: "auto",
    },
    {
      column: "left",
      text: "dealsleads",
      row2: "2",
      end2: "auto",
      row3: "1",
      end3: "-1",
    },
    {
      column: "right",
      text: "paymentsovernight",
      row2: "3",
      end2: "-1",
      row3: "2",
      end3: "-1",
    },
  ]);
  const sheet = container.querySelector<HTMLElement>(".sheet-columns");
  expect(sheet?.style.getPropertyValue("--sheet-rows-2")).toBe("3");
  expect(sheet?.style.getPropertyValue("--sheet-rows-3")).toBe("2");
});

it("counts no side for a sheet with only a centre", () => {
  const { container } = render(<SheetColumns centre={[piece("lead", 1)]} />);
  expect(
    container.querySelector(".sheet-columns")?.getAttribute("data-sides"),
  ).toBe("0");
});
