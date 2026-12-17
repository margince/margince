import { useQuery } from "@tanstack/react-query";
import { useEffect, useId, useRef } from "react";
import { api } from "../../api/client";
import {
  Button,
  Field,
  type FieldControl,
  Modal,
  SectionHeader,
  TextInput,
} from "../../design-system/atoms";
import { Callout } from "../../design-system/callout";
import { DialogCancel } from "../../design-system/dialogcancel";
import {
  DrawerBody,
  DrawerFoot,
  DrawerHead,
} from "../../design-system/drawerbands";
import { Heading } from "../../design-system/heading";
import { LanguageSelect } from "../../design-system/languageselect";
import { WriteRefused } from "../../design-system/querystates";
import { Select } from "../../design-system/select";
import { formatNumber, identifierNumber, monthName } from "../../format/format";
import { lockFor } from "../../format/settinglocks";
import { LOCALES, type Locale, useLocale, usePlural, useT } from "../../i18n";
import { useCurrencyNote } from "../../lib/installation-settings.currency";
import { unwrap } from "../../lib/problem";
import { fiscalYearLabel } from "./fiscalyear";
import type {
  EditedFact,
  InstallationPart,
  InstallationSettings,
} from "./installation-settings";
import { ForecastRuleFields } from "./installation-settings.forecastfields";
import { RegionalSettingsFields } from "./installation-settings.regional";

// The twelve months a fiscal year may start in, as the picker offers them.
// Derived rather than typed out, so the list cannot go short of twelve.
const MONTHS = Array.from({ length: 12 }, (_, index) => index + 1);

// The fiscal-year row's own answer: the month it starts, and what a report will
// then be labelled. It shows April with FY2026/27 rather than "4", because the
// admin is deciding what their reports will say. This is the only place they
// see it before saving.
//
// The example year is a parameter rather than `new Date()` read in here. The
// caller holds the clock, so a test can state which year it asserts against.
// The daily fe-clock-drift lane runs this suite 200 days ahead. With the year
// passed in, it does not fail a correct string every new year.
//
// A month outside the range one to twelve renders as itself. As with a stray
// language code, the contract and the setting both refuse it. But a row written
// straight into the settings table can hold anything. Showing the raw value says
// what is stored; a blank row hides it.
export function fiscalYearStartSummary(
  month: number,
  locale: Locale,
  exampleYear: number,
): string {
  if (!Number.isInteger(month) || month < 1 || month > 12) {
    return String(month);
  }
  return `${monthName(month, locale)} (${fiscalYearLabel(month, exampleYear)})`;
}

