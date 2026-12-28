import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

test("analytics dashboard isolates REAL and SIMULATED snapshots against the backend and passes accessibility checks", async ({
  page,
}) => {
  const suffix = Date.now();
  const email = `analytics-e2e-${suffix}@example.com`;
  const slug = `analytics-org-${suffix}`;

  await page.goto("/register/");
  await page.getByLabel(/Full name/i).fill("Analytics Owner");
  await page.getByLabel(/Email/i).fill(email);
  await page.getByLabel(/Password/i).fill("password123");
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page).toHaveURL(/\/account\/?$/);

  await page.getByRole("link", { name: "Workspaces" }).click();
  await page.getByLabel(/Workspace name/i).fill("Analytics Org");
  await page.getByLabel(/Workspace slug/i).fill(slug);
  await page.getByRole("button", { name: "Create workspace" }).click();
  await expect(page.getByText(slug)).toBeVisible();

  await page.getByRole("link", { name: "Analytics" }).click();
  await expect(page).toHaveURL(/\/analytics\/?$/);

  await expect(page.getByText("REAL Workspace Snapshots")).toBeVisible();
  await expect(
    page.getByText("No analytics snapshots exported yet"),
  ).toBeVisible();

  await page.getByRole("button", { name: "Academic Demo (SIMULATED)" }).click();

  await expect(page.getByText("SIMULATED Academic Demo")).toBeVisible();
  await expect(
    page
      .getByText("Interactive Tenant Access Graph")
      .or(page.getByText("No synthetic demo datasets available")),
  ).toBeVisible();

  await page.waitForTimeout(300);
  const analyticsAxe = await new AxeBuilder({ page }).analyze();
  expect(analyticsAxe.violations).toEqual([]);
});

