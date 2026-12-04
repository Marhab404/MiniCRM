import { httpDelete, httpPatch, httpPost } from "@/core/http";
import {
  type Contact,
  type ContactInput,
  contactInputSchema,
  contactSchema,
} from "@/modules/contacts";

export async function createContact(input: ContactInput): Promise<Contact> {
  const valid = contactInputSchema.parse(input);
  const payload = await httpPost<unknown>(
    "/api/v1/workspaces/current/contacts",
    valid,
  );
  return contactSchema.parse(payload);
}

export async function updateContact(
  contactId: string,
  input: ContactInput,
): Promise<Contact> {
  const valid = contactInputSchema.parse(input);
  const payload = await httpPatch<unknown>(
    `/api/v1/workspaces/current/contacts/${encodeURIComponent(contactId)}`,
    valid,
  );
  return contactSchema.parse(payload);
}

export async function deleteContact(contactId: string): Promise<void> {
  await httpDelete<void>(
    `/api/v1/workspaces/current/contacts/${encodeURIComponent(contactId)}`,
  );
}
