import "server-only";
import { api, attempt, type Dataset, type LeaderboardEntry, type Result } from "./api";

export interface StrategyAppearance extends LeaderboardEntry {
  dataset: Pick<Dataset, "id" | "name" | "intent_count">;
}

/** Every leaderboard entry for every dataset. The contract has no per-strategy endpoint, so history is assembled from the leaderboards. */
export async function loadAllAppearances(): Promise<Result<StrategyAppearance[]>> {
  return attempt(async () => {
    const { datasets } = await api.listDatasets();
    const boards = await Promise.all(datasets.map((d) => api.getLeaderboard(d.id)));
    return boards.flatMap((b) => b.ranked.map((e) => ({ ...e, dataset: b.dataset })));
  });
}

export async function strategyIds(): Promise<string[]> {
  const res = await loadAllAppearances();
  if (!res.ok) return [];
  return [...new Set(res.data.map((a) => a.strategy))].sort();
}

export async function datasetIds(): Promise<string[]> {
  const res = await attempt(() => api.listDatasets());
  return res.ok ? res.data.datasets.map((d) => d.id) : [];
}
