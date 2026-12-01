// Usage: node frontend/scripts/fe-uat-summary.mjs <manifest.json>
// Prints the Markdown report of one fe-uat run, for a job summary.
import { existsSync, readFileSync } from "node:fs";
import { summaryOf } from "./lib/uat-summary.mjs";

const path = process.argv[2];
if (!path) {
  console.error(
    "usage: node frontend/scripts/fe-uat-summary.mjs <manifest.json>",
  );
  process.exit(2);
}
// The run step already failed when it wrote no manifest; this says so rather
// than printing a report of nothing.
if (!existsSync(path)) {
  console.log(
    "### Story plays: no report\n\nfe-uat ended before it wrote its manifest; the run step's log says why.",
  );
  process.exit(0);
}
console.log(summaryOf(JSON.parse(readFileSync(path, "utf8"))));
