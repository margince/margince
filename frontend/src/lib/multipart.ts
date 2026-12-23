// SPDX-License-Identifier: BUSL-1.1
// SPDX-FileCopyrightText: 2026 Gradion

import { throwProblem } from "./problem";
import { problemWithoutBody } from "./problembody";

// postMultipart sends a file upload and answers the parsed body, or throws the
// server's problem. The generated client serializes JSON only, so a file part
// is the one case that reaches the API through fetch by hand.
//
// `headers` carries what the endpoint declares beside the file, such as the
// If-Match precondition of a conditional upload.
//
// The body is `unknown` until a caller reads it. A 2xx whose body does not
// parse answers undefined: the server has stored the bytes, so it is not a
// failure.
export async function postMultipart(
  path: string,
  parts: Readonly<Record<string, string | Blob>>,
  headers?: Readonly<Record<string, string>>,
): Promise<unknown> {
  const body = new FormData();
  for (const [name, value] of Object.entries(parts)) {
    body.append(name, value);
  }
  // contract-fetch:allow multipart: the generated client cannot carry a file part
  const response = await fetch(path, {
    method: "POST",
    body,
    headers,
    credentials: "include",
  });
  const payload: unknown = await response.json().catch(() => undefined);
  if (!response.ok) {
    throwProblem(payload ?? problemWithoutBody(response.status));
  }
  return payload;
}

// postMultipartProgress is postMultipart for one large file, with the bytes
// sent reported as a fraction. fetch cannot report an upload, so this one case
// goes through XMLHttpRequest. A body that does not parse is a problem
// too, so a proxy's refusal is told apart from a dropped connection.
export function postMultipartProgress(
  path: string,
  file: File,
  onProgress: (fraction: number) => void,
): Promise<unknown> {
  return new Promise((resolve, reject) => {
    const request = new XMLHttpRequest();
    // contract-fetch:allow multipart: the generated client cannot carry a file part
    request.open("POST", path);
    request.withCredentials = true;
    request.upload.onprogress = (event) => {
      if (event.lengthComputable && event.total > 0) {
        onProgress(event.loaded / event.total);
      }
    };
    request.onerror = () => reject(new TypeError("upload failed"));
    request.onload = () => {
      let payload: unknown;
      try {
        payload = JSON.parse(request.responseText);
      } catch {
        payload = undefined;
      }
      if (request.status >= 200 && request.status < 300) {
        resolve(payload);
        return;
      }
      try {
        throwProblem(payload ?? problemWithoutBody(request.status));
      } catch (error) {
        reject(error);
      }
    };
    const body = new FormData();
    body.append("file", file);
    request.send(body);
  });
}
