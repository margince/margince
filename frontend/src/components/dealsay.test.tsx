/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { cleanup, render, screen } from "@testing-library/react";
import { afterEach, expect, it } from "vitest";
import { LocaleProvider } from "../i18n";
import { DealSay } from "./dealsay";

afterEach(cleanup);

it.each([true, false])(
  "keeps the buyer's quote out of the bubble Margince speaks in (inline %s)",
  (inline) => {
    render(
      <LocaleProvider initial="en">
        <DealSay
          words={{ said: "On hold.", quote: "“Next week.”" }}
          inline={inline}
        />
      </LocaleProvider>,
    );
    expect(screen.getByText("On hold.").closest("[data-voice]")).not.toBeNull();
    expect(screen.getByText("“Next week.”").closest("[data-voice]")).toBeNull();
  },
);
