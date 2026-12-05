"use client";

import { Button, Card, Chip, ListBox, Select } from "@heroui/react";
import { useState } from "react";
import {
  DEAL_STAGES,
  DEAL_STAGE_META,
  type Deal,
  type DealStage,
  formatCurrencyCents,
  isClosedStage,
} from "../types";

export interface DealKanbanBoardProps {
  deals: ReadonlyArray<Deal>;
  canMutate: boolean;
  busyDealId: string | null;
  onView: (dealId: string) => void;
  onTransitionStage: (dealId: string, targetStage: DealStage) => Promise<void>;
}

export function DealKanbanBoard({
  deals,
  canMutate,
  busyDealId,
  onView,
  onTransitionStage,
}: DealKanbanBoardProps) {
  const [dragDealId, setDragDealId] = useState<string | null>(null);
  const [dropStage, setDropStage] = useState<DealStage | null>(null);

  return (
    <section
      aria-label="Sales pipeline Kanban board"
      className="grid gap-4 md:grid-cols-2 xl:grid-cols-5"
    >
      {DEAL_STAGES.map((stage) => {
        const meta = DEAL_STAGE_META[stage];
        const stageDeals = deals.filter((deal) => deal.stage === stage);
        const stageValueCents = stageDeals.reduce(
          (sum, deal) => sum + deal.amountCents,
          0,
        );
        const isDropActive = dropStage === stage;

        return (
          <div
            key={stage}
            aria-label={`${meta.label} stage column`}
            onDragOver={(event) => {
              if (!canMutate || !dragDealId) {
                return;
              }
              event.preventDefault();
              if (dropStage !== stage) {
                setDropStage(stage);
              }
            }}
            onDragLeave={() => {
              if (dropStage === stage) {
                setDropStage(null);
              }
            }}
            onDrop={(event) => {
              event.preventDefault();
              const droppedId =
                event.dataTransfer.getData("text/plain") || dragDealId;
              setDropStage(null);
              setDragDealId(null);
              if (!canMutate || !droppedId) {
                return;
              }
              const sourceDeal = deals.find((item) => item.id === droppedId);
              if (
                !sourceDeal ||
                sourceDeal.stage === stage ||
                isClosedStage(sourceDeal.stage)
              ) {
                return;
              }
              void onTransitionStage(droppedId, stage);
            }}
            className={`flex min-h-[16rem] flex-col gap-3 rounded-[var(--crm-radius-lg)] border p-3 transition-colors ${
              isDropActive
                ? "border-[var(--crm-accent)] bg-[var(--crm-surface)]"
                : "border-[var(--crm-border)] bg-[var(--crm-surface-muted,var(--crm-surface))]"
            }`}
          >
            <div className="flex items-start justify-between gap-2 border-b border-[var(--crm-border)] pb-2">
              <div className="space-y-1">
                <Chip size="sm" variant="soft" color={meta.color}>
                  <Chip.Label>{meta.label}</Chip.Label>
                </Chip>
                <p className="text-xs font-medium text-[var(--crm-ink-muted)]">
                  {formatCurrencyCents(stageValueCents)}
                </p>
              </div>
              <span className="text-xs font-semibold text-[var(--crm-ink)]">
                {stageDeals.length}
              </span>
            </div>

            {stageDeals.length === 0 ? (
              <p className="py-6 text-center text-xs text-[var(--crm-ink-muted)]">
                No deals in {meta.label}
              </p>
            ) : (
              <div className="flex flex-col gap-3">
                {stageDeals.map((deal) => {
                  const isBusy = busyDealId === deal.id;
                  const locked = isClosedStage(deal.stage);
                  const canDrag = canMutate && !locked && !isBusy;

                  return (
                    <Card
                      key={deal.id}
                      draggable={canDrag}
                      onDragStart={(event) => {
                        if (!canDrag) {
                          return;
                        }
                        setDragDealId(deal.id);
                        event.dataTransfer.setData("text/plain", deal.id);
                      }}
                      onDragEnd={() => {
                        setDragDealId(null);
                        setDropStage(null);
                      }}
                      className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]"
                    >
                      <Card.Content className="space-y-2 p-3">
                        <div className="flex items-start justify-between gap-2">
                          <p className="text-sm font-semibold text-[var(--crm-ink)]">
                            {deal.title}
                          </p>
                        </div>

                        <p className="text-sm font-semibold text-[var(--crm-ink)]">
                          {formatCurrencyCents(deal.amountCents)}
                        </p>

                        <div className="space-y-0.5 text-xs text-[var(--crm-ink-muted)]">
                          {deal.companyName ? <p>{deal.companyName}</p> : null}
                          {deal.contactName ? <p>{deal.contactName}</p> : null}
                          <p>{deal.assignedToName || "Unassigned"}</p>
                          {deal.expectedCloseDate ? (
                            <p>Close: {deal.expectedCloseDate}</p>
                          ) : null}
                        </div>

                        <div className="flex flex-wrap items-center gap-2 pt-1">
                          <Button
                            size="sm"
                            variant="secondary"
                            aria-label={`View ${deal.title}`}
                            isDisabled={isBusy}
                            onPress={() => onView(deal.id)}
                          >
                            View
                          </Button>
                        </div>

                        {canMutate && !locked ? (
                          <div className="pt-1">
                            <Select
                              aria-label={`Move ${deal.title} stage`}
                              value={deal.stage}
                              onChange={(key) => {
                                if (
                                  typeof key === "string" &&
                                  key !== deal.stage
                                ) {
                                  void onTransitionStage(
                                    deal.id,
                                    key as DealStage,
                                  );
                                }
                              }}
                              isDisabled={isBusy}
                            >
                              <Select.Trigger className="border border-[var(--crm-border)] bg-[var(--crm-surface)]">
                                <Select.Value />
                                <Select.Indicator />
                              </Select.Trigger>
                              <Select.Popover>
                                <ListBox>
                                  {DEAL_STAGES.map((optionStage) => (
                                    <ListBox.Item
                                      key={optionStage}
                                      id={optionStage}
                                      textValue={
                                        DEAL_STAGE_META[optionStage].label
                                      }
                                    >
                                      {DEAL_STAGE_META[optionStage].label}
                                    </ListBox.Item>
                                  ))}
                                </ListBox>
                              </Select.Popover>
                            </Select>
                          </div>
                        ) : null}
                      </Card.Content>
                    </Card>
                  );
                })}
              </div>
            )}
          </div>
        );
      })}
    </section>
  );
}
