"use client";

import {
  Button,
  Card,
  Input,
  Label,
  ListBox,
  Select,
  TextField,
} from "@heroui/react";
import { type FormEvent, useState } from "react";
import {
  DEAL_STAGES,
  DEAL_STAGE_META,
  type DealListFilter,
  type DealSortBy,
  type DealStage,
  type SelectOption,
  type SortDir,
} from "../types";

export interface DealFiltersProps {
  filter: DealListFilter;
  companyOptions: ReadonlyArray<SelectOption>;
  isLoading: boolean;
  onApply: (
    next: Pick<
      DealListFilter,
      "q" | "stage" | "companyId" | "sortBy" | "sortDir"
    >,
  ) => void;
}

const SORT_OPTIONS: ReadonlyArray<{ id: DealSortBy; label: string }> = [
  { id: "createdAt", label: "Created date" },
  { id: "updatedAt", label: "Updated date" },
  { id: "title", label: "Title" },
  { id: "stage", label: "Stage" },
  { id: "amountCents", label: "Deal value" },
  { id: "expectedCloseDate", label: "Expected close" },
];

const DIR_OPTIONS: ReadonlyArray<{ id: SortDir; label: string }> = [
  { id: "desc", label: "Descending" },
  { id: "asc", label: "Ascending" },
];

export function DealFilters({
  filter,
  companyOptions,
  isLoading,
  onApply,
}: DealFiltersProps) {
  const [q, setQ] = useState(filter.q);
  const [stageKey, setStageKey] = useState(filter.stage || "ALL");
  const [companyKey, setCompanyKey] = useState(filter.companyId || "ALL");
  const [sortBy, setSortBy] = useState<DealSortBy>(filter.sortBy);
  const [sortDir, setSortDir] = useState<SortDir>(filter.sortDir);

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    onApply({
      q: q.trim(),
      stage: stageKey === "ALL" ? "" : (stageKey as DealStage),
      companyId: companyKey === "ALL" ? "" : companyKey,
      sortBy,
      sortDir,
    });
  }

  function handleReset() {
    setQ("");
    setStageKey("ALL");
    setCompanyKey("ALL");
    setSortBy("createdAt");
    setSortDir("desc");
    onApply({
      q: "",
      stage: "",
      companyId: "",
      sortBy: "createdAt",
      sortDir: "desc",
    });
  }

  return (
    <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
      <Card.Content>
        <form
          onSubmit={handleSubmit}
          className="grid gap-4 md:grid-cols-2 lg:grid-cols-6 lg:items-end"
        >
          <TextField name="q" value={q} onChange={setQ} isDisabled={isLoading}>
            <Label>Search deals</Label>
            <Input placeholder="Deal title, company, or owner" />
          </TextField>

          <div className="space-y-1.5">
            <span className="block text-sm font-medium text-[var(--crm-ink)]">
              Stage filter
            </span>
            <Select
              aria-label="Filter deals by stage"
              value={stageKey}
              onChange={(key) => {
                if (typeof key === "string") {
                  setStageKey(key);
                }
              }}
              isDisabled={isLoading}
            >
              <Select.Trigger className="border border-[var(--crm-border)] bg-[var(--crm-surface)]">
                <Select.Value />
                <Select.Indicator />
              </Select.Trigger>
              <Select.Popover>
                <ListBox>
                  <ListBox.Item key="ALL" id="ALL" textValue="All stages">
                    All stages
                  </ListBox.Item>
                  {DEAL_STAGES.map((stage) => (
                    <ListBox.Item
                      key={stage}
                      id={stage}
                      textValue={DEAL_STAGE_META[stage].label}
                    >
                      {DEAL_STAGE_META[stage].label}
                    </ListBox.Item>
                  ))}
                </ListBox>
              </Select.Popover>
            </Select>
          </div>

          <div className="space-y-1.5">
            <span className="block text-sm font-medium text-[var(--crm-ink)]">
              Company filter
            </span>
            <Select
              aria-label="Filter deals by company"
              value={companyKey}
              onChange={(key) => {
                if (typeof key === "string") {
                  setCompanyKey(key);
                }
              }}
              isDisabled={isLoading}
            >
              <Select.Trigger className="border border-[var(--crm-border)] bg-[var(--crm-surface)]">
                <Select.Value />
                <Select.Indicator />
              </Select.Trigger>
              <Select.Popover>
                <ListBox>
                  <ListBox.Item key="ALL" id="ALL" textValue="All companies">
                    All companies
                  </ListBox.Item>
                  {companyOptions.map((company) => (
                    <ListBox.Item
                      key={company.id}
                      id={company.id}
                      textValue={company.label}
                    >
                      {company.label}
                    </ListBox.Item>
                  ))}
                </ListBox>
              </Select.Popover>
            </Select>
          </div>

          <div className="space-y-1.5">
            <span className="block text-sm font-medium text-[var(--crm-ink)]">
              Sort by
            </span>
            <Select
              aria-label="Sort deals by"
              value={sortBy}
              onChange={(key) => {
                if (typeof key === "string") {
                  setSortBy(key as DealSortBy);
                }
              }}
              isDisabled={isLoading}
            >
              <Select.Trigger className="border border-[var(--crm-border)] bg-[var(--crm-surface)]">
                <Select.Value />
                <Select.Indicator />
              </Select.Trigger>
              <Select.Popover>
                <ListBox>
                  {SORT_OPTIONS.map((opt) => (
                    <ListBox.Item
                      key={opt.id}
                      id={opt.id}
                      textValue={opt.label}
                    >
                      {opt.label}
                    </ListBox.Item>
                  ))}
                </ListBox>
              </Select.Popover>
            </Select>
          </div>

          <div className="space-y-1.5">
            <span className="block text-sm font-medium text-[var(--crm-ink)]">
              Order
            </span>
            <Select
              aria-label="Deal sort direction"
              value={sortDir}
              onChange={(key) => {
                if (typeof key === "string") {
                  setSortDir(key as SortDir);
                }
              }}
              isDisabled={isLoading}
            >
              <Select.Trigger className="border border-[var(--crm-border)] bg-[var(--crm-surface)]">
                <Select.Value />
                <Select.Indicator />
              </Select.Trigger>
              <Select.Popover>
                <ListBox>
                  {DIR_OPTIONS.map((opt) => (
                    <ListBox.Item
                      key={opt.id}
                      id={opt.id}
                      textValue={opt.label}
                    >
                      {opt.label}
                    </ListBox.Item>
                  ))}
                </ListBox>
              </Select.Popover>
            </Select>
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <Button type="submit" size="sm" isDisabled={isLoading}>
              Apply
            </Button>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              isDisabled={isLoading}
              onPress={handleReset}
            >
              Reset
            </Button>
          </div>
        </form>
      </Card.Content>
    </Card>
  );
}
