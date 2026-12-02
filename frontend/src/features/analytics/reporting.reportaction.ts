import { api } from "../../api/client";
import type { Departure } from "../../lib/navigatefrom";
import { unwrap } from "../../lib/problem";
import type { useCreateReport } from "./reporting.create";
import { REPORT_NAME_CHARACTERS, type ReportAction } from "./reporting.model";

// Back must not reopen an archived report, and a snapshot leaves the reader on
// the edition they are reading.
export function leaveAfter(
  action: ReportAction,
  created: string | undefined,
  from: Departure,
): void {
  if (action.kind === "duplicate") {
    from.navigate({ screen: "analytics", id: "reports", id2: created });
  } else if (action.kind === "archive") {
    from.navigateReplacing({ screen: "analytics", id: "reports" });
  }
}

// Sends one report action and answers the report it leaves the reader on.
export async function sendReportAction(
  action: ReportAction,
  createReport: ReturnType<typeof useCreateReport>,
): Promise<{ reportId?: string }> {
  switch (action.kind) {
    case "duplicate": {
      const data = await createReport({
        name: (action.name ?? action.report.name).slice(
          0,
          REPORT_NAME_CHARACTERS,
        ),
        description: action.report.description,
        audience: "private",
        selection: action.report.selection,
      });
      return { reportId: data.id };
    }
    case "archive": {
      unwrap(
        await api.DELETE("/analytics/reports/{id}", {
          params: { path: { id: action.report.id } },
        }),
      );
      return {};
    }
    case "restore": {
      unwrap(
        await api.POST("/analytics/reports/{id}/restore", {
          params: { path: { id: action.report.id } },
        }),
      );
      return { reportId: action.report.id };
    }
    case "freeze": {
      unwrap(
        await api.POST("/analytics/reports/{id}/editions", {
          params: {
            path: { id: action.report.id },
            header: { "Idempotency-Key": action.key },
          },
        }),
      );
      return { reportId: action.report.id };
    }
  }
}
