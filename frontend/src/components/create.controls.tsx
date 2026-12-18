import { useQuery } from "@tanstack/react-query";
import { type ReactNode, useState } from "react";
import {
  Button,
  Field,
  type FieldControl,
  Textarea,
  TextInput,
} from "../design-system/atoms";
import { DateInput, isoOrBlank } from "../design-system/dateinput";
import {
  RecordPicker,
  type RecordPickerCandidate,
} from "../design-system/recordpicker";
import { SegmentedControl } from "../design-system/segmentedcontrol";
import {
  MultiSelect,
  Select,
  type SelectOption,
} from "../design-system/select";
import { useT } from "../i18n";
import type { MessageKey } from "../i18n/en";
import {
  type CreateField,
  fieldLabel,
  fieldOptions,
  type SubField,
} from "./create.fields";
import {
  joinMultiselectValue,
  splitMultiselectValue,
} from "./create.multiselect";

// The control half of a field row. The wrapping `Field` owns the label, id and
// described-by seam, so the wiring arrives whole as `control`. The picked
// candidate is held here: a searched record is usually on no page the form
// loaded, so `options` alone would name it by its id.
function ReferenceControl({
  field,
  searchTargets,
  control,
  value,
  setValue,
  resolved,
  t,
}: Readonly<{
  field: CreateField;
  searchTargets: NonNullable<CreateField["searchTargets"]>;
  control: FieldControl;
  value: string;
  setValue: (next: string) => void;
  // The record the stored value names, when the field can look it up.
  resolved?: RecordPickerCandidate | null;
  t: (key: MessageKey) => string;
}>) {
  const [picked, setPicked] = useState<RecordPickerCandidate | null>(null);
  // Forgotten once the value moves off it. A reset that later lands on the
  // same id is then named by the current options, not by a stale pick.
  if (picked && picked.id !== value) {
    setPicked(null);
  }
  const selected: RecordPickerCandidate | null = !value
    ? null
    : ((picked?.id === value ? picked : resolved) ?? {
        id: value,
        name:
          field.options?.find((option) => option.value === value)?.label ??
          value,
      });
  return (
    <>
      <RecordPicker
        id={control.id}
        aria-describedby={control["aria-describedby"]}
        aria-invalid={control["aria-invalid"]}
        searchTargets={searchTargets}
        selected={selected}
        onPick={(candidate) => {
          setPicked(candidate);
          setValue(candidate.id);
        }}
      />
      {value && !field.required && (
        <Button variant="link" onClick={() => setValue("")}>
          {t("field.unset")}
        </Button>
      )}
    </>
  );
}

// Looks the stored value's record up before the control names it. A separate
// component so only a field that can resolve needs a query client.
function ResolvedReferenceControl(
  props: Parameters<typeof ReferenceControl>[0] &
    Readonly<{ resolver: NonNullable<CreateField["resolveSelected"]> }>,
) {
  const { resolver, ...rest } = props;
  const found = useQuery({
    queryKey: ["field-record", resolver.scope, props.value],
    enabled: props.value !== "",
    queryFn: () => resolver.read(props.value),
  });
  return <ReferenceControl {...rest} resolved={found.data} />;
}

function referenceControl(
  field: CreateField,
  searchTargets: NonNullable<CreateField["searchTargets"]>,
  control: FieldControl,
  value: string,
  setValue: (next: string) => void,
  t: (key: MessageKey) => string,
): ReactNode {
  const reference = { field, searchTargets, control, value, setValue, t };
  return field.resolveSelected ? (
    <ResolvedReferenceControl {...reference} resolver={field.resolveSelected} />
  ) : (
    <ReferenceControl {...reference} />
  );
}

// A select: a segmented row when its few options stay in view, else a list.
function selectControl(
  field: CreateField | SubField,
  control: FieldControl,
  value: string,
  setValue: (next: string) => void,
  t: (key: MessageKey) => string,
  values: Record<string, string>,
): ReactNode {
  if ("segments" in field && field.segments) {
    return segmentsControl(field, field.segments, control, value, setValue, t);
  }
  // Optional fields can be cleared; preserve a caller's existing empty choice.
  const options =
    "optionsFor" in field ? fieldOptions(field, values) : (field.options ?? []);
  const clearable = options.some((option) => option.value === "");
  const blank: SelectOption[] =
    field.required || clearable ? [] : [{ value: "", label: t("field.unset") }];
  return (
    <Select
      {...control}
      value={value}
      onChange={setValue}
      options={[...blank, ...options]}
      // Nothing to choose from yet: the answer this list depends on has
      // not been given.
      disabled={
        "optionsFor" in field &&
        Boolean(field.optionsFor) &&
        options.length === 0
      }
    />
  );
}

