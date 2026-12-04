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
import type { CompanyListFilter, CompanySortBy, SortDir } from "../types";

export interface CompanyFiltersProps {
  filter: CompanyListFilter;
  isLoading: boolean;
  onApply: (
    next: Pick<CompanyListFilter, "q" | "industry" | "sortBy" | "sortDir">,
  ) => void;
}

const SORT_OPTIONS: ReadonlyArray<{ id: CompanySortBy; label: string }> = [
  { id: "createdAt", label: "Created date" },
  { id: "updatedAt", label: "Updated date" },
  { id: "name", label: "Name" },
  { id: "industry", label: "Industry" },
];

const DIR_OPTIONS: ReadonlyArray<{ id: SortDir; label: string }> = [
  { id: "desc", label: "Descending" },
  { id: "asc", label: "Ascending" },
];

export function CompanyFilters({
  filter,
  isLoading,
  onApply,
}: CompanyFiltersProps) {
  const [q, setQ] = useState(filter.q);
  const [industry, setIndustry] = useState(filter.industry);
  const [sortBy, setSortBy] = useState<CompanySortBy>(filter.sortBy);
  const [sortDir, setSortDir] = useState<SortDir>(filter.sortDir);

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    onApply({
      q: q.trim(),
      industry: industry.trim(),
      sortBy,
      sortDir,
    });
  }

  function handleReset() {
    setQ("");
    setIndustry("");
    setSortBy("createdAt");
    setSortDir("desc");
    onApply({
      q: "",
      industry: "",
      sortBy: "createdAt",
      sortDir: "desc",
    });
  }

  return (
    <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
      <Card.Content>
        <form
          onSubmit={handleSubmit}
          className="grid gap-4 md:grid-cols-2 lg:grid-cols-5 lg:items-end"
        >
          <TextField name="q" value={q} onChange={setQ} isDisabled={isLoading}>
            <Label>Search companies</Label>
            <Input placeholder="Name, email, or website" />
          </TextField>

          <TextField
            name="industry"
            value={industry}
            onChange={setIndustry}
            isDisabled={isLoading}
          >
            <Label>Industry filter</Label>
            <Input placeholder="e.g. Software" />
          </TextField>

          <div className="space-y-1.5">
            <span className="block text-sm font-medium text-[var(--crm-ink)]">
              Sort by
            </span>
            <Select
              aria-label="Sort companies by"
              value={sortBy}
              onChange={(key) => {
                if (typeof key === "string") {
                  setSortBy(key as CompanySortBy);
                }
              }}
              isDisabled={isLoading}
              className="w-full"
            >
              <Select.Trigger>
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
              aria-label="Sort direction"
              value={sortDir}
              onChange={(key) => {
                if (typeof key === "string") {
                  setSortDir(key as SortDir);
                }
              }}
              isDisabled={isLoading}
              className="w-full"
            >
              <Select.Trigger>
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

          <div className="flex items-center gap-2">
            <Button type="submit" isDisabled={isLoading}>
              Apply
            </Button>
            <Button
              type="button"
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
