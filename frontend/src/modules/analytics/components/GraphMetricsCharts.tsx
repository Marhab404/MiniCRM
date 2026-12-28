"use client";

import { Card, Chip } from "@heroui/react";
import {
  Bar,
  BarChart,
  CartesianGrid,
  Legend,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis,
} from "recharts";
import type { GraphNode, GraphSummary } from "../types";

export interface GraphMetricsChartsProps {
  summary: GraphSummary;
  nodes: ReadonlyArray<GraphNode>;
  topPageRank: ReadonlyArray<GraphNode>;
}

export function GraphMetricsCharts({
  summary,
  nodes,
  topPageRank,
}: GraphMetricsChartsProps) {
  const rankSource = topPageRank.length > 0 ? topPageRank : nodes;
  const pageRankData = rankSource.slice(0, 8).map((node) => ({
    name: node.label.length > 14 ? `${node.label.slice(0, 12)}..` : node.label,
    pageRankScore: Number(node.pageRankScore.toFixed(4)),
    vertexType: node.vertexType,
  }));

  const degreeData = [...nodes]
    .sort((a, b) => b.degree - a.degree)
    .slice(0, 8)
    .map((node) => ({
      name:
        node.label.length > 14 ? `${node.label.slice(0, 12)}..` : node.label,
      inDegree: node.inDegree,
      outDegree: node.outDegree,
    }));

  return (
    <section aria-label="GraphFrames and GraphX metrics" className="space-y-4">
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
          <Card.Content className="space-y-1">
            <p className="text-xs font-medium uppercase tracking-wide text-[var(--crm-ink-muted)]">
              Vertices &amp; Edges
            </p>
            <p className="text-2xl font-bold text-[var(--crm-ink)]">
              {summary.totalVertices} / {summary.totalEdges}
            </p>
            <p className="text-xs text-[var(--crm-ink-muted)]">
              Avg degree {summary.avgDegree.toFixed(2)} · Max{" "}
              {summary.maxDegree}
            </p>
          </Card.Content>
        </Card>

        <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
          <Card.Content className="space-y-1">
            <p className="text-xs font-medium uppercase tracking-wide text-[var(--crm-ink-muted)]">
              Access Motifs
            </p>
            <p className="text-2xl font-bold text-[var(--crm-ink)]">
              {summary.authorizedMotifs} / {summary.totalMotifs}
            </p>
            <p className="text-xs text-[var(--crm-ink-muted)]">
              Unauthorized motifs: {summary.unauthorizedMotifs}
            </p>
          </Card.Content>
        </Card>

        <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
          <Card.Content className="space-y-1">
            <p className="text-xs font-medium uppercase tracking-wide text-[var(--crm-ink-muted)]">
              Connected Components
            </p>
            <p className="text-2xl font-bold text-[var(--crm-ink)]">
              {summary.connectedComponentCount}
            </p>
            <p className="text-xs text-[var(--crm-ink-muted)]">
              Largest community size: {summary.maxComponentSize}
            </p>
          </Card.Content>
        </Card>

        <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
          <Card.Content className="space-y-1">
            <p className="text-xs font-medium uppercase tracking-wide text-[var(--crm-ink-muted)]">
              GraphFrames ↔ GraphX Parity
            </p>
            <div className="flex items-center gap-2 pt-1">
              <Chip
                size="sm"
                variant="soft"
                color={
                  summary.degreeParityMismatches === 0 ? "success" : "warning"
                }
              >
                {summary.degreeParityMismatches} mismatches
              </Chip>
            </div>
            <p className="text-xs text-[var(--crm-ink-muted)]">
              Partitioning: {summary.partitionStrategy || "EdgePartition2D"}
            </p>
          </Card.Content>
        </Card>
      </div>

      <div className="grid gap-4 lg:grid-cols-2">
        <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
          <Card.Header>
            <h3 className="text-base font-semibold text-[var(--crm-ink)]">
              Top PageRank Influential Vertices (GraphX)
            </h3>
          </Card.Header>
          <Card.Content>
            {pageRankData.length === 0 ? (
              <p className="text-sm text-[var(--crm-ink-muted)]">
                No PageRank metrics exported yet.
              </p>
            ) : (
              <div className="h-64 w-full">
                <ResponsiveContainer
                  width="100%"
                  height="100%"
                  initialDimension={{ width: 480, height: 256 }}
                >
                  <BarChart data={pageRankData} layout="vertical">
                    <CartesianGrid strokeDasharray="3 3" stroke="#e2e8f0" />
                    <XAxis type="number" tick={{ fontSize: 11 }} />
                    <YAxis
                      type="category"
                      dataKey="name"
                      width={110}
                      tick={{ fontSize: 11 }}
                    />
                    <Tooltip />
                    <Bar
                      dataKey="pageRankScore"
                      name="PageRank"
                      fill="#2563eb"
                      radius={[0, 4, 4, 0]}
                    />
                  </BarChart>
                </ResponsiveContainer>
              </div>
            )}
          </Card.Content>
        </Card>

        <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
          <Card.Header>
            <h3 className="text-base font-semibold text-[var(--crm-ink)]">
              Vertex In-Degree &amp; Out-Degree Distribution
            </h3>
          </Card.Header>
          <Card.Content>
            {degreeData.length === 0 ? (
              <p className="text-sm text-[var(--crm-ink-muted)]">
                No vertex degree metrics available.
              </p>
            ) : (
              <div className="h-64 w-full">
                <ResponsiveContainer
                  width="100%"
                  height="100%"
                  initialDimension={{ width: 480, height: 256 }}
                >
                  <BarChart data={degreeData}>
                    <CartesianGrid strokeDasharray="3 3" stroke="#e2e8f0" />
                    <XAxis dataKey="name" tick={{ fontSize: 11 }} />
                    <YAxis allowDecimals={false} tick={{ fontSize: 11 }} />
                    <Tooltip />
                    <Legend />
                    <Bar
                      dataKey="inDegree"
                      name="In-degree"
                      stackId="deg"
                      fill="#16a34a"
                    />
                    <Bar
                      dataKey="outDegree"
                      name="Out-degree"
                      stackId="deg"
                      fill="#7c3aed"
                    />
                  </BarChart>
                </ResponsiveContainer>
              </div>
            )}
          </Card.Content>
        </Card>
      </div>
    </section>
  );
}