// The form a tab's rows lead to: the facts of that tab, one submit. The patch
// sends only the fields that changed, so a save never touches a frozen currency
// nobody edited.
export function InstallationProfileDialog({
  part,
  settings,
  draft,
  focus,
  canManage,
  dirty,
  pending,
  refused,
  lockRefused,
  formRef,
  blanketError,
  describe: describedBy,
  onChange,
  onClose,
  onSubmit,
}: Readonly<{
  /** The tab the dialog opened from, which decides the facts it holds. */
  part: InstallationPart;
  settings: InstallationSettings;
  draft: InstallationSettings;
  /** Which field the reader pressed Edit on, and so where focus lands. */
  focus: EditedFact;
  canManage: boolean;
  dirty: boolean;
  pending: boolean;
  refused: ReadonlyMap<string, string>;
  /** The base currency's refusal words its lock, so its hint stays hidden. */
  lockRefused: boolean;
  // The form's ref, where a refused save looks for the field to focus.
  formRef: (form: HTMLFormElement | null) => void;
  blanketError: string | null;
  describe: (control: FieldControl) => string | undefined;
  onChange: (next: InstallationSettings) => void;
  /** Discards the draft. Cancel calls it at once; the X, Escape and the backdrop ask first. */
  onClose: () => void;
  onSubmit: () => void;
}>) {
  const t = useT();
  const currencyNote = useCurrencyNote();
  const lockOf = (fact: EditedFact) =>
    lockFor(settings.locks, `installation.${fact}`, t);
  const baseLanguage = lockOf("base_language");
  const fiscalYearStart = lockOf("fiscal_year_start_month");
  const { locale } = useLocale();
  const titleId = useId();
  const formId = useId();
  // Focus lands on the field whose Edit was pressed. Not `autoFocus`: the a11y
  // lint refuses it.
  const asked = useRef<HTMLInputElement>(null);
  // A `Select` takes no ref, so its trigger is found by the `data-fact` it
  // edits: a query for the role alone returns whichever combobox renders first.
  const form = useRef<HTMLFormElement>(null);
  useEffect(() => {
    const picker = form.current?.querySelector<HTMLElement>(
      `[data-fact="${focus}"] [role="combobox"]`,
    );
    if (picker) {
      picker.focus();
      return;
    }
    asked.current?.focus();
  }, [focus]);
  return (
    <Modal
      open
      onClose={onClose}
      labelledBy={titleId}
      intent="drawer"
      unsaved={dirty}
    >
      <DrawerHead>
        <Heading size="large" id={titleId} className="t-h2">
          {t(
            part === "forecast"
              ? "installationSettings.forecastTitle"
              : "settings.part.company.regional",
          )}
        </Heading>
      </DrawerHead>
      <DrawerBody>
        <form
          id={formId}
          ref={(node) => {
            form.current = node;
            formRef(node);
          }}
          className="form-stack"
          noValidate
          onSubmit={(event) => {
            event.preventDefault();
            onSubmit();
          }}
        >
          {part === "regional" && (
            <>
              <Field
                label={t("installationSettings.timezone")}
                hint={t("installationSettings.timezoneHint")}
                error={refused.get("timezone")}
              >
                {(control) => (
                  <TextInput
                    {...control}
                    aria-describedby={describedBy(control)}
                    ref={focus === "timezone" ? asked : undefined}
                    value={draft.timezone}
                    disabled={!canManage}
                    onChange={(event) =>
                      onChange({ ...draft, timezone: event.target.value })
                    }
                  />
                )}
              </Field>

              {/* A section inside the dialog's own heading: the currency rule needs
                the room to be explained, and level 3 is what keeps that from
                minting a second heading at the dialog's own rank. */}
              <SectionHeader
                level={3}
                title={t("installationSettings.currencyTitle")}
              />
              <Field
                label={t("installationSettings.baseCurrency")}
                hint={lockRefused ? undefined : currencyNote(settings)}
                error={refused.get("base_currency")}
              >
                {(control) => (
                  <TextInput
                    {...control}
                    aria-describedby={describedBy(control)}
                    ref={focus === "base_currency" ? asked : undefined}
                    value={draft.base_currency}
                    disabled={!canManage || settings.base_currency_locked}
                    onChange={(event) =>
                      onChange({ ...draft, base_currency: event.target.value })
                    }
                  />
                )}
              </Field>

              <RegionalSettingsFields
                locks={settings.locks}
                draft={draft}
                canManage={canManage}
                refused={refused}
                onChange={onChange}
              />
              <div data-fact="base_language">
                <Field
                  label={t("installationSettings.baseLanguage")}
                  hint={
                    baseLanguage.disabled
                      ? baseLanguage.reason
                      : t("installationSettings.baseLanguageHint")
                  }
                  error={refused.get("base_language")}
                >
                  {(control) => (
                    <LanguageSelect
                      {...control}
                      // `control.id` is spread through UNCHANGED: `Field` renders its
                      // label with `htmlFor` pointing at it, so replacing it would
                      // leave the combobox with no accessible name. The focus effect
                      // reads that same id back out of the DOM.
                      aria-describedby={describedBy(control)}
                      languages={LOCALES}
                      value={draft.base_language}
                      disabled={!canManage || baseLanguage.disabled}
                      onChange={(picked) =>
                        onChange({ ...draft, base_language: picked })
                      }
                    />
                  )}
                </Field>
              </div>

              <div data-fact="fiscal_year_start_month">
                <Field
                  label={t("installationSettings.fiscalYearStart")}
                  hint={
                    fiscalYearStart.disabled
                      ? fiscalYearStart.reason
                      : t("installationSettings.fiscalYearStartHint")
                  }
                  error={refused.get("fiscal_year_start_month")}
                >
                  {(control) => (
                    <Select
                      {...control}
                      aria-describedby={describedBy(control)}
                      value={identifierNumber(draft.fiscal_year_start_month)}
                      disabled={!canManage || fiscalYearStart.disabled}
                      // Twelve months, each labelled with what a report would then be
                      // called, such as April with FY2026/27. A bare number would make the admin work out the
                      // consequence of every option; this states it.
                      options={MONTHS.map((month) => ({
                        value: identifierNumber(month),
                        label: fiscalYearStartSummary(
                          month,
                          locale,
                          new Date().getFullYear(),
                        ),
                      }))}
                      // `Select` reports a string. Narrowed back through MONTHS rather
                      // than parsed, so an answer the control never offered cannot
                      // reach the draft.
                      onChange={(next) => {
                        const picked = MONTHS.find(
                          (month) => String(month) === next,
                        );
                        if (picked) {
                          onChange({
                            ...draft,
                            fiscal_year_start_month: picked,
                          });
                        }
                      }}
                    />
                  )}
                </Field>
              </div>

              {draft.fiscal_year_start_month !==
                settings.fiscal_year_start_month && (
                <FiscalYearImpact enabled={canManage} />
              )}
            </>
          )}

          {part === "forecast" && (
            <ForecastRuleFields
              locks={settings.locks}
              draft={draft}
              canManage={canManage}
              refused={refused}
              describe={describedBy}
              thresholdRef={
                focus === "forecast_likely_threshold" ? asked : undefined
              }
              onChange={onChange}
            />
          )}

          {/* Only what no field claimed: a refusal on the input and again below
              states one problem twice, and the second is what nobody reads. */}
          <WriteRefused
            titleKey="installationSettings.saveFailed"
            message={blanketError}
          />
        </form>
      </DrawerBody>
      <DrawerFoot className="actions">
        <DialogCancel variant="ghost" type="button" onClose={onClose}>
          {t("create.cancel")}
        </DialogCancel>
        <Button
          type="submit"
          form={formId}
          variant="primary"
          disabled={!pending && (!canManage || !dirty)}
          pending={pending}
          busyLabel={t("common.saving")}
        >
          {t("installationSettings.save")}
        </Button>
      </DrawerFoot>
    </Modal>
  );
}

