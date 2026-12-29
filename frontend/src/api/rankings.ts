/**
 * Site Rankings API (admin-only overall leaderboard endpoint)
 * Displays overall spending, request, and token rankings for administrators.
 */

import { apiClient } from './client'

export type RankingPeriod = 'today' | 'yesterday' | 'week' | 'month'

export interface RankingMe {
  rank: number | null
  value: number
  requests: number
  tokens: number
  percentile: number | null
  gap_to_prev: number | null
}

export interface RankingItem {
  rank: number
  user_id?: number
  username?: string
  email?: string
  display_name: string
  value?: number | null
  requests: number
  tokens: number
  is_me: boolean
}

export interface SiteRankingsResponse {
  period: RankingPeriod
  available_periods: RankingPeriod[]
  timezone: string
  start_date: string
  end_date: string
  updated_at: string
  metric: string
  show_amount: boolean
  total_participants: number
  me: RankingMe
  items: RankingItem[]
}

export interface GetSiteRankingsParams {
  period?: RankingPeriod
  limit?: number
}

export async function getSiteRankings(
  params: GetSiteRankingsParams = {},
  options?: { signal?: AbortSignal }
): Promise<SiteRankingsResponse> {
  const { data } = await apiClient.get<SiteRankingsResponse>('/admin/rankings', {
    params: {
      period: params.period ?? 'month',
      limit: params.limit ?? 20,
    },
    signal: options?.signal,
  })
  return data
}

export const rankingsAPI = {
  getSiteRankings,
}

export default rankingsAPI