// A required select drawn as one segmented row, each word led by its glyph.
function segmentsControl(
  field: CreateField,
  segments: NonNullable<CreateField["segments"]>,
  control: FieldControl,
  value: string,
  setValue: (next: string) => void,
  t: (key: MessageKey) => string,
): ReactNode {
  const options = field.options ?? [];
  return (
    <SegmentedControl
      label={fieldLabel(field, t)}
      options={options.map((option) => option.value)}
      labels={Object.fromEntries(
        options.map((option) => [option.value, option.label]),
      )}
      icons={segments.icons}
      describedBy={control["aria-describedby"]}
      invalid={control["aria-invalid"]}
      value={value}
      onChange={setValue}
    />
  );
}

// A date box, with the field's quick dates over it when it offers any.
function dateControl(
  field: CreateField | SubField,
  control: FieldControl,
  value: string,
  setValue: (next: string) => void,
  t: (key: MessageKey) => string,
): ReactNode {
  const box = (
    <DateInput
      {...control}
      value={isoOrBlank(value)}
      onChange={(event) => setValue(event.target.value)}
    />
  );
  if (!("presets" in field && field.presets)) {
    return box;
  }
  return (
    <div className="create-date-presets">
      <SegmentedControl
        label={fieldLabel(field, t)}
        options={field.presets.map((preset) => preset.value)}
        labels={Object.fromEntries(
          field.presets.map((preset) => [preset.value, preset.label]),
        )}
        value={value}
        onChange={setValue}
      />
      {box}
    </div>
  );
}

// The keyboard a number box asks for: a whole number has no decimal sign.
const TYPED_NUMBER_MODE: Partial<Record<string, "numeric" | "decimal">> = {
  number: "numeric",
  decimal: "decimal",
};

export function fieldControl(
  field: CreateField | SubField,
  control: FieldControl,
  value: string,
  setValue: (next: string) => void,
  t: (key: MessageKey) => string,
  // The form's current values, for a field whose choices depend on them.
  values: Record<string, string> = {},
): ReactNode {
  if ("searchTargets" in field && field.searchTargets) {
    return referenceControl(
      field,
      field.searchTargets,
      control,
      value,
      setValue,
      t,
    );
  }
  if (field.type === "select") {
    return selectControl(field, control, value, setValue, t, values);
  }
  if (field.type === "textarea") {
    return (
      <Textarea
        {...control}
        value={value}
        placeholder={field.placeholder}
        maxLength={field.maxLength}
        onChange={(event) => setValue(event.target.value)}
      />
    );
  }
  if (field.type === "date") {
    return dateControl(field, control, value, setValue, t);
  }
  return (
    <TextInput
      {...control}
      // A number is typed as text, because the record forms set noValidate.
      // A number box hands over "" for text it cannot read, so a typo would
      // save as no value. The field's validate reads the text instead.
      type={field.type === "email" ? "email" : "text"}
      inputMode={field.inputMode ?? TYPED_NUMBER_MODE[field.type ?? "text"]}
      autoComplete={field.autoComplete}
      maxLength={field.maxLength}
      value={value}
      placeholder={field.placeholder}
      onChange={(event) => setValue(event.target.value)}
    />
  );
}

// A control that a refusal said outside its own field also names: invalid,
// and described by each refusal's line.
export function withRefusals<T extends { "aria-describedby"?: string }>(
  control: T,
  refusalIds: readonly (string | undefined)[],
): T {
  const ids = refusalIds.filter((id): id is string => id !== undefined);
  if (ids.length === 0) return control;
  const described = [control["aria-describedby"], ...ids];
  return {
    ...control,
    "aria-invalid": true,
    "aria-describedby": described.filter(Boolean).join(" "),
  };
}

// A multiselect field writes its set back through the scalar string channel
// (`joinMultiselectValue`).
export function MultiselectField({
  field,
  value,
  setValue,
  labelHidden,
  error,
  refusalId,
}: Readonly<{
  field: CreateField;
  value: string;
  setValue: (next: string) => void;
  labelHidden?: boolean;
  error?: string;
  // A refusal said outside the field, such as its section's.
  refusalId?: string;
}>) {
  const t = useT();
  return (
    <Field
      label={fieldLabel(field, t)}
      labelHidden={labelHidden}
      required={field.required}
      hint={field.hint}
      error={error}
    >
      {(control) => (
        <MultiSelect
          {...withRefusals(control, [refusalId])}
          options={field.options ?? []}
          values={splitMultiselectValue(value, field.multiselectEncoding)}
          onChange={(next) =>
            setValue(joinMultiselectValue(next, field.multiselectEncoding))
          }
          placeholder={t("field.unset")}
        />
      )}
    </Field>
  );
}
