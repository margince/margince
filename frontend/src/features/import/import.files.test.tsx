/** @vitest-environment happy-dom */
// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import "@testing-library/jest-dom/vitest";

import { cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";
import { takesPress } from "../../design-system/pressable";
import { en as englishCopy } from "../../i18n/en";
import { ImportDropzone } from "./import.files";
import {
  formatFixture,
  jsonResponse,
  profile,
  render,
  run,
  stubRoutes,
  zipProfile,
} from "./import.testkit";
import { ImportWizardPage } from "./import.wizard";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("the files step", () => {
  // zipProfile: file_name "pipedrive-export.zip", suggested_source_name "pipedrive-export", parts companies.csv + contacts.csv
  it("detects each file's type, lets the reader change it, and refuses two files of one type", async () => {
    const user = userEvent.setup();
    stubRoutes({
      "POST /imports/sources": () => jsonResponse(zipProfile),
      "GET /imports/format": () => jsonResponse(formatFixture),
    });
    render(<ImportWizardPage />);
    await user.upload(
      await screen.findByLabelText(englishCopy["import.hub.uploadLabel"]),
      new File(["PK"], "pipedrive-export.zip"),
    );
    expect(await screen.findByDisplayValue("pipedrive-export")).toBeVisible();
    const companies = screen.getByRole("combobox", {
      name: "Record type for companies.csv",
    });
    expect(companies).toHaveTextContent("Companies");
    await user.click(
      screen.getByRole("combobox", { name: "Record type for contacts.csv" }),
    );
    await user.click(screen.getByRole("option", { name: "Companies" }));
    expect(screen.getByRole("button", { name: /Next/ })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    expect(
      screen.getByText(/companies\.csv and contacts\.csv are both Companies/),
    ).toBeVisible();
  });

  it("sends a ZIP without a type and a CSV with the type its name gives", async () => {
    const user = userEvent.setup();
    const sent = stubRoutes({
      "POST /imports/sources": () => jsonResponse(zipProfile),
    });
    render(<ImportWizardPage />);
    const zone = await screen.findByLabelText(
      englishCopy["import.hub.uploadLabel"],
    );
    await user.upload(zone, new File(["PK"], "crm.zip"));
    await screen.findByDisplayValue("pipedrive-export");
    expect(sent.find((s) => s.path === "POST /imports/sources")?.body).toEqual({
      file: "crm.zip",
    });

    cleanup();
    globalThis.location.hash = "";
    const again = stubRoutes();
    render(<ImportWizardPage />);
    await user.upload(
      await screen.findByLabelText(englishCopy["import.hub.uploadLabel"]),
      new File(["display_name\n"], "Companies.csv"),
    );
    await waitFor(() =>
      expect(
        again.find((s) => s.path === "POST /imports/sources")?.body,
      ).toEqual({ object: "company", file: "Companies.csv" }),
    );
  });

  it("names the files it left out, and why", async () => {
    const user = userEvent.setup();
    stubRoutes({ "POST /imports/sources": () => jsonResponse(zipProfile) });
    render(<ImportWizardPage />);
    await user.upload(
      await screen.findByLabelText(englishCopy["import.hub.uploadLabel"]),
      new File(["PK"], "x.zip"),
    );
    expect(
      await screen.findByText("products.csv: the name matches no record type"),
    ).toBeVisible();
  });

  it("starts a ZIP's source name from the last ZIP run, so a re-download updates", async () => {
    const user = userEvent.setup();
    stubRoutes({
      "POST /imports/sources": () => jsonResponse(zipProfile),
      "GET /imports": () =>
        jsonResponse({
          data: [
            { ...run, file_name: "leads.csv", source_name: "" },
            { ...run, file_name: "crm.zip", source_name: "crm" },
          ],
        }),
    });
    render(<ImportWizardPage />);
    const zone = await screen.findByLabelText(
      englishCopy["import.hub.uploadLabel"],
    );
    await waitFor(() => expect(globalThis.fetch).toHaveBeenCalled());
    await user.upload(zone, new File(["PK"], "crm (1).zip"));
    expect(await screen.findByDisplayValue("crm")).toBeVisible();
  });

  it("refuses Next while no file has a type", async () => {
    const user = userEvent.setup();
    stubRoutes({ "POST /imports/sources": () => jsonResponse(zipProfile) });
    render(<ImportWizardPage />);
    await user.upload(
      await screen.findByLabelText(englishCopy["import.hub.uploadLabel"]),
      new File(["PK"], "x.zip"),
    );
    for (const file of ["companies.csv", "contacts.csv"]) {
      await user.click(
        await screen.findByRole("combobox", {
          name: `Record type for ${file}`,
        }),
      );
      await user.click(
        screen.getByRole("option", { name: englishCopy["import.files.skip"] }),
      );
    }
    expect(screen.getByRole("button", { name: /Next/ })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    expect(
      screen.getByText(englishCopy["import.files.noneTyped"]),
    ).toBeVisible();
  });
});

describe("the files step of a single CSV", () => {
  async function dropLeads(answer: object = profile) {
    const user = userEvent.setup();
    stubRoutes({ "POST /imports/sources": () => jsonResponse(answer) });
    render(<ImportWizardPage />);
    await user.upload(
      await screen.findByLabelText(englishCopy["import.hub.uploadLabel"]),
      new File(["Email\n"], "leads.csv"),
    );
    await screen.findByLabelText("Source name");
    return user;
  }

  it("counts the rows the file holds, not the rows profiled", async () => {
    await dropLeads({ ...profile, rows_profiled: 500, row_count: 5000 });
    expect(screen.getByRole("columnheader", { name: "Rows" })).toBeVisible();
    expect(screen.getByRole("cell", { name: "5,000" })).toBeVisible();
    expect(screen.queryByRole("cell", { name: "500" })).toBeNull();
  });

  it("states the source name rule and stops the field at 80 characters", async () => {
    await dropLeads();
    const field = screen.getByLabelText("Source name");
    expect(field).toHaveAttribute("data-character-limit", "80");
    expect(field).toHaveAccessibleDescription(
      /letters A to Z, digits, spaces, dots, underscores and hyphens/,
    );
    expect(field).not.toHaveAttribute("aria-invalid");
  });

  it("marks a source name the server refuses and refuses Next with why", async () => {
    const user = await dropLeads();
    const field = screen.getByLabelText("Source name");
    await user.type(field, "wiz ünïcödé!");
    expect(field).toHaveAttribute("aria-invalid", "true");
    expect(field).toHaveAccessibleDescription(
      /The source name holds a character that is not allowed/,
    );
    expect(screen.getByRole("button", { name: /Next: map/ })).toHaveAttribute(
      "aria-disabled",
      "true",
    );
    await user.clear(field);
    await user.type(field, "crm export_2026-11.v2");
    expect(field).not.toHaveAttribute("aria-invalid");
    expect(takesPress(screen.getByRole("button", { name: /Next: map/ }))).toBe(
      true,
    );
  });
});

describe("a CSV-only drop zone", () => {
  it("names one CSV in its hint, never a ZIP", () => {
    render(<ImportDropzone csvOnly sizeLimitMb={10} onPick={vi.fn()} />);
    expect(screen.getByText("One CSV file. Up to 10 MB.")).toBeVisible();
    expect(screen.queryByText(/ZIP/)).toBeNull();
  });

  function drop(onPick: (file: File) => void, file: File) {
    render(<ImportDropzone csvOnly onPick={onPick} />);
    fireEvent.drop(
      screen.getByLabelText(englishCopy["import.hub.uploadLabel"]),
      {
        dataTransfer: { files: [file] },
      },
    );
  }

  it("refuses a dropped ZIP with a note and passes nothing on", () => {
    const onPick = vi.fn();
    drop(onPick, new File(["PK"], "crm.zip"));
    expect(onPick).not.toHaveBeenCalled();
    expect(screen.getByRole("alert")).toHaveTextContent(
      englishCopy["import.hub.csvOnly"],
    );
  });

  it("accepts a dropped CSV", () => {
    const onPick = vi.fn();
    drop(onPick, new File(["a,b"], "Calls.CSV"));
    expect(onPick).toHaveBeenCalledOnce();
    expect(screen.queryByRole("alert")).toBeNull();
  });
});
