// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";

import { cleanup, render, renderHook, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import {
  type RecordFocusCardProps,
  RecordFocusCardProvider,
  useRecordFocusCard,
} from "./recordfocuscard";

afterEach(cleanup);

it("has no card where no shell hosts one", () => {
  const { result } = renderHook(() => useRecordFocusCard());
  expect(result.current).toBeNull();
});

it("draws the hosted card for the record a surface names", () => {
  const host = ({ kind, id }: RecordFocusCardProps) => <p>{`${kind} ${id}`}</p>;
  function Surface() {
    return useRecordFocusCard()?.({ kind: "deal", id: "d-1" });
  }
  render(
    <RecordFocusCardProvider focus={host}>
      <Surface />
    </RecordFocusCardProvider>,
  );
  expect(screen.getByText("deal d-1")).toBeVisible();
});
