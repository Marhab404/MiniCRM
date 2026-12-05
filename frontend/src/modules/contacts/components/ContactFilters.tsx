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
import type {
  CompanyOption,
  ContactListFilter,
  ContactSortBy,
  SortDir,
} from "../types";

export interface ContactFiltersProps {
  filter: ContactListFilter;
  companyOptions: ReadonlyArray<CompanyOption>;
  isLoading: boolean;
  onApply: (
    next: Pick<ContactListFilter, "q" | "companyId" | "sortBy" | "sortDir">,
  ) => void;
}

const SORT_OPTIONS: ReadonlyArray<{ id: ContactSortBy; label: string }> = [
  { id: "createdAt", label: "Created date" },
  { id: "updatedAt", label: "Updated date" },
  { id: "name", label: "Full name" },
  { id: "firstName", label: "First name" },
  { id: "lastName", label: "Last name" },
  { id: "email", label: "Email" },
  { id: "jobTitle", label: "Job title" },
];

const DIR_OPTIONS: ReadonlyArray<{ id: SortDir; label: string }> = [
  { id: "desc", label: "Descending" },
  { id: "asc", label: "Ascending" },
];

export function ContactFilters({
  filter,
  companyOptions,
  isLoading,
  onApply,
}: ContactFiltersProps) {
  const [q, setQ] = useState(filter.q);
  const [companyKey, setCompanyKey] = useState(filter.companyId || "ALL");
  const [sortBy, setSortBy] = useState<ContactSortBy>(filter.sortBy);
  const [sortDir, setSortDir] = useState<SortDir>(filter.sortDir);

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    onApply({
      q: q.trim(),
      companyId: companyKey === "ALL" ? "" : companyKey,
      sortBy,
      sortDir,
    });
  }

  function handleReset() {
    setQ("");
    setCompanyKey("ALL");
    setSortBy("createdAt");
    setSortDir("desc");
    onApply({
      q: "",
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
          className="grid gap-4 md:grid-cols-2 lg:grid-cols-5 lg:items-end"
        >
          <TextField name="q" value={q} onChange={setQ} isDisabled={isLoading}>
            <Label>Search contacts</Label>
            <Input placeholder="Name, email, or title" />
          </TextField>

          <div className="space-y-1.5">
            <span className="block text-sm font-medium text-[var(--crm-ink)]">
              Company filter
            </span>
            <Select
              aria-label="Filter contacts by company"
              value={companyKey}
              onChange={(key) => {
                if (typeof key === "string") {
                  setCompanyKey(key);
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
                  <ListBox.Item id="ALL" textValue="All companies">
                    All companies
                  </ListBox.Item>
                  {companyOptions.map((c) => (
                    <ListBox.Item key={c.id} id={c.id} textValue={c.name}>
                      {c.name}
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
              aria-label="Sort contacts by"
              value={sortBy}
              onChange={(key) => {
                if (typeof key === "string") {
                  setSortBy(key as ContactSortBy);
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
