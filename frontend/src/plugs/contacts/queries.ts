import { httpGet } from "@/core/http";
import {
  type Contact,
  type ContactListFilter,
  type ContactListResult,
  contactListResultSchema,
  contactSchema,
} from "@/modules/contacts";

export async function fetchContacts(
  filter: ContactListFilter,
  signal?: AbortSignal,
): Promise<ContactListResult> {
  const params = new URLSearchParams();
  if (filter.q) {
    params.set("q", filter.q);
  }
  if (filter.companyId) {
    params.set("companyId", filter.companyId);
  }
  params.set("sortBy", filter.sortBy);
  params.set("sortDir", filter.sortDir);
  params.set("page", String(filter.page));
  params.set("pageSize", String(filter.pageSize));

  const payload = await httpGet<unknown>(
    `/api/v1/workspaces/current/contacts?${params.toString()}`,
    { signal },
  );
  return contactListResultSchema.parse(payload);
}

export async function fetchContactById(
  contactId: string,
  signal?: AbortSignal,
): Promise<Contact> {
  const payload = await httpGet<unknown>(
    `/api/v1/workspaces/current/contacts/${encodeURIComponent(contactId)}`,
    { signal },
  );
  return contactSchema.parse(payload);
}
