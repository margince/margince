// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { PAGE } from "./daily.press.sheet";

const encoder = new TextEncoder();

/** A PDF string in UTF-16 with its byte-order mark, so any title survives. */
function pdfText(words: string): string {
  let hex = "FEFF";
  for (let at = 0; at < words.length; at++)
    hex += words.charCodeAt(at).toString(16).padStart(4, "0");
  return `<${hex}>`;
}

type Bytes = Uint8Array<ArrayBuffer>;

/** What the PDF needs of a drawn page: its size and its JPEG. */
type Sheet = Pick<HTMLCanvasElement, "width" | "height" | "toBlob">;

function jpegOf(sheet: Sheet): Promise<Bytes> {
  return new Promise((resolve, reject) => {
    sheet.toBlob(
      (blob) => {
        if (!blob) {
          reject(new Error("The page could not be encoded."));
          return;
        }
        blob
          .arrayBuffer()
          .then((bytes) => resolve(new Uint8Array(bytes)), reject);
      },
      "image/jpeg",
      0.92,
    );
  });
}

/**
 * The pages as one PDF: each page is its drawn sheet, placed as a JPEG over
 * the whole of an A4 page. Nothing else is embedded, so the file stays small
 * and needs no fonts.
 */
export async function pdfOf(
  sheets: readonly Sheet[],
  title: string,
): Promise<Blob> {
  const parts: Bytes[] = [];
  const offsets: number[] = [];
  let size = 0;
  const write = (chunk: Bytes | string) => {
    const bytes = typeof chunk === "string" ? encoder.encode(chunk) : chunk;
    parts.push(bytes);
    size += bytes.length;
  };
  const object = (id: number, body: string, stream?: Bytes) => {
    offsets[id] = size;
    write(`${id} 0 obj\n${body}\n`);
    if (stream) {
      write("stream\n");
      write(stream);
      write("\nendstream\n");
    }
    write("endobj\n");
  };
  const images = await Promise.all(sheets.map(jpegOf));
  const kids = sheets.map((_, at) => `${4 + at * 3} 0 R`).join(" ");
  write("%PDF-1.4\n%\u00e2\u00e3\u00cf\u00d3\n");
  object(1, "<< /Type /Catalog /Pages 2 0 R >>");
  object(2, `<< /Type /Pages /Kids [${kids}] /Count ${sheets.length} >>`);
  object(3, `<< /Title ${pdfText(title)} /Creator ${pdfText(title)} >>`);
  sheets.forEach((sheet, at) => {
    const pageId = 4 + at * 3;
    const draw = encoder.encode(
      `q ${PAGE.width} 0 0 ${PAGE.height} 0 0 cm /Sheet Do Q`,
    );
    const jpeg = images[at] ?? new Uint8Array();
    object(
      pageId,
      `<< /Type /Page /Parent 2 0 R /MediaBox [0 0 ${PAGE.width} ${PAGE.height}] /Resources << /XObject << /Sheet ${pageId + 1} 0 R >> >> /Contents ${pageId + 2} 0 R >>`,
    );
    object(
      pageId + 1,
      `<< /Type /XObject /Subtype /Image /Width ${sheet.width} /Height ${sheet.height} /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /DCTDecode /Length ${jpeg.length} >>`,
      jpeg,
    );
    object(pageId + 2, `<< /Length ${draw.length} >>`, draw);
  });
  const xref = size;
  const count = 4 + sheets.length * 3;
  write(`xref\n0 ${count}\n0000000000 65535 f \n`);
  for (let id = 1; id < count; id++)
    write(`${String(offsets[id] ?? 0).padStart(10, "0")} 00000 n \n`);
  write(
    `trailer\n<< /Size ${count} /Root 1 0 R /Info 3 0 R >>\nstartxref\n${xref}\n%%EOF\n`,
  );
  return new Blob(parts, { type: "application/pdf" });
}
