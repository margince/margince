/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";
import { TypeGlyph } from "./librarykinds";

afterEach(cleanup);

describe("a record type's glyph", () => {
  it("is drawn for an extension's kind too, so its label lines up with the rest", () => {
    const { container } = render(<TypeGlyph type="ext:ledger:account" />);
    expect(container.querySelector("svg.library-glyph")).not.toBeNull();
  });
});
