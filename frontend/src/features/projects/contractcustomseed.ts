// Seeding a form's CUSTOM half from a catalog that arrives on its own schedule.
//
// The core fields of a record form are seeded once, from the record. The custom
// fields cannot be: their catalog is a second read that can land after the form
// opens, change while it stays open, and be read against a different record than
// the one the form opened on. Three arrivals, and what a reader has already
// typed has to survive all of them.

import { useState } from "react";
import type { CreateField } from "../../components/create";
import {
  prefillFromRecord,
  seedMissingFields,
} from "../../components/edit.prefill";

export type CustomFieldSeed = Readonly<{
  open: boolean;
  /** The record the form is editing, or null while recording a new one. */
  recordId: string | null;
  /**
   * The record's custom slice, RAW.
   *
   * Raw because the write diffs the form against this baseline and converts it
   * itself — handing it an already-converted value converts a currency twice: a
   * stored 10000 reads as "100", re-converts to "1", and a genuine edit to 1
   * then compares EQUAL and disappears without a trace.
   */
  stored: Record<string, unknown>;
  formFields: CreateField[];
  /**
   * The catalog this draft is filled from, by column NAMES.
   *
   * Names and not a count: a catalog that swaps one field for another keeps the
   * same count, which would leave the draft holding a retired field's value
   * while the controls draw the new one.
   */
  catalogKey: string;
  /** What the controls hold now. */
  values: Record<string, string>;
  /** A different record: the whole custom half belongs to it. */
  replace: (
    values: Record<string, string>,
    baseline: Record<string, unknown>,
  ) => void;
  /** The same record, more fields: only the missing ones are seeded. */
  add: (
    values: Record<string, string>,
    baseline: Record<string, unknown>,
  ) => void;
}>;

/**
 * Keeps a form's custom values in step with the catalog, without overwriting
 * what the reader has typed.
 *
 * TWO events reach here and they take OPPOSITE answers, and conflating them is
 * what a hand-rolled version of this got wrong in both directions. A different
 * record replaces the custom half outright; a catalog that grew under the same
 * record seeds only what is missing, because everything already in there is
 * what the reader has been typing. Keyed on the catalog alone, a form handed a
 * different record showed blanks over its stored values; reseeding wholesale on
 * a catalog change threw an in-progress edit away.
 */
export function useSeededCustomFields(seed: CustomFieldSeed): void {
  const [seeded, setSeeded] = useState<{
    recordId: string | null;
    catalogKey: string;
  } | null>(null);
  const { open, recordId, catalogKey, formFields, stored, values } = seed;

  if (!open) {
    if (seeded !== null) {
      setSeeded(null);
    }
    return;
  }
  if (seeded?.recordId === recordId && seeded.catalogKey === catalogKey) {
    return;
  }
  setSeeded({ recordId, catalogKey });
  if (seeded?.recordId !== recordId) {
    seed.replace(prefillFromRecord(formFields, stored), stored);
    return;
  }
  const missing = seedMissingFields(formFields, stored, values);
  if (missing) {
    // The baseline grows with the form. A field the opening reading never
    // carried would otherwise make a genuine clear compare equal to it and
    // vanish from the patch — see seedMissingFields.
    seed.add(missing.form, missing.raw);
  }
}
