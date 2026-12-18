import { apiClient } from './client'
import type { AccountUsageInfo, PaginatedResponse, ProxyQualityCheckResult, WindowStats } from '@/types'
import type {
  ImportReport, ImportResource, PoolImport, PoolInputs, PoolResource, PoolRows,
  PoolStatus, PoolSummary
} from '@/types/privatePool'

// apiClient adds /api/v1 and unwraps { code, message, data }. Scope comes from login.
const root = '/user/private-pool'

async function list<K extends PoolResource>(kind: K, page: number, pageSize: number, signal?: AbortSignal) {
  const { data } = await apiClient.get<PaginatedResponse<PoolRows[K]>>(`${root}/${kind}`, {
    params: { page, page_size: pageSize }, signal
  })
  return data
}

// Pickers must include bindings beyond the first table page.
async function choices<K extends Exclude<PoolResource, 'accounts'>>(kind: K, signal: AbortSignal) {
  const rows: PoolRows[K][] = []
  for (let page = 1; ; page++) {
    const data = await list(kind, page, 100, signal)
    rows.push(...data.items)
    if (!data.items.length || page >= data.pages) return rows
  }
}

export const privatePoolAPI = {
  list,
  choices,
  async summary(signal?: AbortSignal) {
    return (await apiClient.get<PoolSummary>(`${root}/summary`, { signal })).data
  },
  async getAccountUsage(id: number, source?: 'passive' | 'active', force?: boolean) {
    const params: Record<string, string> = {}
    if (source) params.source = source
    if (force) params.force = 'true'
    return (await apiClient.get<AccountUsageInfo>(`${root}/accounts/${id}/usage`, {
      params: Object.keys(params).length ? params : undefined
    })).data
  },
  async getAccountTodayStats(ids: number[]) {
    return (await apiClient.post<{ stats: Record<string, WindowStats> }>(
      `${root}/accounts/today-stats/batch`,
      { account_ids: Array.from(new Set(ids)) }
    )).data
  },
  async getAccountCapacity(ids: number[], signal?: AbortSignal) {
    return (await apiClient.post<{ accounts: Record<string, {
      current_concurrency: number
      current_window_cost?: number
      active_sessions?: number
      current_rpm?: number
    }> }>(
      `${root}/accounts/capacity/batch`,
      { account_ids: Array.from(new Set(ids)) },
      { signal }
    )).data
  },
  async setAccountSchedulable(id: number, schedulable: boolean) {
    return (await apiClient.post<{ id: number; schedulable: boolean }>(
      `${root}/accounts/${id}/schedulable`,
      { schedulable }
    )).data
  },
  async testProxy(id: number) {
    return (await apiClient.post<{
      success: boolean
      message: string
      latency_ms?: number
      ip_address?: string
      city?: string
      region?: string
      country?: string
      country_code?: string
    }>(`${root}/proxies/${id}/test`)).data
  },
  async checkProxyQuality(id: number) {
    return (await apiClient.post<ProxyQualityCheckResult>(`${root}/proxies/${id}/quality-check`)).data
  },
  async batchGroupProxies(ids: number[], proxyGroupId: number | null) {
    return (await apiClient.post<{ updated: number }>(`${root}/proxies/batch-group`, {
      ids: Array.from(new Set(ids)),
      proxy_group_id: proxyGroupId
    })).data
  },
  async batchDeleteProxies(ids: number[]) {
    return (await apiClient.post<{
      deleted_ids: number[]
      skipped: Array<{ id: number; reason: string }>
    }>(`${root}/proxies/batch-delete`, { ids: Array.from(new Set(ids)) })).data
  },
  async previewProxySubscription(url: string) {
    return (await apiClient.post<{
      proxies: PoolImport['proxies']
      protocols: Record<string, number>
      skipped: number
      insecure_count: number
    }>(`${root}/proxies/subscription-preview`, { url })).data
  },
  async get<K extends PoolResource>(kind: K, id: number) {
    return (await apiClient.get<PoolRows[K]>(`${root}/${idPath(kind, id)}`)).data
  },
  async create<K extends PoolResource>(kind: K, input: PoolInputs[K]) {
    return (await apiClient.post<PoolRows[K]>(`${root}/${kind}`, input)).data
  },
  async update<K extends PoolResource>(kind: K, id: number, input: Partial<PoolInputs[K]> & { status?: PoolStatus }) {
    await apiClient.patch(`${root}/${idPath(kind, id)}`, input)
  },
  async remove(kind: PoolResource, id: number) {
    await apiClient.delete(`${root}/${idPath(kind, id)}`)
  },
  // Preview validates the parsed shape. Each committed row goes through the normal
  // owner-scoped create endpoint so server-side ownership checks remain identical.
  async importRows(kind: ImportResource, rows: PoolImport, dryRun: boolean, acknowledgeInsecureTLS = false) {
    const items = kind === 'accounts' ? rows.accounts : rows.proxies
    const report: ImportReport = { created: 0, reused: 0, failed: 0, errors: [] }
    if (dryRun) {
      report.created = items.length
      return report
    }
    if (kind === 'proxies' && rows.proxies.some(item => Boolean(item.mihomo_config))) {
      const { data } = await apiClient.post<{ created: number; reused: number; failed: number }>(
        `${root}/proxies/subscription-import`,
        { proxies: rows.proxies, acknowledge_insecure_tls: acknowledgeInsecureTLS }
      )
      return { ...report, ...data }
    }

    for (const [index, item] of items.entries()) {
      try {
        if (kind === 'accounts') {
          const { proxy_key: _proxyKey, ...account } = item
          await apiClient.post(`${root}/accounts`, account)
        } else {
          const { proxy_key: _proxyKey, ...proxy } = item
          await apiClient.post(`${root}/proxies`, proxy)
        }
        report.created++
      } catch (error) {
        report.failed++
        const status = (error as { status?: number }).status
        report.errors?.push({
          row: index + 1,
          kind: kind === 'accounts' ? 'account' : 'proxy',
          code: status === 403 ? 'private_pool_disabled' : 'row_rejected'
        })
      }
    }
    return report
  }
}

function idPath(kind: PoolResource, id: number) {
  if (!Number.isSafeInteger(id) || id <= 0) throw new Error('Invalid resource ID')
  return `${kind}/${id}`
}
