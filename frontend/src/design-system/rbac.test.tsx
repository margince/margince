/** @vitest-environment happy-dom */
import "@testing-library/jest-dom/vitest";
import { cleanup, render, screen } from "@testing-library/react";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it } from "vitest";
import { type Locale, LocaleProvider } from "../i18n";
import { en as englishCopy } from "../i18n/en";
import { FieldGuard, RoleBadge } from "./rbac";

afterEach(cleanup);

const renderIn = (locale: Locale, ui: ReactNode) =>
  render(<LocaleProvider initial={locale}>{ui}</LocaleProvider>);

describe("RoleBadge", () => {
  it("renders seeded role keys as localized labels", () => {
    renderIn(
      "en",
      <>
        <RoleBadge roleKey="admin" />
        <RoleBadge roleKey="read_only" />
      </>,
    );
    expect(screen.getByText("Admin")).toBeTruthy();
    expect(screen.getByText("Read-only")).toBeTruthy();
    expect(screen.queryByText("read_only")).toBeNull();
  });

  it("localizes to German", () => {
    renderIn(
      "de",
      <>
        <RoleBadge roleKey="rep" />
        <RoleBadge roleKey="read_only" />
      </>,
    );
    expect(screen.getByText("Mitglied")).toBeTruthy();
    expect(screen.getByText("Nur Lesezugriff")).toBeTruthy();
  });

  it("shows a workspace-defined role by the name its admin gave it", () => {
    renderIn(
      "en",
      <RoleBadge roleKey="custom_sales_assistant" name="Sales assistant" />,
    );
    expect(screen.getByText("Sales assistant")).toBeTruthy();
    expect(screen.queryByText("custom_sales_assistant")).toBeNull();
  });

  it("keeps the translation of a seeded role whatever name it is sent", () => {
    renderIn("de", <RoleBadge roleKey="rep" name="Rep" />);
    expect(screen.getByText("Mitglied")).toBeTruthy();
  });

  it("falls back to the raw key for a workspace-defined role — never invented copy", () => {
    renderIn("en", <RoleBadge roleKey="field_marketing" />);
    expect(screen.getByText("field_marketing")).toBeTruthy();
  });
});

describe("FieldGuard", () => {
  it("masked draws the eye every withheld value draws, never the value", () => {
    const { container } = renderIn(
      "en",
      <FieldGuard mode="masked">mgp_secret</FieldGuard>,
    );
    expect(container.querySelector(".withheld-mark > svg")).not.toBeNull();
    expect(screen.getByText(englishCopy["state.withheld"])).toHaveClass(
      "sr-only",
    );
    expect(screen.queryByText(/mgp_secret/)).toBeNull();
  });

  it("visible passes the value through without a mask node", () => {
    renderIn("en", <FieldGuard mode="visible">plain value</FieldGuard>);
    expect(screen.getByText("plain value")).toBeTruthy();
    expect(screen.queryByText(englishCopy["state.withheld"])).toBeNull();
  });
});
