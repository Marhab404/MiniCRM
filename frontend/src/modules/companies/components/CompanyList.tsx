"use client";

import { AlertDialog, Button, Chip, EmptyState, Table } from "@heroui/react";
import { useState } from "react";
import type { Company } from "../types";

export interface CompanyListProps {
  companies: ReadonlyArray<Company>;
  total: number;
  page: number;
  pageSize: number;
  canMutate: boolean;
  busyCompanyId: string | null;
  onView: (companyId: string) => void;
  onEdit: (company: Company) => void;
  onDelete: (companyId: string) => Promise<void>;
  onPageChange: (nextPage: number) => void;
}

export function CompanyList({
  companies,
  total,
  page,
  pageSize,
  canMutate,
  busyCompanyId,
  onView,
  onEdit,
  onDelete,
  onPageChange,
}: CompanyListProps) {
  const [confirmTarget, setConfirmTarget] = useState<Company | null>(null);

  if (companies.length === 0) {
    return (
      <EmptyState className="flex flex-col items-center justify-center gap-2 rounded-[var(--crm-radius-lg)] border border-dashed border-[var(--crm-border)] bg-[var(--crm-surface)] p-8 text-center">
        <p className="text-base font-semibold text-[var(--crm-ink)]">
          No companies found
        </p>
        <p className="text-sm text-[var(--crm-ink-muted)]">
          Add your first company or adjust your active search filters.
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
            <Table.Content aria-label="Workspace companies">
              <Table.Header className="text-[var(--crm-ink)]">
                <Table.Column isRowHeader className="text-[var(--crm-ink)]">
                  Company
                </Table.Column>
                <Table.Column className="text-[var(--crm-ink)]">
                  Industry
                </Table.Column>
                <Table.Column className="text-[var(--crm-ink)]">
                  Website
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
                {companies.map((company) => {
                  const isBusy = busyCompanyId === company.id;
                  return (
                    <Table.Row key={company.id}>
                      <Table.Cell className="font-medium text-[var(--crm-ink)]">
                        {company.name}
                      </Table.Cell>
                      <Table.Cell>
                        {company.industry ? (
                          <Chip size="sm" variant="soft">
                            <Chip.Label>{company.industry}</Chip.Label>
                          </Chip>
                        ) : (
                          <span className="text-xs text-[var(--crm-ink-muted)]">
                            —
                          </span>
                        )}
                      </Table.Cell>
                      <Table.Cell className="text-xs text-[var(--crm-ink-muted)]">
                        {company.website || "—"}
                      </Table.Cell>
                      <Table.Cell className="text-xs text-[var(--crm-ink-muted)]">
                        {company.email || "—"}
                      </Table.Cell>
                      <Table.Cell className="text-xs text-[var(--crm-ink-muted)]">
                        {company.phone || "—"}
                      </Table.Cell>
                      <Table.Cell>
                        <div className="flex flex-wrap items-center gap-2">
                          <Button
                            size="sm"
                            variant="secondary"
                            aria-label={`View ${company.name}`}
                            isDisabled={isBusy}
                            onPress={() => onView(company.id)}
                          >
                            View
                          </Button>
                          {canMutate ? (
                            <>
                              <Button
                                size="sm"
                                variant="secondary"
                                aria-label={`Edit ${company.name}`}
                                isDisabled={isBusy}
                                onPress={() => onEdit(company)}
                              >
                                Edit
                              </Button>
                              <Button
                                size="sm"
                                variant="danger"
                                aria-label={`Delete ${company.name}`}
                                isDisabled={isBusy}
                                onPress={() => setConfirmTarget(company)}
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
            Showing page {page} of {totalPages} ({total} total companies)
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
                <AlertDialog.Heading>Delete company</AlertDialog.Heading>
              </AlertDialog.Header>
              <AlertDialog.Body>
                <p className="text-sm text-[var(--crm-ink-muted)]">
                  {confirmTarget
                    ? `Delete ${confirmTarget.name} from this workspace? This action cannot be undone.`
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
