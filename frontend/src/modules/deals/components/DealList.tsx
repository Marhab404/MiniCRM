"use client";

import { AlertDialog, Button, Chip, EmptyState, Table } from "@heroui/react";
import { useState } from "react";
import { DEAL_STAGE_META, type Deal, formatCurrencyCents } from "../types";

export interface DealListProps {
  deals: ReadonlyArray<Deal>;
  total: number;
  page: number;
  pageSize: number;
  canMutate: boolean;
  busyDealId: string | null;
  onView: (dealId: string) => void;
  onEdit: (deal: Deal) => void;
  onDelete: (dealId: string) => Promise<void>;
  onPageChange: (nextPage: number) => void;
}

export function DealList({
  deals,
  total,
  page,
  pageSize,
  canMutate,
  busyDealId,
  onView,
  onEdit,
  onDelete,
  onPageChange,
}: DealListProps) {
  const [confirmTarget, setConfirmTarget] = useState<Deal | null>(null);

  if (deals.length === 0) {
    return (
      <EmptyState className="flex flex-col items-center justify-center gap-2 rounded-[var(--crm-radius-lg)] border border-dashed border-[var(--crm-border)] bg-[var(--crm-surface)] p-8 text-center">
        <p className="text-base font-semibold text-[var(--crm-ink)]">
          No deals found
        </p>
        <p className="text-sm text-[var(--crm-ink-muted)]">
          Create your first deal or adjust your active pipeline filters.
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
            <Table.Content aria-label="Workspace deals">
              <Table.Header className="text-[var(--crm-ink)]">
                <Table.Column isRowHeader className="text-[var(--crm-ink)]">
                  Deal
                </Table.Column>
                <Table.Column className="text-[var(--crm-ink)]">
                  Stage
                </Table.Column>
                <Table.Column className="text-[var(--crm-ink)]">
                  Value
                </Table.Column>
                <Table.Column className="text-[var(--crm-ink)]">
                  Company / Contact
                </Table.Column>
                <Table.Column className="text-[var(--crm-ink)]">
                  Owner
                </Table.Column>
                <Table.Column className="text-[var(--crm-ink)]">
                  Expected close
                </Table.Column>
                <Table.Column className="text-[var(--crm-ink)]">
                  Actions
                </Table.Column>
              </Table.Header>
              <Table.Body>
                {deals.map((deal) => {
                  const stageMeta = DEAL_STAGE_META[deal.stage];
                  const isBusy = busyDealId === deal.id;
                  const relationSummary = [deal.companyName, deal.contactName]
                    .filter(Boolean)
                    .join(" · ");
                  return (
                    <Table.Row key={deal.id}>
                      <Table.Cell className="font-medium text-[var(--crm-ink)]">
                        {deal.title}
                      </Table.Cell>
                      <Table.Cell>
                        <Chip size="sm" variant="soft" color={stageMeta.color}>
                          <Chip.Label>{stageMeta.label}</Chip.Label>
                        </Chip>
                      </Table.Cell>
                      <Table.Cell className="font-medium text-[var(--crm-ink)]">
                        {formatCurrencyCents(deal.amountCents)}
                      </Table.Cell>
                      <Table.Cell className="text-xs text-[var(--crm-ink-muted)]">
                        {relationSummary || "—"}
                      </Table.Cell>
                      <Table.Cell className="text-xs text-[var(--crm-ink-muted)]">
                        {deal.assignedToName || "Unassigned"}
                      </Table.Cell>
                      <Table.Cell className="text-xs text-[var(--crm-ink-muted)]">
                        {deal.expectedCloseDate || "—"}
                      </Table.Cell>
                      <Table.Cell>
                        <div className="flex flex-wrap items-center gap-2">
                          <Button
                            size="sm"
                            variant="secondary"
                            aria-label={`View ${deal.title}`}
                            isDisabled={isBusy}
                            onPress={() => onView(deal.id)}
                          >
                            View
                          </Button>
                          {canMutate ? (
                            <>
                              <Button
                                size="sm"
                                variant="secondary"
                                aria-label={`Edit ${deal.title}`}
                                isDisabled={isBusy}
                                onPress={() => onEdit(deal)}
                              >
                                Edit
                              </Button>
                              <Button
                                size="sm"
                                variant="danger"
                                aria-label={`Delete ${deal.title}`}
                                isDisabled={isBusy}
                                onPress={() => setConfirmTarget(deal)}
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
            Showing page {page} of {totalPages} ({total} total deals)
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
                <AlertDialog.Heading>Delete deal</AlertDialog.Heading>
              </AlertDialog.Header>
              <AlertDialog.Body>
                <p className="text-sm text-[var(--crm-ink-muted)]">
                  {confirmTarget
                    ? `Delete "${confirmTarget.title}" and its status history from this workspace? This action cannot be undone.`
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
