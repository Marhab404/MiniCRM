"use client";

import { ApiError } from "@/core/errors";
import { EmptyState, ErrorState, LoadingState, notify } from "@/core/ui";
import {
  type CompanyOption,
  type Contact,
  ContactDetailCard,
  ContactFilters,
  ContactForm,
  type ContactInput,
  ContactList,
  type ContactListFilter,
  type ContactListResult,
} from "@/modules/contacts";
import { Alert, Button } from "@heroui/react";
import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { createContact, deleteContact, updateContact } from "./commands";
import { fetchContactById, fetchContacts } from "./queries";

export interface ContactsPanelProps {
  activeWorkspace: {
    id: string;
    name: string;
    role: string;
  } | null;
  companyOptions: ReadonlyArray<CompanyOption>;
}

const DEFAULT_FILTER: ContactListFilter = {
  q: "",
  companyId: "",
  sortBy: "createdAt",
  sortDir: "desc",
  page: 1,
  pageSize: 20,
};

export function ContactsPanel({
  activeWorkspace,
  companyOptions,
}: ContactsPanelProps) {
  const [filter, setFilter] = useState<ContactListFilter>(DEFAULT_FILTER);
  const [result, setResult] = useState<ContactListResult>({
    contacts: [],
    total: 0,
    page: 1,
    pageSize: 20,
  });
  const [isLoading, setIsLoading] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [formError, setFormError] = useState<string | null>(null);
  const [editingContact, setEditingContact] = useState<Contact | null>(null);
  const [selectedContact, setSelectedContact] = useState<Contact | null>(null);
  const [busyContactId, setBusyContactId] = useState<string | null>(null);

  const canMutate =
    activeWorkspace?.role === "ADMIN" || activeWorkspace?.role === "MANAGER";
  const workspaceId = activeWorkspace?.id ?? null;

  const loadContacts = useCallback(
    async (signal?: AbortSignal) => {
      if (!workspaceId) {
        setResult({ contacts: [], total: 0, page: 1, pageSize: 20 });
        setLoadError(null);
        setIsLoading(false);
        return;
      }

      setIsLoading(true);
      setLoadError(null);
      try {
        const res = await fetchContacts(filter, signal);
        if (!signal?.aborted) {
          setResult(res);
        }
      } catch (err) {
        if (err instanceof Error && err.name === "AbortError") {
          return;
        }
        setLoadError(
          err instanceof ApiError ? err.message : "Unable to load contacts.",
        );
      } finally {
        if (!signal?.aborted) {
          setIsLoading(false);
        }
      }
    },
    [workspaceId, filter],
  );

  useEffect(() => {
    const controller = new AbortController();
    void loadContacts(controller.signal);
    return () => controller.abort();
  }, [loadContacts]);

  async function handleSave(input: ContactInput) {
    setIsSubmitting(true);
    setFormError(null);
    try {
      if (editingContact) {
        const updated = await updateContact(editingContact.id, input);
        if (selectedContact?.id === updated.id) {
          setSelectedContact(updated);
        }
        setEditingContact(null);
        notify.success(`Updated ${updated.firstName} ${updated.lastName}`);
      } else {
        const created = await createContact(input);
        notify.success(`Created ${created.firstName} ${created.lastName}`);
      }
      await loadContacts();
    } catch (err) {
      const message =
        err instanceof ApiError ? err.message : "Unable to save contact.";
      setFormError(message);
      throw err;
    } finally {
      setIsSubmitting(false);
    }
  }

  async function handleView(contactId: string) {
    setBusyContactId(contactId);
    try {
      const details = await fetchContactById(contactId);
      setSelectedContact(details);
    } catch (err) {
      const message =
        err instanceof ApiError
          ? err.message
          : "Unable to load contact details.";
      notify.danger("Load failed", { description: message });
    } finally {
      setBusyContactId(null);
    }
  }

  async function handleDelete(contactId: string) {
    setBusyContactId(contactId);
    try {
      await deleteContact(contactId);
      if (selectedContact?.id === contactId) {
        setSelectedContact(null);
      }
      if (editingContact?.id === contactId) {
        setEditingContact(null);
      }
      notify.success("Contact deleted");
      await loadContacts();
    } catch (err) {
      const message =
        err instanceof ApiError ? err.message : "Unable to delete contact.";
      notify.danger("Delete failed", { description: message });
    } finally {
      setBusyContactId(null);
    }
  }

  if (!activeWorkspace) {
    return (
      <EmptyState
        title="No active workspace selected"
        description="Select or create a workspace to manage its contacts."
        action={
          <Link href="/workspaces">
            <Button size="sm">Choose workspace</Button>
          </Link>
        }
      />
    );
  }

  return (
    <div className="space-y-6">
      {canMutate ? (
        <ContactForm
          key={editingContact?.id ?? "new"}
          initialContact={editingContact}
          companyOptions={companyOptions}
          onSubmit={handleSave}
          onCancel={
            editingContact
              ? () => {
                  setEditingContact(null);
                  setFormError(null);
                }
              : undefined
          }
          isSubmitting={isSubmitting}
          error={formError}
        />
      ) : (
        <Alert status="accent">
          <Alert.Content>
            <Alert.Description>
              You have read-only access to contacts in {activeWorkspace.name}.
              Only ADMIN and MANAGER roles can create, edit, or delete records.
            </Alert.Description>
          </Alert.Content>
        </Alert>
      )}

      {selectedContact ? (
        <ContactDetailCard
          contact={selectedContact}
          canMutate={Boolean(canMutate)}
          onEdit={(contact) => {
            setEditingContact(contact);
            setFormError(null);
          }}
          onClose={() => setSelectedContact(null)}
        />
      ) : null}

      <ContactFilters
        filter={filter}
        companyOptions={companyOptions}
        isLoading={isLoading}
        onApply={(next) => {
          setFilter((prev) => ({
            ...prev,
            ...next,
            page: 1,
          }));
        }}
      />

      {isLoading ? (
        <LoadingState label="Loading contacts..." />
      ) : loadError ? (
        <ErrorState
          title="Contacts unavailable"
          message={loadError}
          onRetry={() => {
            void loadContacts();
          }}
        />
      ) : (
        <ContactList
          contacts={result.contacts}
          total={result.total}
          page={result.page}
          pageSize={result.pageSize}
          canMutate={Boolean(canMutate)}
          busyContactId={busyContactId}
          onView={(contactId) => {
            void handleView(contactId);
          }}
          onEdit={(contact) => {
            setEditingContact(contact);
            setFormError(null);
          }}
          onDelete={handleDelete}
          onPageChange={(nextPage) => {
            setFilter((prev) => ({ ...prev, page: nextPage }));
          }}
        />
      )}
    </div>
  );
}
