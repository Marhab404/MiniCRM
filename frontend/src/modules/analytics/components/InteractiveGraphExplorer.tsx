"use client";

import { Button, Card, Chip } from "@heroui/react";
import { useEffect, useMemo, useState } from "react";
import type { GraphEdge, GraphNode, GraphSummary } from "../types";

export interface InteractiveGraphExplorerProps {
  nodes: ReadonlyArray<GraphNode>;
  edges: ReadonlyArray<GraphEdge>;
  summary: GraphSummary;
}

interface PositionedNode {
  node: GraphNode;
  x: number;
  y: number;
}

const NODE_COLORS: Record<string, { fill: string; stroke: string }> = {
  USER: { fill: "#dbeafe", stroke: "#1d4ed8" },
  ROLE: { fill: "#fef3c7", stroke: "#b45309" },
  RESOURCE: { fill: "#dcfce7", stroke: "#15803d" },
};

function edgeStroke(edge: GraphEdge): { color: string; dash?: string } {
  if (edge.relationship === "HAS_ROLE") {
    return { color: "#2563eb" };
  }
  if (edge.relationship === "CAN_ACCESS") {
    return { color: "#16a34a" };
  }
  if (edge.relationship === "ACCESSED" && !edge.isAuthorizedEdge) {
    return { color: "#dc2626", dash: "5 4" };
  }
  return { color: "#475569" };
}

function shortNodeLabel(node: GraphNode): string {
  const base = node.label || node.entityId;
  return base.length > 16 ? `${base.slice(0, 14)}..` : base;
}

