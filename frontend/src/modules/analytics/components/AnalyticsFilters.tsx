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
import { type FormEvent, useEffect, useState } from "react";
import type {
  ActivityFilter,
  AnalyticsSource,
  DemoTenantSummary,
  GraphFilter,
  GraphRelationshipType,
  GraphVertexType,
  OperationStatus,
  WindowType,
} from "../types";

export interface AnalyticsFiltersProps {
  sourceMode: AnalyticsSource;
  canAccessRealWorkspace: boolean;
  demoTenants: ReadonlyArray<DemoTenantSummary>;
  selectedDemoTenantId: string;
  activityFilter: ActivityFilter;
  graphFilter: GraphFilter;
  availableResourceTypes: ReadonlyArray<string>;
  availableActions: ReadonlyArray<string>;
  isLoading: boolean;
  onSourceModeChange: (mode: AnalyticsSource) => void;
  onDemoTenantChange: (tenantId: string) => void;
  onApplyFilters: (next: {
    activityFilter: ActivityFilter;
    graphFilter: GraphFilter;
  }) => void;
}

const WINDOW_OPTIONS: ReadonlyArray<{ id: WindowType; label: string }> = [
  { id: "all", label: "All windows" },
  { id: "tumbling_10m", label: "Tumbling 10m" },
  { id: "sliding_10m_5m", label: "Sliding 10m / 5m" },
  { id: "session_5m", label: "Session 5m" },
];

const STATUS_OPTIONS: ReadonlyArray<{ id: OperationStatus; label: string }> = [
  { id: "ALL", label: "All statuses" },
  { id: "SUCCESS", label: "SUCCESS" },
  { id: "FAILURE", label: "FAILURE" },
  { id: "DENIED", label: "DENIED" },
];

const RELATIONSHIP_OPTIONS: ReadonlyArray<{
  id: "ALL" | GraphRelationshipType;
  label: string;
}> = [
  { id: "ALL", label: "All relationships" },
  { id: "HAS_ROLE", label: "HAS_ROLE" },
  { id: "CAN_ACCESS", label: "CAN_ACCESS" },
  { id: "ACCESSED", label: "ACCESSED" },
];

const VERTEX_TYPE_OPTIONS: ReadonlyArray<{
  id: "ALL" | GraphVertexType;
  label: string;
}> = [
  { id: "ALL", label: "All vertex types" },
  { id: "USER", label: "USER" },
  { id: "ROLE", label: "ROLE" },
  { id: "RESOURCE", label: "RESOURCE" },
];