test("analytics dashboard renders interactive graph explorer, windowed charts, anomaly signals, and passes accessibility checks", async ({
  page,
}) => {
  const suffix = `${Date.now()}-viz`;
  const email = `analytics-viz-${suffix}@example.com`;
  const slug = `analytics-viz-${suffix}`;
  const nowIso = new Date().toISOString();

  await page.goto("/register/");
  await page.getByLabel(/Full name/i).fill("Analytics Viz Owner");
  await page.getByLabel(/Email/i).fill(email);
  await page.getByLabel(/Password/i).fill("password123");
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(page).toHaveURL(/\/account\/?$/);

  await page.getByRole("link", { name: "Workspaces" }).click();
  await page.getByLabel(/Workspace name/i).fill("Analytics Viz Org");
  await page.getByLabel(/Workspace slug/i).fill(slug);
  await page.getByRole("button", { name: "Create workspace" }).click();
  await expect(page.getByText(slug)).toBeVisible();

  await page.route("**/api/v1/analytics/demo/tenants*", async (route) => {
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        tenants: [
          {
            tenantId: "demo-tenant-e2e",
            metricKeys: [
              "gold.kpi_tumbling_10m",
              "graphframes.summary",
              "graphx.summary",
              "graph.topology",
            ],
            latestGeneratedAt: nowIso,
            snapshotCount: 4,
          },
        ],
      }),
    });
  });

  await page.route("**/api/v1/analytics/demo/activity*", async (route) => {
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        tenantId: "demo-tenant-e2e",
        source: "SIMULATED",
        appliedFilter: { windowType: "all", status: "ALL" },
        supportedFilters: {
          dateRange: true,
          source: true,
          windowType: true,
          operationStatus: true,
          resourceType: false,
          action: false,
        },
        freshness: {
          latestGeneratedAt: nowIso,
          latestExportedAt: nowIso,
          ageSeconds: 8,
          isStale: false,
          staleThresholdSeconds: 300,
          snapshotCount: 2,
        },
        summary: {
          totalEvents: 48,
          successCount: 44,
          failureCount: 2,
          deniedCount: 2,
          filteredEvents: 48,
          successRatePct: 91.7,
          errorRatePct: 8.3,
          avgDurationMs: 13.5,
          maxThroughputPerSec: 1.8,
          peakActiveUsers: 6,
          windowCount: 1,
        },
        seriesByWindow: {
          tumbling_10m: [
            {
              windowType: "tumbling_10m",
              windowStart: nowIso,
              windowEnd: nowIso,
              eventCount: 48,
              successCount: 44,
              failureCount: 2,
              deniedCount: 2,
              filteredCount: 48,
              successRatePct: 91.7,
              errorRatePct: 8.3,
              avgDurationMs: 13.5,
              throughputEventsPerSec: 1.8,
              activeUsers: 6,
              generatedAt: nowIso,
            },
          ],
          sliding_10m_5m: [],
          session_5m: [],
        },
        timeSeries: [],
      }),
    });
  });

  await page.route("**/api/v1/analytics/demo/graph*", async (route) => {
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        tenantId: "demo-tenant-e2e",
        source: "SIMULATED",
        appliedFilter: {},
        supportedFilters: {
          dateRange: true,
          source: true,
          windowType: false,
          operationStatus: false,
          resourceType: true,
          action: true,
        },
        freshness: {
          latestGeneratedAt: nowIso,
          latestExportedAt: nowIso,
          ageSeconds: 8,
          isStale: false,
          staleThresholdSeconds: 300,
          snapshotCount: 2,
        },
        summary: {
          snapshotId: "crm19_v1",
          totalVertices: 3,
          totalEdges: 3,
          vertexCounts: { USER: 1, ROLE: 1, RESOURCE: 1 },
          avgDegree: 2,
          maxDegree: 2,
          totalMotifs: 1,
          authorizedMotifs: 0,
          unauthorizedMotifs: 1,
          connectedComponentCount: 1,
          maxComponentSize: 3,
          degreeParityMismatches: 0,
          partitionStrategy: "EdgePartition2D",
          anomalyCount: 1,
          truncated: false,
        },
        availableResourceTypes: ["company"],
        availableActions: ["company.update"],
        nodes: [
          {
            id: "demo:USER:u1",
            vertexType: "USER",
            entityId: "u1",
            label: "demo-alice",
            inDegree: 0,
            outDegree: 2,
            degree: 2,
            accessedDistinctUsers: 0,
            assignedRoleCount: 1,
            componentId: "comp-1",
            pageRankScore: 0.25,
          },
          {
            id: "demo:ROLE:MANAGER",
            vertexType: "ROLE",
            entityId: "MANAGER",
            label: "MANAGER",
            inDegree: 1,
            outDegree: 1,
            degree: 2,
            accessedDistinctUsers: 0,
            assignedRoleCount: 0,
            componentId: "comp-1",
            pageRankScore: 0.42,
          },
          {
            id: "demo:RESOURCE:c1",
            vertexType: "RESOURCE",
            entityId: "c1",
            resourceType: "company",
            label: "company:c1",
            inDegree: 2,
            outDegree: 0,
            degree: 2,
            accessedDistinctUsers: 1,
            assignedRoleCount: 0,
            componentId: "comp-1",
            pageRankScore: 0.33,
          },
        ],
        edges: [
          {
            src: "demo:USER:u1",
            dst: "demo:ROLE:MANAGER",
            relationship: "HAS_ROLE",
            isAuthorizedEdge: true,
            eventCount: 1,
            actions: [],
          },
          {
            src: "demo:ROLE:MANAGER",
            dst: "demo:RESOURCE:c1",
            relationship: "CAN_ACCESS",
            isAuthorizedEdge: true,
            eventCount: 1,
            actions: [],
          },
          {
            src: "demo:USER:u1",
            dst: "demo:RESOURCE:c1",
            relationship: "ACCESSED",
            isAuthorizedEdge: false,
            eventCount: 2,
            actions: ["company.update"],
          },
        ],
        topPageRank: [],
        anomalies: [
          {
            engine: "graphframes",
            signalId: "sig-e2e-1",
            signalType: "UNAUTHORIZED_ACCESS",
            classification: "REVIEW_SIGNAL",
            severity: "HIGH",
            vertexId: "demo:USER:u1",
            entityId: "u1",
            metricValue: 2,
            details: "Observed ACCESSED without CAN_ACCESS edge",
          },
        ],
      }),
    });
  });

  await page.getByRole("link", { name: "Analytics" }).click();
  await expect(page).toHaveURL(/\/analytics\/?$/);
  await page.getByRole("button", { name: "Academic Demo (SIMULATED)" }).click();

  await expect(page.getByText("SIMULATED Academic Demo")).toBeVisible();
  await expect(page.getByText("Interactive Tenant Access Graph")).toBeVisible();
  await expect(page.getByText("Windowed Activity Time-Series")).toBeVisible();
  await expect(page.getByText("Graph Anomaly Review Signals")).toBeVisible();
  await expect(page.getByText("UNAUTHORIZED_ACCESS")).toBeVisible();

  await page
    .getByRole("button", { name: "Select vertex ROLE MANAGER" })
    .click();
  await expect(page.getByText("0.4200")).toBeVisible();

  await page.waitForTimeout(300);
  const analyticsAxe = await new AxeBuilder({ page }).analyze();
  expect(analyticsAxe.violations).toEqual([]);
});