/**
 * What a new fiscal start does to saved work, counted before the admin saves
 * it. Saved periods keep their dates. Reports that read this quarter follow
 * the new start.
 */
function FiscalYearImpact({ enabled }: Readonly<{ enabled: boolean }>) {
  const t = useT();
  const plural = usePlural();
  const { locale } = useLocale();
  const impact = useQuery({
    queryKey: ["installation-fiscal-year-impact"],
    enabled,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET("/installation/settings/fiscal-year-impact", { signal }),
      ),
  });
  if (!enabled || impact.isError) return null;
  return (
    <Callout tone="info" title={t("installationSettings.fiscalImpactTitle")}>
      {impact.isPending ? (
        t("installationSettings.fiscalImpactLoading")
      ) : (
        <>
          <p>
            {plural(
              "installationSettings.fiscalImpactQuestions",
              impact.data.saved_questions,
              { count: formatNumber(impact.data.saved_questions, locale) },
            )}
          </p>
          <p>
            {plural(
              "installationSettings.fiscalImpactKept",
              impact.data.reports_with_kept_periods,
              {
                count: formatNumber(
                  impact.data.reports_with_kept_periods,
                  locale,
                ),
              },
            )}
          </p>
          <p>
            {plural(
              "installationSettings.fiscalImpactRelative",
              impact.data.reports_with_relative_periods,
              {
                count: formatNumber(
                  impact.data.reports_with_relative_periods,
                  locale,
                ),
              },
            )}
          </p>
        </>
      )}
    </Callout>
  );
}
