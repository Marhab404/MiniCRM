"use client";

import { Card, Chip } from "@heroui/react";
import { useMemo, useState } from "react";
import {
  Area,
  AreaChart,
  CartesianGrid,
  Legend,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import type { TimeSeriesPoint, WindowType } from "../types";

export interface WindowTimeSeriesChartProps {
  seriesByWindow: Record<string, TimeSeriesPoint[]>;
  fallbackSeries: ReadonlyArray<TimeSeriesPoint>;
  activeWindowFilter: WindowType;
}

type ConcreteWindow = "tumbling_10m" | "sliding_10m_5m" | "session_5m";

const WINDOW_LABELS: ReadonlyArray<{ key: ConcreteWindow; label: string }> = [
  { key: "tumbling_10m", label: "Tumbling 10m" },
  { key: "sliding_10m_5m", label: "Sliding 10m / 5m" },
  { key: "session_5m", label: "Session 5m" },
];

function formatShortWindow(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) {
    return iso;
  }
  return d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}

export function WindowTimeSeriesChart({
  seriesByWindow,
  fallbackSeries,
  activeWindowFilter,
}: WindowTimeSeriesChartProps) {
  const [selectedTab, setSelectedTab] =
    useState<ConcreteWindow>("tumbling_10m");

  const effectiveWindow: ConcreteWindow =
    activeWindowFilter !== "all" ? activeWindowFilter : selectedTab;

  const activePoints = useMemo(() => {
    const raw =
      seriesByWindow[effectiveWindow] ??
      fallbackSeries.filter((p) => p.windowType === effectiveWindow);
    return raw.map((point) => ({
      ...point,
      label: formatShortWindow(point.windowStart),
    }));
  }, [seriesByWindow, fallbackSeries, effectiveWindow]);

  return (
    <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
      <Card.Header className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h2 className="text-lg font-semibold text-[var(--crm-ink)]">
            Windowed Activity Time-Series
          </h2>
          <p className="text-xs text-[var(--crm-ink-muted)]">
            Gold Spark aggregations across tumbling, sliding, and session event
            windows.
          </p>
        </div>

        <div
          className="flex flex-wrap items-center gap-1.5"
          role="tablist"
          aria-label="Window aggregation series"
        >
          {WINDOW_OPTIONS_BUTTONS()}
        </div>
      </Card.Header>

      <Card.Content>
        {activePoints.length === 0 ? (
          <div className="rounded-[var(--crm-radius-md)] border border-dashed border-[var(--crm-border)] p-6 text-center text-sm text-[var(--crm-ink-muted)]">
            No time-series buckets recorded for {effectiveWindow} under the
            current filters.
          </div>
        ) : (
          <div className="grid gap-6 lg:grid-cols-2">
            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <h3 className="text-sm font-medium text-[var(--crm-ink)]">
                  Event Outcomes ({effectiveWindow})
                </h3>
                <Chip size="sm" variant="soft">
                  {activePoints.length} windows
                </Chip>
              </div>
              <div className="h-64 w-full">
                <ResponsiveContainer
                  width="100%"
                  height="100%"
                  initialDimension={{ width: 480, height: 256 }}
                >
                  <AreaChart data={activePoints}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#e2e8f0" />
                    <XAxis dataKey="label" tick={{ fontSize: 11 }} />
                    <YAxis tick={{ fontSize: 11 }} allowDecimals={false} />
                    <Tooltip />
                    <Legend />
                    <Area
                      type="monotone"
                      dataKey="successCount"
                      name="Success"
                      stackId="outcomes"
                      stroke="#16a34a"
                      fill="#86efac"
                    />
                    <Area
                      type="monotone"
                      dataKey="deniedCount"
                      name="Denied"
                      stackId="outcomes"
                      stroke="#d97706"
                      fill="#fde68a"
                    />
                    <Area
                      type="monotone"
                      dataKey="failureCount"
                      name="Failure"
                      stackId="outcomes"
                      stroke="#dc2626"
                      fill="#fca5a5"
                    />
                  </AreaChart>
                </ResponsiveContainer>
              </div>
            </div>

            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <h3 className="text-sm font-medium text-[var(--crm-ink)]">
                  Throughput, Active Users & Latency
                </h3>
                <Chip size="sm" variant="soft">
                  ev/s · users · ms
                </Chip>
              </div>
              <div className="h-64 w-full">
                <ResponsiveContainer
                  width="100%"
                  height="100%"
                  initialDimension={{ width: 480, height: 256 }}
                >
                  <LineChart data={activePoints}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#e2e8f0" />
                    <XAxis dataKey="label" tick={{ fontSize: 11 }} />
                    <YAxis yAxisId="left" tick={{ fontSize: 11 }} />
                    <YAxis
                      yAxisId="right"
                      orientation="right"
                      tick={{ fontSize: 11 }}
                    />
                    <Tooltip />
                    <Legend />
                    <Line
                      yAxisId="left"
                      type="monotone"
                      dataKey="throughputEventsPerSec"
                      name="Throughput (ev/s)"
                      stroke="#2563eb"
                      strokeWidth={2}
                      dot={false}
                    />
                    <Line
                      yAxisId="left"
                      type="monotone"
                      dataKey="activeUsers"
                      name="Active users"
                      stroke="#7c3aed"
                      strokeWidth={2}
                      dot={false}
                    />
                    <Line
                      yAxisId="right"
                      type="monotone"
                      dataKey="avgDurationMs"
                      name="Avg duration (ms)"
                      stroke="#ea580c"
                      strokeWidth={2}
                      dot={false}
                    />
                  </LineChart>
                </ResponsiveContainer>
              </div>
            </div>
          </div>
        )}
      </Card.Content>
    </Card>
  );

  function WINDOW_OPTIONS_BUTTONS() {
    return WINDOW_LABELS.map((item) => {
      const count = (seriesByWindow[item.key] ?? []).length;
      const isSelected = effectiveWindow === item.key;
      const isDisabled =
        activeWindowFilter !== "all" && activeWindowFilter !== item.key;
      return (
        <button
          key={item.key}
          type="button"
          role="tab"
          aria-selected={isSelected}
          disabled={isDisabled}
          onClick={() => setSelectedTab(item.key)}
          className={`rounded-md border px-2.5 py-1 text-xs font-medium transition-colors ${
            isSelected
              ? "border-[var(--crm-accent)] bg-[var(--crm-accent)] text-[var(--crm-accent-ink)]"
              : "border-[var(--crm-border)] bg-[var(--crm-surface-subtle)] text-[var(--crm-ink)] hover:bg-[var(--crm-surface)]"
          } disabled:cursor-not-allowed disabled:opacity-45`}
        >
          {item.label} ({count})
        </button>
      );
    });
  }
}
