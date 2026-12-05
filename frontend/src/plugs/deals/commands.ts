import { httpDelete, httpPatch, httpPost } from "@/core/http";
import {
  type Deal,
  type DealInput,
  type DealStage,
  dealInputSchema,
  dealSchema,
} from "@/modules/deals";

export async function createDeal(input: DealInput): Promise<Deal> {
  const valid = dealInputSchema.parse(input);
  const payload = await httpPost<unknown>(
    "/api/v1/workspaces/current/deals",
    valid,
  );
  return dealSchema.parse(payload);
}

export async function updateDeal(
  dealId: string,
  input: DealInput,
): Promise<Deal> {
  const valid = dealInputSchema.parse(input);
  const payload = await httpPatch<unknown>(
    `/api/v1/workspaces/current/deals/${encodeURIComponent(dealId)}`,
    valid,
  );
  return dealSchema.parse(payload);
}

export async function transitionDealStage(
  dealId: string,
  stage: DealStage,
): Promise<Deal> {
  const payload = await httpPatch<unknown>(
    `/api/v1/workspaces/current/deals/${encodeURIComponent(dealId)}/stage`,
    { stage },
  );
  return dealSchema.parse(payload);
}

export async function deleteDeal(dealId: string): Promise<void> {
  await httpDelete<void>(
    `/api/v1/workspaces/current/deals/${encodeURIComponent(dealId)}`,
  );
}
