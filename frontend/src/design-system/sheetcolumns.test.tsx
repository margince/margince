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

it("puts the centre first in the document and counts the sides it has", () => {
  const { container } = render(
    <SheetColumns
      left={[piece("deals", 4)]}
      centre={[piece("lead", 1)]}
      right={[piece("tasks", 3)]}
    />,
  );
  const columns = container.querySelector(".sheet-columns");
  expect(columns?.getAttribute("data-sides")).toBe("2");
  expect(
    [...container.querySelectorAll(".sheet-column")].map(
      (column) => column.getAttribute("data-column"),
    ),
  ).toEqual(["centre", "left", "right"]);
});

it("draws no column for a side with nothing in it", () => {
  const { container } = render(
    <SheetColumns centre={[piece("lead", 1)]} right={[piece("tasks", 2)]} />,
  );
  expect(container.querySelector('[data-column="left"]')).toBeNull();
  expect(
    container.querySelector(".sheet-columns")?.getAttribute("data-sides"),
  ).toBe("1");
});

it("hands each piece its phone order", () => {
  const { container } = render(
    <SheetColumns centre={[piece("lead", 1)]} right={[piece("tasks", 3)]} />,
  );
  const tasks = [...container.querySelectorAll<HTMLElement>(".sheet-piece")].at(
    -1,
  );
  expect(tasks?.style.getPropertyValue("--sheet-phone-order")).toBe("3");
});
