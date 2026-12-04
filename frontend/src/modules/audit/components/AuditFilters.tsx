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
import type { AuditListFilter, AuditStatus } from "../types";

export interface AuditFiltersProps {
  filter: AuditListFilter;
  isLoading: boolean;
  onApply: (
    next: Pick<AuditListFilter, "status" | "resourceType" | "action">,
  ) => void;
}

const STATUS_OPTIONS: ReadonlyArray<{
  id: "ALL" | AuditStatus;
  label: string;
}> = [
  { id: "ALL", label: "All statuses" },
  { id: "SUCCESS", label: "SUCCESS" },
  { id: "FAILURE", label: "FAILURE" },
  { id: "DENIED", label: "DENIED" },
];

const RESOURCE_OPTIONS: ReadonlyArray<{ id: string; label: string }> = [
  { id: "ALL", label: "All resources" },
  { id: "workspace", label: "workspace" },
  { id: "membership", label: "membership" },
  { id: "audit", label: "audit" },
];

export function AuditFilters({
  filter,
  isLoading,
  onApply,
}: AuditFiltersProps) {
  const [status, setStatus] = useState<"ALL" | AuditStatus>(
    filter.status || "ALL",
  );
  const [resourceType, setResourceType] = useState(
    filter.resourceType || "ALL",
  );
  const [action, setAction] = useState(filter.action);

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    onApply({
      status: status === "ALL" ? "" : status,
      resourceType: resourceType === "ALL" ? "" : resourceType,
      action: action.trim(),
    });
  }

  function handleReset() {
    setStatus("ALL");
    setResourceType("ALL");
    setAction("");
    onApply({ status: "", resourceType: "", action: "" });
  }

  return (
    <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
      <Card.Content>
        <form
          onSubmit={handleSubmit}
          className="flex flex-col gap-4 lg:flex-row lg:items-end"
        >
          <div className="space-y-1.5">
            <span className="block text-sm font-medium text-[var(--crm-ink)]">
              Status
            </span>
            <Select
              aria-label="Filter by status"
              value={status}
              onChange={(key) => {
                if (typeof key === "string") {
                  setStatus(key as "ALL" | AuditStatus);
                }
              }}
              isDisabled={isLoading}
              className="w-full sm:w-44"
            >
              <Select.Trigger>
                <Select.Value />
                <Select.Indicator />
              </Select.Trigger>
              <Select.Popover>
                <ListBox>
                  {STATUS_OPTIONS.map((opt) => (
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
              Resource type
            </span>
            <Select
              aria-label="Filter by resource type"
              value={resourceType}
              onChange={(key) => {
                if (typeof key === "string") {
                  setResourceType(key);
                }
              }}
              isDisabled={isLoading}
              className="w-full sm:w-44"
            >
              <Select.Trigger>
                <Select.Value />
                <Select.Indicator />
              </Select.Trigger>
              <Select.Popover>
                <ListBox>
                  {RESOURCE_OPTIONS.map((opt) => (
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

          <TextField
            name="action"
            value={action}
            onChange={setAction}
            isDisabled={isLoading}
            className="flex-1"
          >
            <Label>Action contains</Label>
            <Input placeholder="e.g. membership.add" />
          </TextField>

          <div className="flex items-center gap-2">
            <Button type="submit" isDisabled={isLoading}>
              Apply filters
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
