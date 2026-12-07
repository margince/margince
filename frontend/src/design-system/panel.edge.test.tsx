/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render } from "@testing-library/react";
import { type RefObject, useEffect } from "react";
import { afterEach, expect, it } from "vitest";
import { Panel, usePanelEdge, usePanelTitle } from "./panel";

afterEach(cleanup);

type Edge = RefObject<HTMLElement | null> | null;

function ReportsEdge({ onEdge }: Readonly<{ onEdge: (edge: Edge) => void }>) {
  const edge = usePanelEdge();
  useEffect(() => {
    onEdge(edge);
  }, [edge, onEdge]);
  return null;
}

it("hands a control inside a Panel the Panel's own box", () => {
  const seen: { edge: Edge } = { edge: null };
  const { container } = render(
    <Panel title="Brand">
      <ReportsEdge
        onEdge={(edge) => {
          seen.edge = edge;
        }}
      />
    </Panel>,
  );
  expect(seen.edge?.current).toBe(container.querySelector("section.panel"));
});

it("hands the same box to a control in the title band, the verbs and the foot", () => {
  const seen: Edge[] = [];
  const report = (edge: Edge) => {
    seen.push(edge);
  };
  const { container } = render(
    <Panel
      title="Brand"
      titleAction={<ReportsEdge onEdge={report} />}
      actions={<ReportsEdge onEdge={report} />}
      footer={<ReportsEdge onEdge={report} />}
    >
      <p>Body</p>
    </Panel>,
  );
  const box = container.querySelector("section.panel");
  expect(seen.map((edge) => edge?.current)).toEqual([box, box, box]);
});

it("hands a control outside any Panel nothing", () => {
  const seen: { edge: Edge } = { edge: { current: null } };
  render(
    <ReportsEdge
      onEdge={(edge) => {
        seen.edge = edge;
      }}
    />,
  );
  expect(seen.edge).toBeNull();
});

type TitleFound = HTMLElement | null | undefined;

// The finder reads the DOM, so it is asked after commit, as a dialog asks it on close.
function ReportsTitle({
  onTitle,
}: Readonly<{ onTitle: (title: TitleFound) => void }>) {
  const findTitle = usePanelTitle();
  useEffect(() => {
    onTitle(findTitle());
  });
  return null;
}

it("finds the title of the Panel a control is drawn in", () => {
  const seen: { title: TitleFound } = { title: undefined };
  render(
    <Panel title="Brand">
      <ReportsTitle
        onTitle={(title) => {
          seen.title = title;
        }}
      />
    </Panel>,
  );
  expect(seen.title?.textContent).toBe("Brand");
  expect(seen.title?.classList.contains("panel-title")).toBe(true);
});

it("finds no title for a control in an untitled Panel or outside any Panel", () => {
  const seen: TitleFound[] = [];
  const report = (title: TitleFound) => {
    seen.push(title);
  };
  render(
    <>
      <Panel>
        <ReportsTitle onTitle={report} />
      </Panel>
      <ReportsTitle onTitle={report} />
    </>,
  );
  expect(seen).toEqual([null, null]);
});
