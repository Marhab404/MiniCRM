"use client";

import { AlertDialog, Button, Chip, EmptyState, Table } from "@heroui/react";
import { useState } from "react";
import type { Contact } from "../types";

export interface ContactListProps {
  contacts: ReadonlyArray<Contact>;
  total: number;
  page: number;
  pageSize: number;
  canMutate: boolean;
  busyContactId: string | null;
  onView: (contactId: string) => void;
  onEdit: (contact: Contact) => void;
  onDelete: (contactId: string) => Promise<void>;
  onPageChange: (nextPage: number) => void;
}

export function ContactList({
  contacts,
  total,
  page,
  pageSize,
  canMutate,
  busyContactId,
  onView,
  onEdit,
  onDelete,
  onPageChange,
}: ContactListProps) {
  const [confirmTarget, setConfirmTarget] = useState<Contact | null>(null);

  if (contacts.length === 0) {
    return (
      <EmptyState className="flex flex-col items-center justify-center gap-2 rounded-[var(--crm-radius-lg)] border border-dashed border-[var(--crm-border)] bg-[var(--crm-surface)] p-8 text-center">
        <p className="text-base font-semibold text-[var(--crm-ink)]">
          No contacts found
        </p>
        <p className="text-sm text-[var(--crm-ink-muted)]">
          Add your first contact or adjust your active search filters.
        </p>
      </EmptyState>
    );
  }

  const totalPages = Math.max(1, Math.ceil(total / pageSize));

  return (
    <>
      <div className="space-y-4">
        <Table className="rounded-[var(--crm-radius-lg)] border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
          <Table.ScrollContainer>
            <Table.Content aria-label="Workspace contacts">
              <Table.Header className="text-[var(--crm-ink)]">
                <Table.Column isRowHeader className="text-[var(--crm-ink)]">
                  Contact
                </Table.Column>
                <Table.Column className="text-[var(--crm-ink)]">
                  Company
                </Table.Column>
                <Table.Column className="text-[var(--crm-ink)]">
                  Job title
                </Table.Column>
                <Table.Column className="text-[var(--crm-ink)]">
                  Email
                </Table.Column>
                <Table.Column className="text-[var(--crm-ink)]">
                  Phone
                </Table.Column>
                <Table.Column className="text-[var(--crm-ink)]">
                  Actions
                </Table.Column>
              </Table.Header>
              <Table.Body>
                {contacts.map((contact) => {
                  const fullName = `${contact.firstName} ${contact.lastName}`;
                  const isBusy = busyContactId === contact.id;
                  return (
                    <Table.Row key={contact.id}>
                      <Table.Cell className="font-medium text-[var(--crm-ink)]">
                        {fullName}
                      </Table.Cell>
                      <Table.Cell>
                        {contact.companyName ? (
                          <Chip size="sm" variant="soft">
                            <Chip.Label>{contact.companyName}</Chip.Label>
                          </Chip>
                        ) : (
                          <span className="text-xs text-[var(--crm-ink-muted)]">
                            —
                          </span>
                        )}
                      </Table.Cell>
                      <Table.Cell className="text-xs text-[var(--crm-ink-muted)]">
                        {contact.jobTitle || "—"}
                      </Table.Cell>
                      <Table.Cell className="text-xs text-[var(--crm-ink-muted)]">
                        {contact.email || "—"}
                      </Table.Cell>
                      <Table.Cell className="text-xs text-[var(--crm-ink-muted)]">
                        {contact.phone || "—"}
                      </Table.Cell>
                      <Table.Cell>
                        <div className="flex flex-wrap items-center gap-2">
                          <Button
                            size="sm"
                            variant="secondary"
                            aria-label={`View ${fullName}`}
                            isDisabled={isBusy}
                            onPress={() => onView(contact.id)}
                          >
                            View
                          </Button>
                          {canMutate ? (
                            <>
                              <Button
                                size="sm"
                                variant="secondary"
                                aria-label={`Edit ${fullName}`}
                                isDisabled={isBusy}
                                onPress={() => onEdit(contact)}
                              >
                                Edit
                              </Button>
                              <Button
                                size="sm"
                                variant="danger"
                                aria-label={`Delete ${fullName}`}
                                isDisabled={isBusy}
                                onPress={() => setConfirmTarget(contact)}
                              >
                                Delete
                              </Button>
                            </>
                          ) : null}
                        </div>
                      </Table.Cell>
                    </Table.Row>
                  );
                })}
              </Table.Body>
            </Table.Content>
          </Table.ScrollContainer>
        </Table>

        <div className="flex flex-wrap items-center justify-between gap-3 text-sm text-[var(--crm-ink-muted)]">
          <p>
            Showing page {page} of {totalPages} ({total} total contacts)
          </p>
          <div className="flex items-center gap-2">
            <Button
              size="sm"
              variant="secondary"
              isDisabled={page <= 1}
              onPress={() => onPageChange(page - 1)}
            >
              Previous
            </Button>
            <Button
              size="sm"
              variant="secondary"
              isDisabled={page >= totalPages}
              onPress={() => onPageChange(page + 1)}
            >
              Next
            </Button>
          </div>
        </div>
      </div>

      <AlertDialog
        isOpen={confirmTarget !== null}
        onOpenChange={(open) => {
          if (!open) {
            setConfirmTarget(null);
          }
        }}
      >
        <AlertDialog.Backdrop>
          <AlertDialog.Container>
            <AlertDialog.Dialog>
              <AlertDialog.Header>
                <AlertDialog.Heading>Delete contact</AlertDialog.Heading>
              </AlertDialog.Header>
              <AlertDialog.Body>
                <p className="text-sm text-[var(--crm-ink-muted)]">
                  {confirmTarget
                    ? `Delete ${confirmTarget.firstName} ${confirmTarget.lastName} from this workspace? This action cannot be undone.`
                    : ""}
                </p>
              </AlertDialog.Body>
              <AlertDialog.Footer>
                <Button
                  variant="secondary"
                  onPress={() => setConfirmTarget(null)}
                >
                  Cancel
                </Button>
                <Button
                  variant="danger"
                  onPress={() => {
                    if (confirmTarget) {
                      void onDelete(confirmTarget.id);
                    }
                    setConfirmTarget(null);
                  }}
                >
                  Confirm delete
                </Button>
              </AlertDialog.Footer>
            </AlertDialog.Dialog>
          </AlertDialog.Container>
        </AlertDialog.Backdrop>
      </AlertDialog>
    </>
  );
}