export function AnalyticsFilters({
  sourceMode,
  canAccessRealWorkspace,
  demoTenants,
  selectedDemoTenantId,
  activityFilter,
  graphFilter,
  availableResourceTypes,
  availableActions,
  isLoading,
  onSourceModeChange,
  onDemoTenantChange,
  onApplyFilters,
}: AnalyticsFiltersProps) {
  const [fromDate, setFromDate] = useState(activityFilter.from ?? "");
  const [toDate, setToDate] = useState(activityFilter.to ?? "");
  const [windowType, setWindowType] = useState<WindowType>(
    activityFilter.windowType,
  );
  const [status, setStatus] = useState<OperationStatus>(activityFilter.status);
  const [resourceType, setResourceType] = useState(
    graphFilter.resourceType || "ALL",
  );
  const [action, setAction] = useState(graphFilter.action || "ALL");
  const [relationship, setRelationship] = useState<
    "ALL" | GraphRelationshipType
  >(graphFilter.relationship || "ALL");
  const [vertexType, setVertexType] = useState<"ALL" | GraphVertexType>(
    graphFilter.vertexType || "ALL",
  );

  useEffect(() => {
    setFromDate(activityFilter.from ?? "");
    setToDate(activityFilter.to ?? "");
    setWindowType(activityFilter.windowType);
    setStatus(activityFilter.status);
  }, [activityFilter]);

  useEffect(() => {
    setResourceType(graphFilter.resourceType || "ALL");
    setAction(graphFilter.action || "ALL");
    setRelationship(graphFilter.relationship || "ALL");
    setVertexType(graphFilter.vertexType || "ALL");
  }, [graphFilter]);

  function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const trimmedFrom = fromDate.trim() || undefined;
    const trimmedTo = toDate.trim() || undefined;

    onApplyFilters({
      activityFilter: {
        windowType,
        status,
        from: trimmedFrom,
        to: trimmedTo,
      },
      graphFilter: {
        from: trimmedFrom,
        to: trimmedTo,
        resourceType: resourceType === "ALL" ? "" : resourceType,
        action: action === "ALL" ? "" : action,
        relationship: relationship === "ALL" ? "" : relationship,
        vertexType: vertexType === "ALL" ? "" : vertexType,
      },
    });
  }

  function handleReset() {
    setFromDate("");
    setToDate("");
    setWindowType("all");
    setStatus("ALL");
    setResourceType("ALL");
    setAction("ALL");
    setRelationship("ALL");
    setVertexType("ALL");
    onApplyFilters({
      activityFilter: { windowType: "all", status: "ALL" },
      graphFilter: {
        resourceType: "",
        action: "",
        relationship: "",
        vertexType: "",
      },
    });
  }

  const resourceChoices = [
    { id: "ALL", label: "All resources" },
    ...availableResourceTypes.map((item) => ({ id: item, label: item })),
  ];
  const actionChoices = [
    { id: "ALL", label: "All actions" },
    ...availableActions.map((item) => ({ id: item, label: item })),
  ];

  return (
    <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
      <Card.Content className="space-y-4">
        <div className="flex flex-col gap-3 border-b border-[var(--crm-border)] pb-4 md:flex-row md:items-end md:justify-between">
          <section
            className="flex flex-wrap items-center gap-2"
            aria-label="Analytics dataset source"
          >
            <Button
              size="sm"
              variant={sourceMode === "REAL" ? "primary" : "secondary"}
              isDisabled={!canAccessRealWorkspace || isLoading}
              onPress={() => onSourceModeChange("REAL")}
            >
              Workspace (REAL)
            </Button>
            <Button
              size="sm"
              variant={sourceMode === "SIMULATED" ? "primary" : "secondary"}
              isDisabled={isLoading}
              onPress={() => onSourceModeChange("SIMULATED")}
            >
              Academic Demo (SIMULATED)
            </Button>
          </section>

          {sourceMode === "SIMULATED" ? (
            <div className="w-full space-y-1.5 md:w-80">
              <span className="block text-xs font-medium text-[var(--crm-ink-muted)]">
                Synthetic demo tenant
              </span>
              <Select
                aria-label="Synthetic demo tenant"
                value={selectedDemoTenantId}
                onChange={(key) => {
                  if (typeof key === "string") {
                    onDemoTenantChange(key);
                  }
                }}
                isDisabled={isLoading || demoTenants.length === 0}
                className="w-full"
              >
                <Select.Trigger>
                  <Select.Value />
                  <Select.Indicator />
                </Select.Trigger>
                <Select.Popover>
                  <ListBox>
                    {demoTenants.map((tenant) => (
                      <ListBox.Item
                        key={tenant.tenantId}
                        id={tenant.tenantId}
                        textValue={tenant.tenantId}
                      >
                        {tenant.tenantId} ({tenant.snapshotCount} snapshots)
                      </ListBox.Item>
                    ))}
                  </ListBox>
                </Select.Popover>
              </Select>
            </div>
          ) : null}
        </div>

        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
            <TextField
              name="fromDate"
              value={fromDate}
              onChange={setFromDate}
              isDisabled={isLoading}
            >
              <Label>From date</Label>
              <Input type="date" aria-label="Filter from date" />
            </TextField>

            <TextField
              name="toDate"
              value={toDate}
              onChange={setToDate}
              isDisabled={isLoading}
            >
              <Label>To date</Label>
              <Input type="date" aria-label="Filter to date" />
            </TextField>

            <div className="space-y-1.5">
              <span className="block text-sm font-medium text-[var(--crm-ink)]">
                Window aggregation
              </span>
              <Select
                aria-label="Filter by window aggregation"
                value={windowType}
                onChange={(key) => {
                  if (typeof key === "string") {
                    setWindowType(key as WindowType);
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
                    {WINDOW_OPTIONS.map((opt) => (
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
                Operation status
              </span>
              <Select
                aria-label="Filter by operation status"
                value={status}
                onChange={(key) => {
                  if (typeof key === "string") {
                    setStatus(key as OperationStatus);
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
                className="w-full"
              >
                <Select.Trigger>
                  <Select.Value />
                  <Select.Indicator />
                </Select.Trigger>
                <Select.Popover>
                  <ListBox>
                    {resourceChoices.map((opt) => (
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
                Graph action
              </span>
              <Select
                aria-label="Filter by graph action"
                value={action}
                onChange={(key) => {
                  if (typeof key === "string") {
                    setAction(key);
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
                    {actionChoices.map((opt) => (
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
                Relationship
              </span>
              <Select
                aria-label="Filter by graph relationship"
                value={relationship}
                onChange={(key) => {
                  if (typeof key === "string") {
                    setRelationship(key as "ALL" | GraphRelationshipType);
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
                    {RELATIONSHIP_OPTIONS.map((opt) => (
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
                Vertex type
              </span>
              <Select
                aria-label="Filter by vertex type"
                value={vertexType}
                onChange={(key) => {
                  if (typeof key === "string") {
                    setVertexType(key as "ALL" | GraphVertexType);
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
                    {VERTEX_TYPE_OPTIONS.map((opt) => (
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
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2">
            <p className="text-xs text-[var(--crm-ink-muted)]">
              Filters apply strictly within PostgreSQL analytical snapshots;
              REAL and SIMULATED tenants remain isolated.
            </p>
            <div className="flex items-center gap-2">
              <Button type="submit" size="sm" isDisabled={isLoading}>
                Apply filters
              </Button>
              <Button
                type="button"
                size="sm"
                variant="secondary"
                onPress={handleReset}
                isDisabled={isLoading}
              >
                Reset
              </Button>
            </div>
          </div>
        </form>
      </Card.Content>
    </Card>
  );
}
