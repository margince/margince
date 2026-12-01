import { api } from "../api/client";
import type { components } from "../api/schema";
import {
  ownerRequestKey,
  type RequestRoute,
  useOwnerRequest,
  useOwnerRequestActions,
} from "./ownerrequestapi";

export type EditAccessRequest = components["schemas"]["EditAccessRequest"];

/** The record kinds a colleague may ask the owner for edit access to. */
export type EditAccessRecordType = EditAccessRequest["record_type"];

const PATH = "/records/{record_type}/{id}/edit-access-request";

const REQUEST_NAME = "edit-access-request";
const route: RequestRoute<EditAccessRecordType, EditAccessRequest> = {
  read: ({ recordType, id }) =>
    api.GET(PATH, { params: { path: { record_type: recordType, id } } }),
  send: ({ recordType, id }) =>
    api.POST(PATH, { params: { path: { record_type: recordType, id } } }),
  withdraw: ({ recordType, id }) =>
    api.DELETE(PATH, { params: { path: { record_type: recordType, id } } }),
};

export const editAccessRequestKey = (
  recordType: EditAccessRecordType,
  id: string,
) => ownerRequestKey(REQUEST_NAME, recordType, id);

/** The viewer's own open request for edit access, or null. */
export function useEditAccessRequest(
  recordType: EditAccessRecordType,
  id: string,
  enabled: boolean,
) {
  return useOwnerRequest(REQUEST_NAME, route, recordType, id, enabled);
}

/** Ask the record's owner for edit access, or take that request back. */
export function useEditAccessRequestActions() {
  return useOwnerRequestActions(REQUEST_NAME, route);
}