export function InteractiveGraphExplorer({
  nodes,
  edges,
  summary,
}: InteractiveGraphExplorerProps) {
  const [selectedNodeId, setSelectedNodeId] = useState<string | null>(
    nodes[0]?.id ?? null,
  );
  const [showEdgeLabels, setShowEdgeLabels] = useState(true);

  useEffect(() => {
    if (nodes.length === 0) {
      setSelectedNodeId(null);
      return;
    }
    if (!selectedNodeId || !nodes.some((n) => n.id === selectedNodeId)) {
      setSelectedNodeId(nodes[0]?.id ?? null);
    }
  }, [nodes, selectedNodeId]);

  const layout = useMemo(() => {
    const columns: Record<"USER" | "ROLE" | "RESOURCE", GraphNode[]> = {
      USER: [],
      ROLE: [],
      RESOURCE: [],
    };
    for (const node of nodes) {
      if (node.vertexType === "USER") {
        columns.USER.push(node);
      } else if (node.vertexType === "ROLE") {
        columns.ROLE.push(node);
      } else {
        columns.RESOURCE.push(node);
      }
    }

    const maxRows = Math.max(
      1,
      columns.USER.length,
      columns.ROLE.length,
      columns.RESOURCE.length,
    );
    const height = Math.max(360, maxRows * 74 + 60);
    const width = 760;

    const columnX: Record<"USER" | "ROLE" | "RESOURCE", number> = {
      USER: 120,
      ROLE: 380,
      RESOURCE: 640,
    };

    const positions = new Map<string, PositionedNode>();
    for (const colKey of ["USER", "ROLE", "RESOURCE"] as const) {
      const colNodes = columns[colKey];
      const spacing = height / (colNodes.length + 1);
      colNodes.forEach((node, idx) => {
        positions.set(node.id, {
          node,
          x: columnX[colKey],
          y: spacing * (idx + 1),
        });
      });
    }

    return { width, height, positions };
  }, [nodes]);

  const selectedNode = useMemo(
    () => nodes.find((n) => n.id === selectedNodeId) ?? null,
    [nodes, selectedNodeId],
  );

  const incidentEdges = useMemo(() => {
    if (!selectedNodeId) {
      return [];
    }
    return edges.filter(
      (edge) => edge.src === selectedNodeId || edge.dst === selectedNodeId,
    );
  }, [edges, selectedNodeId]);

  return (
    <Card className="border border-[var(--crm-border)] bg-[var(--crm-surface)] shadow-[var(--crm-shadow-sm)]">
      <Card.Header className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div>
          <h2 className="text-lg font-semibold text-[var(--crm-ink)]">
            Interactive Tenant Access Graph
          </h2>
          <p className="text-xs text-[var(--crm-ink-muted)]">
            User → Role → Resource relationships exported from GraphFrames &amp;
            GraphX snapshots ({nodes.length} vertices, {edges.length} edges).
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {summary.truncated ? (
            <Chip size="sm" variant="soft" color="warning">
              View capped for latency ({summary.totalVertices} total vertices)
            </Chip>
          ) : null}
          <Button
            size="sm"
            variant="secondary"
            onPress={() => setShowEdgeLabels((prev) => !prev)}
          >
            {showEdgeLabels ? "Hide edge labels" : "Show edge labels"}
          </Button>
        </div>
      </Card.Header>

      <Card.Content>
        {nodes.length === 0 ? (
          <div className="rounded-[var(--crm-radius-md)] border border-dashed border-[var(--crm-border)] p-8 text-center text-sm text-[var(--crm-ink-muted)]">
            No graph vertices match the active tenant or filter criteria.
          </div>
        ) : (
          <div className="grid gap-4 lg:grid-cols-12">
            <div className="space-y-3 lg:col-span-8">
              <div className="flex flex-wrap items-center gap-3 text-xs text-[var(--crm-ink-muted)]">
                <span className="inline-flex items-center gap-1.5">
                  <span className="inline-block h-3 w-3 rounded-full border border-[#1d4ed8] bg-[#dbeafe]" />
                  USER
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <span className="inline-block h-3 w-3 rounded-full border border-[#b45309] bg-[#fef3c7]" />
                  ROLE
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <span className="inline-block h-3 w-3 rounded-full border border-[#15803d] bg-[#dcfce7]" />
                  RESOURCE
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <span className="inline-block h-0.5 w-4 bg-[#2563eb]" />
                  HAS_ROLE
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <span className="inline-block h-0.5 w-4 bg-[#16a34a]" />
                  CAN_ACCESS
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <span className="inline-block h-0.5 w-4 bg-[#475569]" />
                  ACCESSED
                </span>
                <span className="inline-flex items-center gap-1.5">
                  <span className="inline-block h-0.5 w-4 border-b-2 border-dashed border-[#dc2626]" />
                  Unauthorized ACCESSED
                </span>
              </div>

              <div className="overflow-x-auto rounded-[var(--crm-radius-md)] border border-[var(--crm-border)] bg-[var(--crm-surface-subtle)] p-2">
                <div className="relative w-full min-w-[540px]">
                  <svg
                    viewBox={`0 0 ${layout.width} ${layout.height}`}
                    className="block h-auto w-full"
                    role="img"
                    aria-label="Interactive tenant user role resource access graph"
                  >
                    <title>Tenant Access Graph</title>
                    <defs>
                      <marker
                        id="crm-arrow"
                        viewBox="0 0 10 10"
                        refX="9"
                        refY="5"
                        markerWidth="6"
                        markerHeight="6"
                        orient="auto-start-reverse"
                      >
                        <path d="M 0 1 L 10 5 L 0 9 z" fill="#64748b" />
                      </marker>
                    </defs>

                    <text
                      x="120"
                      y="24"
                      textAnchor="middle"
                      className="fill-slate-500 text-[11px] font-semibold"
                    >
                      USERS
                    </text>
                    <text
                      x="380"
                      y="24"
                      textAnchor="middle"
                      className="fill-slate-500 text-[11px] font-semibold"
                    >
                      ROLES
                    </text>
                    <text
                      x="640"
                      y="24"
                      textAnchor="middle"
                      className="fill-slate-500 text-[11px] font-semibold"
                    >
                      RESOURCES
                    </text>

                    {edges.map((edge) => {
                      const fromPos = layout.positions.get(edge.src);
                      const toPos = layout.positions.get(edge.dst);
                      if (!fromPos || !toPos) {
                        return null;
                      }
                      const style = edgeStroke(edge);
                      const isHighlighted =
                        selectedNodeId !== null &&
                        (edge.src === selectedNodeId ||
                          edge.dst === selectedNodeId);
                      const opacity =
                        selectedNodeId === null || isHighlighted ? 0.9 : 0.2;
                      const midX = (fromPos.x + toPos.x) / 2;
                      const midY = (fromPos.y + toPos.y) / 2 - 6;

                      return (
                        <g
                          key={`${edge.src}->${edge.dst}:${edge.relationship}`}
                          opacity={opacity}
                        >
                          <line
                            x1={fromPos.x}
                            y1={fromPos.y}
                            x2={toPos.x}
                            y2={toPos.y}
                            stroke={style.color}
                            strokeWidth={isHighlighted ? 2.5 : 1.5}
                            strokeDasharray={style.dash}
                            markerEnd="url(#crm-arrow)"
                          />
                          {showEdgeLabels && isHighlighted ? (
                            <text
                              x={midX}
                              y={midY}
                              textAnchor="middle"
                              className="fill-slate-700 text-[10px] font-medium"
                            >
                              {edge.relationship}
                              {edge.eventCount > 0
                                ? ` (${edge.eventCount})`
                                : ""}
                            </text>
                          ) : null}
                        </g>
                      );
                    })}

                    {nodes.map((node) => {
                      const pos = layout.positions.get(node.id);
                      if (!pos) {
                        return null;
                      }
                      const palette = NODE_COLORS[node.vertexType] ?? {
                        fill: "#f1f5f9",
                        stroke: "#334155",
                      };
                      const isSelected = node.id === selectedNodeId;
                      const radius = Math.min(26, 15 + node.degree * 1.2);

                      return (
                        <g key={node.id}>
                          <circle
                            cx={pos.x}
                            cy={pos.y}
                            r={radius}
                            fill={palette.fill}
                            stroke={isSelected ? "#0f172a" : palette.stroke}
                            strokeWidth={isSelected ? 3 : 1.8}
                          />
                          <text
                            x={pos.x}
                            y={pos.y + 3}
                            textAnchor="middle"
                            className="fill-slate-900 text-[10px] font-semibold"
                          >
                            {node.vertexType.slice(0, 1)}
                          </text>
                          <text
                            x={pos.x}
                            y={pos.y + radius + 13}
                            textAnchor="middle"
                            className="fill-slate-800 text-[10px] font-medium"
                          >
                            {shortNodeLabel(node)}
                          </text>
                        </g>
                      );
                    })}
                  </svg>

                  {nodes.map((node) => {
                    const pos = layout.positions.get(node.id);
                    if (!pos) {
                      return null;
                    }
                    const radius = Math.min(26, 15 + node.degree * 1.2);
                    const diameterPctW = ((radius * 2) / layout.width) * 100;
                    const diameterPctH = ((radius * 2) / layout.height) * 100;

                    return (
                      <button
                        key={`btn-${node.id}`}
                        type="button"
                        aria-label={`Select vertex ${node.vertexType} ${node.label}`}
                        aria-pressed={node.id === selectedNodeId}
                        onClick={() => setSelectedNodeId(node.id)}
                        style={{
                          left: `${(pos.x / layout.width) * 100}%`,
                          top: `${(pos.y / layout.height) * 100}%`,
                          width: `${diameterPctW}%`,
                          height: `${diameterPctH}%`,
                        }}
                        className="absolute -translate-x-1/2 -translate-y-1/2 cursor-pointer rounded-full bg-transparent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--crm-accent)]"
                      />
                    );
                  })}
                </div>
              </div>
            </div>

            <div
              id="vertex-inspector"
              className="space-y-3 rounded-[var(--crm-radius-md)] border border-[var(--crm-border)] bg-[var(--crm-surface-subtle)] p-4 lg:col-span-4"
            >
              <div className="flex items-center justify-between">
                <h3 className="text-sm font-semibold text-[var(--crm-ink)]">
                  Vertex Inspector
                </h3>
                {selectedNode ? (
                  <Chip size="sm" variant="soft">
                    {selectedNode.vertexType}
                  </Chip>
                ) : null}
              </div>

              {selectedNode ? (
                <div className="space-y-3 text-xs">
                  <div>
                    <p className="font-semibold text-[var(--crm-ink)]">
                      {selectedNode.label}
                    </p>
                    <p className="break-all font-mono text-[11px] text-[var(--crm-ink-muted)]">
                      {selectedNode.id}
                    </p>
                  </div>

                  <dl className="grid grid-cols-2 gap-2 rounded border border-[var(--crm-border)] bg-[var(--crm-surface)] p-2.5">
                    <div>
                      <dt className="text-[var(--crm-ink-muted)]">
                        Degree (in / out)
                      </dt>
                      <dd className="font-semibold text-[var(--crm-ink)]">
                        {selectedNode.degree} ({selectedNode.inDegree} /{" "}
                        {selectedNode.outDegree})
                      </dd>
                    </div>
                    <div>
                      <dt className="text-[var(--crm-ink-muted)]">PageRank</dt>
                      <dd className="font-semibold text-[var(--crm-ink)]">
                        {selectedNode.pageRankScore.toFixed(4)}
                      </dd>
                    </div>
                    <div>
                      <dt className="text-[var(--crm-ink-muted)]">
                        Component ID
                      </dt>
                      <dd className="font-mono text-[var(--crm-ink)]">
                        {selectedNode.componentId ?? "—"}
                      </dd>
                    </div>
                    <div>
                      <dt className="text-[var(--crm-ink-muted)]">
                        Distinct users / roles
                      </dt>
                      <dd className="font-semibold text-[var(--crm-ink)]">
                        {selectedNode.accessedDistinctUsers} /{" "}
                        {selectedNode.assignedRoleCount}
                      </dd>
                    </div>
                  </dl>

                  <div className="space-y-1.5">
                    <p className="font-medium text-[var(--crm-ink)]">
                      Incident relationships ({incidentEdges.length})
                    </p>
                    {incidentEdges.length === 0 ? (
                      <p className="text-[var(--crm-ink-muted)]">
                        No visible edges for this vertex under active filters.
                      </p>
                    ) : (
                      <div className="space-y-1.5">
                        <ul className="space-y-1.5">
                          {incidentEdges.slice(0, 12).map((edge) => (
                            <li
                              key={`${edge.src}->${edge.dst}:${edge.relationship}`}
                              className="rounded border border-[var(--crm-border)] bg-[var(--crm-surface)] px-2 py-1.5"
                            >
                              <div className="flex items-center justify-between gap-2">
                                <span className="font-mono text-[11px] font-semibold text-[var(--crm-ink)]">
                                  {edge.relationship}
                                </span>
                                {!edge.isAuthorizedEdge &&
                                edge.relationship === "ACCESSED" ? (
                                  <Chip size="sm" variant="soft" color="danger">
                                    Review
                                  </Chip>
                                ) : (
                                  <Chip
                                    size="sm"
                                    variant="soft"
                                    color="success"
                                  >
                                    OK
                                  </Chip>
                                )}
                              </div>
                              <p className="truncate font-mono text-[10px] text-[var(--crm-ink-muted)]">
                                {edge.src === selectedNode.id
                                  ? `→ ${edge.dst}`
                                  : `← ${edge.src}`}
                              </p>
                              {edge.actions.length > 0 ? (
                                <p className="text-[10px] text-[var(--crm-ink-muted)]">
                                  Actions: {edge.actions.join(", ")} (
                                  {edge.eventCount})
                                </p>
                              ) : null}
                            </li>
                          ))}
                        </ul>
                        {incidentEdges.length > 12 ? (
                          <p className="text-[11px] text-[var(--crm-ink-muted)]">
                            Showing 12 of {incidentEdges.length} incident edges.
                          </p>
                        ) : null}
                      </div>
                    )}
                  </div>
                </div>
              ) : (
                <p className="text-xs text-[var(--crm-ink-muted)]">
                  Click any vertex in the graph to inspect degrees, PageRank,
                  connected component, and relationships.
                </p>
              )}
            </div>
          </div>
        )}
      </Card.Content>
    </Card>
  );
}
