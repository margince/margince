import { DialogCancel } from "../../design-system/dialogcancel";
import "./reporting.css";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useId, useState } from "react";
import { api } from "../../api/client";
import type { components } from "../../api/schema";
import { ifMatch } from "../../api/version";
import { AppLink } from "../../design-system/applink";
import { Button, Field } from "../../design-system/atoms";
import { ErrorLine } from "../../design-system/errorline";
import { Heading } from "../../design-system/heading";
import { Modal } from "../../design-system/modal";
import { Select } from "../../design-system/select";
import { clockOrBlank, TimeInput } from "../../design-system/timeinput";
import { formatAnalyticsNumber } from "../../format/format";
import { dateTimeFormat } from "../../format/formatters";
import { useLocale, usePlural, useT } from "../../i18n";
import { useCan } from "../../lib/capability";
import { throwProblem } from "../../lib/problem";
import { routeHash } from "../../lib/router";
import { scopeName } from "./analytics.context";
import type { ReportingReport } from "./reporting.model";
import { useReportingCatalog } from "./reporting.queries";

type Schedule = components["schemas"]["ReportingSchedule"];
type Input = components["schemas"]["ReportingScheduleInput"];
export function ReportingScheduleDialog({
  report,
  schedule,
  timezone,
  onClose,
}: Readonly<{
  report: ReportingReport;
  schedule?: Schedule;
  timezone: string;
  onClose: () => void;
}>) {
  const t = useT();
  const { locale } = useLocale();
  const id = useId();
  const formId = useId();
  const client = useQueryClient();
  const [definition, setDefinition] = useState<Input>(
    schedule?.definition ?? {
      report_revision: report.revision,
      frequency: "weekly",
      day: 1,
      local_time: "09:00",
      enabled: false,
    },
  );
  const canRetention = useCan("retention_policy", "read");
  const readiness = useReportingCatalog();
  const ready = readiness.data?.schedule_ready === true;
  const retentionDays = readiness.data?.edition_retention_days;
  const plural = usePlural();
  const write = useMutation({
    mutationFn: async ({
      reportId,
      previous,
      input,
    }: {
      reportId: string;
      previous?: Schedule;
      input: Input;
    }) => {
      const result = previous
        ? await api.PATCH("/analytics/schedules/{id}", {
            params: {
              path: { id: previous.id },
              ...ifMatch(previous.version),
            },
            body: input,
          })
        : await api.POST("/analytics/reports/{id}/schedules", {
            params: { path: { id: reportId } },
            body: input,
          });
      if (result.error) throwProblem(result.error);
      return result.data;
    },
    onSuccess: async () => {
      await client.invalidateQueries({
        queryKey: ["reporting-schedules", report.id],
      });
      await client.invalidateQueries({ queryKey: ["reporting-reports"] });
      onClose();
    },
  });
  const dayValue = String(definition.day);
  const days = Array.from(
    { length: definition.frequency === "weekly" ? 7 : 31 },
    (_, index) => ({
      value: String(index + 1),
      label:
        definition.frequency === "weekly"
          ? dateTimeFormat(locale, {
              weekday: "long",
              timeZone: "UTC",
            }).format(new Date(Date.UTC(2026, 0, 5 + index)))
          : String(index + 1),
    }),
  );
  return (
    <Modal open onClose={onClose} labelledBy={id} intent="form">
      <Heading size="large" id={id} className="t-h2 modal-title">
        {t("reporting.schedule")} · {report.name}
      </Heading>
      <form
        id={formId}
        className="form-stack"
        onSubmit={(event) => {
          event.preventDefault();
          write.mutate({
            reportId: report.id,
            previous: schedule,
            input: { ...definition, enabled: true },
          });
        }}
      >
        <p>
          {scopeName(report.selection.scope, t)} ·{" "}
          {t(`reporting.${report.audience}`)} · {timezone}
        </p>
        <p className="t-caption">{t("reporting.scheduleResult")}</p>
        {readiness.isSuccess && !ready && (
          <p role="status">{t("reporting.scheduleSetup")}</p>
        )}
        {ready && retentionDays !== undefined && (
          <p className="t-caption">
            {plural("reporting.editionRetention", retentionDays, {
              count: formatAnalyticsNumber(retentionDays, locale),
            })}
          </p>
        )}
        {readiness.isSuccess && !ready && canRetention && (
          <AppLink
            className="btn btn-link"
            href={routeHash({ screen: "settings", id: "retention" })}
          >
            {t("reporting.retentionSettings")}
          </AppLink>
        )}
        <ErrorLine error={readiness.error} />
        {definition.report_revision !== report.revision && (
          <div>
            <p>{t("reporting.pinnedSettings")}</p>
            <Button
              variant="link"
              onClick={() =>
                setDefinition({
                  ...definition,
                  report_revision: report.revision,
                })
              }
            >
              {t("reporting.useCurrentSettings")}
            </Button>
          </div>
        )}
        <Field label={t("reporting.frequency")}>
          {(field) => (
            <Select
              {...field}
              value={definition.frequency}
              options={[
                { value: "weekly", label: t("reporting.weekly") },
                { value: "monthly", label: t("reporting.monthly") },
              ]}
              onChange={(value) => {
                if (value === "weekly" || value === "monthly")
                  setDefinition({ ...definition, frequency: value, day: 1 });
              }}
            />
          )}
        </Field>
        <Field label={t("reporting.day")}>
          {(field) => (
            <Select
              {...field}
              value={dayValue}
              options={days}
              onChange={(value) =>
                setDefinition({ ...definition, day: Number(value) })
              }
            />
          )}
        </Field>
        <Field label={t("reporting.time")} required>
          {(field) => (
            <TimeInput
              {...field}
              value={clockOrBlank(definition.local_time)}
              onChange={(event) =>
                setDefinition({
                  ...definition,
                  local_time: event.target.value,
                })
              }
            />
          )}
        </Field>
        <ErrorLine error={write.error} />
      </form>
      <div className="actions">
        <DialogCancel variant="ghost" onClose={onClose}>
          {t("reporting.cancel")}
        </DialogCancel>
        <Button
          variant="ghost"
          disabled={write.isPending}
          onClick={() =>
            write.mutate({
              reportId: report.id,
              previous: schedule,
              input: { ...definition, enabled: false },
            })
          }
        >
          {t("reporting.savePaused")}
        </Button>
        <Button
          type="submit"
          form={formId}
          disabled={write.isPending || !ready}
        >
          {t(
            schedule?.definition.enabled
              ? "reporting.updateSchedule"
              : "reporting.activateSchedule",
          )}
        </Button>
      </div>
    </Modal>
  );
}
