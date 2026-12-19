<template>
  <AppLayout>
    <div v-if="!owner || denied" role="alert" class="card card-body">{{ t('privatePool.denied') }}</div>
    <div v-else class="space-y-5">
      <div class="grid grid-cols-3 gap-2 sm:gap-4">
        <button
          v-for="tab in poolTabs" :key="tab" :aria-pressed="activeTab === tab"
          class="card p-3 text-left sm:p-5"
          :class="{ 'ring-2 ring-primary-500': activeTab === tab }"
          @click="selectResource(tab)"
        >
          <span class="text-sm text-gray-600 dark:text-gray-300">{{ t(`privatePool.${tab}`) }}</span>
          <span class="mt-1 block text-2xl font-semibold tabular-nums">
            {{ summary?.[tab] ?? '–' }}
            <small v-if="summary?.limits?.[tab] != null" class="text-sm text-gray-500">
              / {{ summary.limits[tab] }}
            </small>
          </span>
          <span v-if="tab === 'accounts' && summary" class="text-xs text-gray-500 dark:text-gray-400">
            {{ t('privatePool.health', { available: summary.available_accounts, abnormal: summary.abnormal_accounts }) }}
          </span>
        </button>
      </div>
      <div class="rounded-xl bg-primary-50 p-4 text-sm text-primary-800 dark:bg-primary-900/30 dark:text-primary-200">
        <p v-if="summary && !summary.accounts" class="mb-1 font-medium">{{ t('privatePool.setup') }}</p>
        {{ t('privatePool.billing') }}
        <RouterLink to="/keys" class="ml-1 underline">{{ t('nav.apiKeys') }}</RouterLink>
      </div>

      <TablePageLayout content-height>
        <template #filters>
          <div class="flex flex-col justify-between gap-4 lg:flex-row lg:items-start">
            <div class="flex flex-1 flex-wrap items-center gap-3">
              <div class="relative w-full sm:w-64">
                <Icon name="search" size="md"
                  class="absolute left-3 top-1/2 -translate-y-1/2 text-gray-400 dark:text-gray-500" />
                <input v-model="searchQuery" type="text" :placeholder="t('common.search')"
                  class="input pl-10" />
              </div>
              <Select v-if="kind === 'groups' || kind === 'accounts'" v-model="filters.platform"
                :options="platformOptions" :placeholder="t('admin.groups.allPlatforms')" class="w-44" />
              <Select v-if="kind !== 'proxy-groups'" v-model="filters.status"
                :options="statusOptions" :placeholder="t('admin.groups.allStatus')" class="w-40" />
              <Select v-if="kind === 'proxies'" v-model="filters.protocol"
                :options="protocolOptions" :placeholder="t('admin.proxies.allProtocols')" class="w-40" />
              <Select v-if="kind === 'proxies'" v-model="filters.proxyGroup"
                :options="proxyGroupOptions" :placeholder="t('admin.proxies.allProxyGroups')" class="w-52" />
            </div>
            <div class="flex w-full flex-shrink-0 flex-wrap items-center justify-end gap-2 lg:w-auto">
              <button class="btn btn-secondary" :disabled="loading" :title="t('common.refresh')" @click="refreshAccounts">
                <Icon name="refresh" size="md" :class="loading ? 'animate-spin' : ''" />
              </button>
              <button v-if="kind === 'proxies'" class="btn btn-secondary"
                :disabled="loading || batchTesting || (selectedIds.length === 0 && filteredRows.length === 0)"
                @click="runBatchTests">
                <Icon name="play" size="md" class="mr-2" />
                {{ batchTesting ? t('common.processing') : t('admin.proxies.testConnection') }}
              </button>
              <button v-if="kind === 'proxies'" class="btn btn-secondary"
                :disabled="loading || batchQualityChecking || (selectedIds.length === 0 && filteredRows.length === 0)"
                @click="runBatchQualityChecks">
                <Icon name="shield" size="md" class="mr-2" :class="batchQualityChecking ? 'animate-pulse' : ''" />
                {{ batchQualityChecking ? t('common.processing') : t('admin.proxies.batchQualityCheck') }}
              </button>
              <button v-if="kind === 'proxies'" class="btn btn-secondary"
                :disabled="selectedIds.length === 0 || saving" @click="showBatchGroupDialog = true">
                <Icon name="swap" size="md" class="mr-2" />
                {{ t('admin.proxies.batchMove') }}
              </button>
              <button v-if="kind === 'proxies'" class="btn btn-danger"
                :disabled="selectedIds.length === 0 || saving" @click="showBatchDeleteDialog = true">
                <Icon name="trash" size="md" class="mr-2" />
                {{ t('admin.proxies.batchDeleteAction') }}
              </button>
              <button v-if="kind === 'accounts' || kind === 'proxies'" class="btn btn-secondary"
                :disabled="!ready" @click="dialog = 'import'">{{ t('common.import') }}</button>
              <button v-if="activeTab === 'proxies'" class="btn btn-secondary"
                @click="selectResource(kind === 'proxies' ? 'proxy-groups' : 'proxies')">
                {{ t(kind === 'proxies' ? 'privatePool.proxy-groups' : 'privatePool.proxies') }}
              </button>
              <button class="btn btn-primary" :disabled="!ready" @click="openEditor()">
                <Icon name="plus" size="md" class="mr-2" />
                {{ t(`privatePool.create.${kind}`) }}
              </button>
            </div>
          </div>
        </template>

        <template #table>
          <div
            v-if="kind === 'accounts' || kind === 'proxies'"
            class="mb-3 flex flex-wrap items-center gap-3 rounded-lg bg-primary-50 p-3 dark:bg-primary-900/20"
          >
            <span class="text-sm font-medium text-primary-900 dark:text-primary-100">
              {{ t('common.selectedCount', { count: selectedIds.length }) }}
            </span>
            <button class="text-xs font-medium text-primary-700 dark:text-primary-300" @click="selectCurrentPage">
              {{ t('admin.accounts.bulkActions.selectCurrentPage') }}
            </button>
            <button class="text-xs font-medium text-primary-700 dark:text-primary-300" @click="selectAllFiltered">
              {{ t('admin.accounts.bulkActions.selectAllResults', { count: filteredRows.length }) }}
            </button>
            <button class="text-xs font-medium text-primary-700 dark:text-primary-300" @click="clearSelectedRows">
              {{ t('admin.accounts.bulkActions.clear') }}
            </button>
          </div>
          <div ref="selectionTable">
          <DataTable
            :columns="columns"
            :data="pageRows"
            :loading="loading"
            row-key="id"
            :selectable="kind === 'accounts' || kind === 'proxies'"
            :selected-keys="kind === 'accounts' || kind === 'proxies' ? selectedIds : []"
            @update:selected-keys="handleSelectionChange"
          >
            <template #cell-name="{ row, value }">
              <div class="flex min-w-0 flex-col">
                <span class="font-medium text-gray-900 dark:text-white">{{ value }}</span>
                <span
                  v-if="accountDisplayEmail(row as PoolAccount)"
                  class="max-w-[200px] truncate text-xs text-gray-500 dark:text-gray-400"
                  :title="accountDisplayEmail(row as PoolAccount)"
                >
                  {{ accountDisplayEmail(row as PoolAccount) }}
                </span>
              </div>
            </template>
            <template #cell-owner_user>
              <span v-if="auth.user" class="text-sm text-gray-700 dark:text-gray-300">
                {{ auth.user.username || auth.user.email || `#${auth.user.id}` }}
                <span class="ml-1 font-mono text-xs text-gray-500">#{{ auth.user.id }}</span>
              </span>
              <span v-else class="text-sm text-gray-500">–</span>
            </template>
            <template #cell-id="{ value }">
              <span class="font-mono text-xs text-gray-500 dark:text-gray-400">#{{ value }}</span>
            </template>
            <template #cell-platform="{ value }">
              <span class="badge badge-primary">{{ value }}</span>
            </template>
            <template #cell-groups="{ row }">
              <AccountGroupsCell :groups="accountGroupsForRow(row as PoolAccount)" :max-display="4" />
            </template>
            <template #cell-platform_type="{ row }">
              <div class="flex min-w-0 flex-col gap-1">
                <PlatformTypeBadge
                  :platform="row.platform as AccountPlatform"
                  :type="row.type as AccountType"
                  :auth-mode="accountString(row.credentials?.auth_mode)"
                  :plan-type="accountPlanType(row as PoolAccount)"
                  :privacy-mode="accountString(row.extra?.privacy_mode)"
                  :subscription-expires-at="accountString(row.credentials?.subscription_expires_at)"
                />
                <span
                  v-if="antigravityTier(row as PoolAccount)"
                  :class="['inline-block rounded px-1.5 py-0.5 text-[10px] font-medium', antigravityTier(row as PoolAccount)?.className]"
                >
                  {{ antigravityTier(row as PoolAccount)?.label }}
                </span>
                <div
                  v-if="openAICompactMeta(row as PoolAccount)"
                  :class="['inline-flex items-center gap-1.5 pl-0.5 text-[11px] font-medium leading-4', openAICompactMeta(row as PoolAccount)?.className]"
                >
                  <span :class="['h-1.5 w-1.5 rounded-full', openAICompactMeta(row as PoolAccount)?.dotClass]" />
                  <span>{{ openAICompactMeta(row as PoolAccount)?.label }}</span>
                </div>
              </div>
            </template>
            <template #cell-capacity="{ row }">
              <AccountCapacityCell :account="accountForDisplay(row as PoolAccount)" />
            </template>
            <template #cell-schedulable="{ row }">
              <button
                type="button"
                :disabled="togglingSchedulable === row.id"
                class="relative inline-flex h-5 w-9 flex-shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 ease-in-out focus:outline-none focus:ring-2 focus:ring-primary-500 focus:ring-offset-2 disabled:cursor-not-allowed disabled:opacity-50 dark:focus:ring-offset-dark-800"
                :class="[row.schedulable ? 'bg-primary-500 hover:bg-primary-600' : 'bg-gray-200 hover:bg-gray-300 dark:bg-dark-600 dark:hover:bg-dark-500']"
                :title="row.schedulable ? t('admin.accounts.schedulableEnabled') : t('admin.accounts.schedulableDisabled')"
                @click="toggleAccountSchedulable(row as PoolAccount)"
              >
                <span
                  class="pointer-events-none inline-block h-4 w-4 transform rounded-full bg-white shadow ring-0 transition duration-200 ease-in-out"
                  :class="[row.schedulable ? 'translate-x-4' : 'translate-x-0']"
                />
              </button>
            </template>
            <template #cell-status="{ row, value }">
              <AccountStatusIndicator
                v-if="kind === 'accounts'"
                :account="accountForDisplay(row as PoolAccount)"
                @show-temp-unsched="showPrivateTempUnsched"
              />
              <span v-else class="badge" :class="value === 'active' ? 'badge-success' : 'badge-gray'">
                {{ t(`privatePool.status.${value}`) }}
              </span>
            </template>
            <template #cell-usage="{ row }">
              <AccountUsageCell
                :account="accountForUsage(row)"
                :today-stats="todayStatsByAccountId[String(row.id)] ?? null"
                :today-stats-loading="todayStatsLoading"
                :manual-refresh-token="usageRefreshToken"
                :usage-fetcher="fetchAccountUsage"
                read-only
              />
            </template>
            <template #cell-today_stats="{ row }">
              <AccountTodayStatsCell
                :stats="todayStatsByAccountId[String(row.id)] ?? null"
                :loading="todayStatsLoading"
                :error="todayStatsError"
              />
            </template>
            <template #header-usage="{ column }">
              <div class="flex items-center">
                <span>{{ column.label }}</span>
                <HelpTooltip :content="t('admin.accounts.usageWindowsHint')" width-class="w-72" />
              </div>
            </template>
            <template #cell-proxy="{ row }">
              <span>{{ lookup(proxies, row.proxy_id) }}</span>
            </template>
            <template #cell-proxy_group="{ row }">
              <span>{{ row.proxy_group_id ? lookup(proxyGroups, row.proxy_group_id) : '—' }}</span>
            </template>
            <template #cell-protocol_address="{ row }">
              <div class="font-mono text-xs">{{ row.protocol.toUpperCase() }}</div>
              <div class="font-mono text-xs text-gray-500 dark:text-gray-400">{{ row.host }}:{{ row.port }}</div>
            </template>
            <template #cell-auth="{ row }">
              <span class="font-mono text-xs">{{ row.username || '—' }}</span>
            </template>
            <template #cell-expires_at="{ row }">
              {{ formatTimestamp(row.expires_at) }}
            </template>
            <template #cell-created_at="{ row }">
              {{ formatTimestamp(row.created_at) }}
            </template>
            <template #cell-latency="{ row }">
              <div class="flex flex-col gap-1">
                <span v-if="proxyTestDisplay(row as PoolProxy)" class="badge"
                  :class="proxyTestDisplay(row as PoolProxy)?.success ? 'badge-success' : 'badge-danger'"
                  :title="proxyTestDisplay(row as PoolProxy)?.message || undefined">
                  {{ proxyTestDisplay(row as PoolProxy)?.success
                    ? `${proxyTestDisplay(row as PoolProxy)?.latency_ms ?? '-'}ms`
                    : t('admin.proxies.latencyFailed') }}
                </span>
                <span v-else class="text-sm text-gray-400">-</span>
                <span v-if="proxyQualityDisplay(row as PoolProxy)" class="text-xs text-gray-500 dark:text-gray-400"
                  :title="proxyQualityDisplay(row as PoolProxy)?.summary || undefined">
                  {{ t('admin.proxies.qualityInline', {
                    grade: proxyQualityDisplay(row as PoolProxy)?.grade || '-',
                    score: proxyQualityDisplay(row as PoolProxy)?.score ?? '-'
                  }) }}
                  <span class="badge ml-1"
                    :class="qualityOverallStatusClass(proxyQualityDisplay(row as PoolProxy)?.status)">
                    {{ qualityOverallStatusLabel(proxyQualityDisplay(row as PoolProxy)?.status) }}
                  </span>
                </span>
              </div>
            </template>
            <template #cell-priority="{ row }">
              <AccountPriorityCell
                :account="accountForDisplay(row as PoolAccount)"
                :update-fetcher="updatePrivateAccountPriority"
                @updated="handlePrivateAccountUpdated"
                @error="(message) => app.showError(message)"
              />
            </template>
            <template #cell-last_used_at="{ row }">
              {{ formatTimestamp(row.last_used_at) }}
            </template>
            <template #cell-count="{ row }">
              {{ kind === 'proxy-groups'
                ? t('privatePool.proxyCount', { count: row.total_count })
                : t('privatePool.accountCount', { count: row.account_count }) }}
            </template>
            <template #cell-actions="{ row }">
              <div class="flex items-center justify-end gap-1 whitespace-nowrap">
                <template v-if="kind === 'proxies'">
                  <button :disabled="testingProxyIds.has(row.id) || saving"
                    class="flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-emerald-50 hover:text-emerald-600 disabled:cursor-not-allowed disabled:opacity-50 dark:hover:bg-emerald-900/20 dark:hover:text-emerald-400"
                    @click="testProxy(row as PoolProxy)">
                    <Icon :name="testingProxyIds.has(row.id) ? 'refresh' : 'checkCircle'" size="sm"
                      :class="testingProxyIds.has(row.id) ? 'animate-spin' : ''" />
                    <span class="text-xs">{{ t('admin.proxies.testConnection') }}</span>
                  </button>
                  <button :disabled="qualityCheckingProxyIds.has(row.id) || saving"
                    class="flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-blue-50 hover:text-blue-600 disabled:cursor-not-allowed disabled:opacity-50 dark:hover:bg-blue-900/20 dark:hover:text-blue-400"
                    @click="checkProxyQuality(row as PoolProxy)">
                    <Icon v-if="!qualityCheckingProxyIds.has(row.id)" name="shield" size="sm" />
                    <Icon v-else name="refresh" size="sm" class="animate-spin" />
                    <span class="text-xs">{{ t('admin.proxies.qualityCheck') }}</span>
                  </button>
                  <button :disabled="saving" class="flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-gray-100 hover:text-primary-600 dark:hover:bg-dark-700 dark:hover:text-primary-400"
                    @click="openEditor(row)">
                    <Icon name="edit" size="sm" />
                    <span class="text-xs">{{ t('common.edit') }}</span>
                  </button>
                  <button :disabled="saving" class="flex flex-col items-center gap-0.5 rounded-lg p-1.5 text-gray-500 transition-colors hover:bg-red-50 hover:text-red-600 dark:hover:bg-red-900/20 dark:hover:text-red-400"
                    @click="handleProxyDelete(row as PoolProxy)">
                    <Icon name="trash" size="sm" />
                    <span class="text-xs">{{ t('common.delete') }}</span>
                  </button>
                </template>
                <template v-else>
                  <button v-if="'status' in row" class="btn btn-ghost btn-sm" :disabled="saving" @click="toggle(row)">
                    {{ t(row.status === 'active' ? 'privatePool.disable' : 'privatePool.enable') }}
                  </button>
                  <button class="btn btn-ghost btn-sm" :disabled="saving" @click="openEditor(row)">
                    {{ t('common.edit') }}
                  </button>
                  <button class="btn btn-ghost btn-sm text-red-600" :disabled="saving" @click="removeTarget = row">
                    {{ t('common.delete') }}
                  </button>
                </template>
              </div>
            </template>
            <template #empty>
              <p class="py-10 text-center text-gray-500">
                {{ loading ? t('common.loading') : failed ? t('privatePool.loadError') : t('common.noData') }}
              </p>
            </template>
          </DataTable>
          </div>
        </template>

        <template #pagination>
          <Pagination v-if="filteredRows.length > 0" v-model:page="page" :total="filteredRows.length"
            :page-size="pageSize" :show-page-size-selector="false" />
        </template>
      </TablePageLayout>

      <PoolEditor v-if="dialog === 'edit' && summary" :kind="kind" :row="editing" :platforms="summary.platforms"
        :groups="groups" :proxies="proxies" :proxy-groups="proxyGroups"
        @close="dialog = null" @saved="saved" @denied="deny" />
      <CreateAccountModal v-if="dialog === 'create-account' && summary"
        :show="true" :groups="accountFormGroups" :proxies="accountFormProxies"
        :create-account="createPrivateAccount" :test-proxy="api.testProxy"
        @close="dialog = null" @created="saved" />
      <PoolImportDialog v-if="dialog === 'import' && (kind === 'accounts' || kind === 'proxies')"
        :kind="kind" :groups="groups" :proxies="proxies" :proxy-groups="proxyGroups"
        @close="dialog = null" @imported="reload++" @denied="deny" />
      <ConfirmDialog v-if="removeTarget" show danger :title="t('common.delete')"
        :message="t('privatePool.remove', { name: removeTarget.name })" :confirm-text="t('common.delete')"
        @confirm="remove" @cancel="removeTarget = undefined" />
      <ConfirmDialog v-if="showBatchDeleteDialog" show danger :title="t('admin.proxies.batchDelete')"
        :message="t('admin.proxies.batchDeleteConfirm', { count: selectedIds.length })"
        :confirm-text="t('common.delete')" @confirm="batchDeleteProxies" @cancel="showBatchDeleteDialog = false" />
      <BaseDialog :show="showBatchGroupDialog" :title="t('admin.proxies.batchMoveTitle')" width="narrow"
        @close="closeBatchGroupDialog">
        <div class="space-y-4">
          <p class="text-sm text-gray-600 dark:text-gray-300">
            {{ t('admin.proxies.batchMoveDescription', { count: selectedIds.length }) }}
          </p>
          <div>
            <label class="input-label">{{ t('admin.proxies.proxyGroup') }}</label>
            <Select v-model="batchGroupTargetId" :options="proxyGroupAssignmentOptions" />
          </div>
        </div>
        <template #footer>
          <div class="flex justify-end gap-3">
            <button type="button" class="btn btn-secondary" :disabled="batchGrouping" @click="closeBatchGroupDialog">
              {{ t('common.cancel') }}
            </button>
            <button type="button" class="btn btn-primary" :disabled="batchGrouping" @click="batchMoveProxies">
              {{ batchGrouping ? t('admin.proxies.moving') : t('admin.proxies.move') }}
            </button>
          </div>
        </template>
      </BaseDialog>
      <BaseDialog :show="showQualityReportDialog" :title="t('admin.proxies.qualityReportTitle')" width="normal"
        @close="closeQualityReportDialog">
        <div v-if="qualityReport" class="space-y-4">
          <div class="rounded-lg border border-gray-200 bg-gray-50 p-4 dark:border-dark-600 dark:bg-dark-700">
            <div class="flex items-center justify-between gap-4">
              <div>
                <div class="text-sm text-gray-500 dark:text-gray-400">{{ qualityReportProxy?.name || '-' }}</div>
                <div class="mt-1 text-sm text-gray-700 dark:text-gray-200">{{ qualityReport.summary }}</div>
              </div>
              <div class="text-right">
                <div class="text-2xl font-semibold text-gray-900 dark:text-white">{{ qualityReport.score }}</div>
                <div class="text-xs text-gray-500 dark:text-gray-400">
                  {{ t('admin.proxies.qualityGrade', { grade: qualityReport.grade }) }}
                </div>
              </div>
            </div>
            <div class="mt-3 grid grid-cols-2 gap-2 text-xs text-gray-600 dark:text-gray-300">
              <div>{{ t('admin.proxies.qualityExitIP') }}: {{ qualityReport.exit_ip || '-' }}</div>
              <div>{{ t('admin.proxies.qualityCountry') }}: {{ qualityReport.country || '-' }}</div>
              <div>{{ t('admin.proxies.qualityBaseLatency') }}:
                {{ typeof qualityReport.base_latency_ms === 'number' ? `${qualityReport.base_latency_ms}ms` : '-' }}
              </div>
              <div>{{ t('admin.proxies.qualityCheckedAt') }}:
                {{ new Date(qualityReport.checked_at * 1000).toLocaleString() }}
              </div>
            </div>
          </div>
          <div class="max-h-80 overflow-auto rounded-lg border border-gray-200 dark:border-dark-600">
            <table class="min-w-full divide-y divide-gray-200 text-sm dark:divide-dark-700">
              <thead class="bg-gray-50 text-xs uppercase text-gray-500 dark:bg-dark-800 dark:text-dark-400">
                <tr>
                  <th class="whitespace-nowrap px-3 py-2 text-left">{{ t('admin.proxies.qualityTableTarget') }}</th>
                  <th class="whitespace-nowrap px-3 py-2 text-left">{{ t('admin.proxies.qualityTableStatus') }}</th>
                  <th class="whitespace-nowrap px-3 py-2 text-left">HTTP</th>
                  <th class="whitespace-nowrap px-3 py-2 text-left">{{ t('admin.proxies.qualityTableLatency') }}</th>
                  <th class="px-3 py-2 text-left">{{ t('admin.proxies.qualityTableMessage') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-gray-200 bg-white dark:divide-dark-700 dark:bg-dark-900">
                <tr v-for="item in qualityReport.items" :key="item.target">
                  <td class="whitespace-nowrap px-3 py-2 text-gray-900 dark:text-white">
                    {{ qualityTargetLabel(item.target) }}
                  </td>
                  <td class="whitespace-nowrap px-3 py-2">
                    <span class="badge whitespace-nowrap" :class="qualityStatusClass(item.status)">
                      {{ qualityStatusLabel(item.status) }}
                    </span>
                  </td>
                  <td class="whitespace-nowrap px-3 py-2 text-gray-600 dark:text-gray-300">
                    {{ item.http_status ?? '-' }}
                  </td>
                  <td class="whitespace-nowrap px-3 py-2 text-gray-600 dark:text-gray-300">
                    {{ typeof item.latency_ms === 'number' ? `${item.latency_ms}ms` : '-' }}
                  </td>
                  <td class="px-3 py-2 text-gray-600 dark:text-gray-300">{{ item.message || '-' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
        <template #footer>
          <div class="flex justify-end">
            <button class="btn btn-secondary" @click="closeQualityReportDialog">{{ t('common.close') }}</button>
          </div>
        </template>
      </BaseDialog>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { privatePoolAPI as api } from '@/api/privatePool'
import BaseDialog from '@/components/common/BaseDialog.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import DataTable from '@/components/common/DataTable.vue'
import Icon from '@/components/icons/Icon.vue'
import Pagination from '@/components/common/Pagination.vue'
import Select from '@/components/common/Select.vue'
import type { Column } from '@/components/common/types'
import AppLayout from '@/components/layout/AppLayout.vue'
import TablePageLayout from '@/components/layout/TablePageLayout.vue'
import PoolEditor from '@/components/user/private-pool/PoolEditor.vue'
import PoolImportDialog from '@/components/user/private-pool/PoolImportDialog.vue'
import CreateAccountModal from '@/components/account/CreateAccountModal.vue'
import AccountUsageCell from '@/components/account/AccountUsageCell.vue'
import AccountTodayStatsCell from '@/components/account/AccountTodayStatsCell.vue'
import AccountGroupsCell from '@/components/account/AccountGroupsCell.vue'
import AccountCapacityCell from '@/components/account/AccountCapacityCell.vue'
import AccountStatusIndicator from '@/components/account/AccountStatusIndicator.vue'
import AccountPriorityCell from '@/components/account/AccountPriorityCell.vue'
import PlatformTypeBadge from '@/components/common/PlatformTypeBadge.vue'
import HelpTooltip from '@/components/common/HelpTooltip.vue'
import { useSwipeSelect } from '@/composables/useSwipeSelect'
import { useTableSelection } from '@/composables/useTableSelection'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { extractApiErrorMessage } from '@/utils/apiError'
import { poolTabs, type PoolResource, type PoolRow, type PoolSummary, type PoolGroup,
  type PoolAccount, type PoolProxy, type PoolProxyGroup } from '@/types/privatePool'
import type {
  Account, AccountPlatform, AccountType, AccountUsageInfo, CreateAccountRequest, AdminGroup, Proxy, ProxyQualityCheckResult, WindowStats
} from '@/types'

const { t } = useI18n()
const auth = useAuthStore()
const app = useAppStore()
const owner = computed(() => auth.user?.private_pool_enabled === true ? auth.user.id : null)
const kind = ref<PoolResource>('groups')
const activeTab = computed(() => kind.value === 'proxy-groups' ? 'proxies' : kind.value)
const summary = ref<PoolSummary>()
const groups = ref<PoolGroup[]>([])
const proxies = ref<PoolProxy[]>([])
const proxyGroups = ref<PoolProxyGroup[]>([])
const rows = ref<PoolRow[]>([])
const selectionTable = ref<HTMLElement | null>(null)
const page = ref(1)
const pageSize = 20
const reload = ref(0)
const loading = ref(false)
const saving = ref(false)
const failed = ref(false)
const denied = ref(false)
const ready = computed(() => !!summary.value && !loading.value && !failed.value && !saving.value)
const dialog = ref<'edit' | 'create-account' | 'import' | null>(null)
const editing = ref<PoolRow>()
const removeTarget = ref<PoolRow>()
const searchQuery = ref('')
const filters = ref({ platform: '', status: '', protocol: '', proxyGroup: '' })
type PrivateProxyTestResult = Awaited<ReturnType<typeof api.testProxy>>
const proxyTestResults = ref<Record<number, PrivateProxyTestResult>>({})
const proxyQualityResults = ref<Record<number, ProxyQualityCheckResult>>({})
const todayStatsByAccountId = ref<Record<string, WindowStats>>({})
const accountRuntimeByAccountId = ref<Record<string, {
  current_concurrency: number
  current_window_cost?: number
  active_sessions?: number
  current_rpm?: number
}>>({})
const todayStatsLoading = ref(false)
const todayStatsError = ref<string | null>(null)
const usageRefreshToken = ref(0)
const togglingSchedulable = ref<number | null>(null)
const testingProxyIds = ref<Set<number>>(new Set())
const qualityCheckingProxyIds = ref<Set<number>>(new Set())
const batchTesting = ref(false)
const batchQualityChecking = ref(false)
const batchGrouping = ref(false)
const batchDeleting = ref(false)
const batchGroupTargetId = ref<number | null>(null)
const showBatchGroupDialog = ref(false)
const showBatchDeleteDialog = ref(false)
const showQualityReportDialog = ref(false)
const qualityReportProxy = ref<PoolProxy>()
const qualityReport = ref<ProxyQualityCheckResult>()

const platformOptions = computed(() => [
  { value: '', label: t('admin.groups.allPlatforms') },
  ...(summary.value?.platforms ?? []).map(platform => ({
    value: platform, label: t(`admin.groups.platforms.${platform}`, platform)
  }))
])
const statusOptions = computed(() => [
  { value: '', label: t('admin.groups.allStatus') },
  ...['active', 'disabled', 'expired', 'error'].map(status => ({
    value: status,
      label: t(`privatePool.status.${status}`)
  }))
])
const protocolOptions = computed(() => [
  { value: '', label: t('admin.proxies.allProtocols') },
  { value: 'http', label: 'HTTP' },
  { value: 'https', label: 'HTTPS' },
  { value: 'socks5', label: 'SOCKS5' },
  { value: 'socks5h', label: 'SOCKS5H' }
])
const proxyGroupOptions = computed(() => [
  { value: '', label: t('admin.proxies.allProxyGroups') },
  { value: 'ungrouped', label: t('admin.proxies.ungrouped') },
  ...proxyGroups.value.map(group => ({ value: String(group.id), label: group.name }))
])
const proxyGroupAssignmentOptions = computed(() => [
  { value: null, label: t('admin.proxies.ungrouped') },
  ...proxyGroups.value.map(group => ({ value: group.id, label: group.name }))
])
const columns = computed<Column[]>(() => {
  const name = { key: 'name', label: t('common.name'), sortable: false }
  const status = { key: 'status', label: t('common.status'), sortable: false }
  const actions = { key: 'actions', label: t('common.actions'), sortable: false }
  if (kind.value === 'groups') return [
    name, { key: 'platform', label: t('admin.groups.columns.platform'), sortable: false },
    status, { key: 'count', label: t('privatePool.accounts'), sortable: false }, actions
  ]
  if (kind.value === 'accounts') return [
    { key: 'name', label: t('common.name'), sortable: true },
    { key: 'owner_user', label: t('admin.accounts.columns.owner'), sortable: false },
    { key: 'id', label: t('admin.accounts.columns.id'), sortable: true },
    { key: 'platform_type', label: t('admin.accounts.columns.platformType'), sortable: false },
    { key: 'capacity', label: t('admin.accounts.columns.capacity'), sortable: false },
    { key: 'status', label: t('admin.accounts.columns.status'), sortable: true },
    { key: 'schedulable', label: t('admin.accounts.columns.schedulable'), sortable: true },
    { key: 'today_stats', label: t('admin.accounts.columns.todayStats'), sortable: false },
    { key: 'groups', label: t('admin.accounts.columns.groups'), sortable: false },
    { key: 'usage', label: t('admin.accounts.columns.usageWindows'), sortable: false },
    { key: 'proxy', label: t('admin.accounts.columns.proxy'), sortable: false },
    { key: 'priority', label: t('admin.accounts.columns.priority'), sortable: true },
    { key: 'last_used_at', label: t('admin.accounts.columns.lastUsed'), sortable: true },
    actions
  ]
  if (kind.value === 'proxies') return [
    name, { key: 'proxy_group', label: t('admin.proxies.columns.group'), sortable: false },
    { key: 'protocol_address', label: t('admin.proxies.columns.address'), sortable: false },
    { key: 'auth', label: t('admin.proxies.columns.auth'), sortable: false },
    { key: 'latency', label: t('admin.proxies.columns.latency'), sortable: false },
    { key: 'count', label: t('privatePool.accounts'), sortable: false },
    { key: 'expires_at', label: t('admin.proxies.columns.expiry'), sortable: false },
    { key: 'created_at', label: t('admin.proxies.columns.createdAt'), sortable: false },
    status, actions
  ]
  return [name, { key: 'count', label: t('privatePool.proxies'), sortable: false }, actions]
})
const filteredRows = computed(() => {
  const query = searchQuery.value.trim().toLocaleLowerCase()
  return rows.value.filter(row => {
    const searchFields = [row.name]
    if ('platform' in row) searchFields.push(row.platform)
    if ('host' in row) {
      searchFields.push(`${row.protocol} ${row.host} ${row.port} ${row.username ?? ''}`)
    }
    if (query && !searchFields.some(value => value.toLocaleLowerCase().includes(query))) return false
    if ('platform' in row && filters.value.platform && row.platform !== filters.value.platform) return false
    if ('status' in row && filters.value.status && row.status !== filters.value.status) return false
    if (kind.value === 'proxies') {
      const proxy = row as PoolProxy
      if (filters.value.protocol && proxy.protocol !== filters.value.protocol) return false
      if (filters.value.proxyGroup === 'ungrouped' && proxy.proxy_group_id != null) return false
      if (filters.value.proxyGroup && filters.value.proxyGroup !== 'ungrouped'
        && proxy.proxy_group_id !== Number(filters.value.proxyGroup)) return false
    }
    return true
  })
})
const pageRows = computed(() => filteredRows.value.slice((page.value - 1) * pageSize, page.value * pageSize))
const selectableRows = computed(() =>
  kind.value === 'accounts' || kind.value === 'proxies' ? pageRows.value : []
)
const {
  selectedIds,
  isSelected,
  select: selectRow,
  deselect,
  clear: clearSelectedRows,
  selectVisible: selectCurrentPage,
  setSelectedIds
} = useTableSelection<PoolRow>({
  rows: selectableRows,
  getId: row => row.id
})
useSwipeSelect(selectionTable, { isSelected, select: selectRow, deselect })

watch([searchQuery, filters], () => { page.value = 1 }, { deep: true })
watch(filteredRows, filtered => {
  const lastPage = Math.max(1, Math.ceil(filtered.length / pageSize))
  if (page.value > lastPage) page.value = lastPage
})

function lookup(items: PoolRow[], id: number) {
  return items.find(item => item.id === id)?.name ?? `#${id}`
}

function accountForDisplay(row: PoolAccount): Account {
  const runtime = accountRuntimeByAccountId.value[String(row.id)]
  return {
    ...row,
    ...runtime,
    status: row.status === 'active' ? 'active' : row.status === 'error' ? 'error' : 'inactive',
    error_message: row.error_message ?? null,
    current_concurrency: runtime?.current_concurrency ?? 0,
    rate_limit_reset_at: row.rate_limit_reset_at ?? null,
    overload_until: row.overload_until ?? null,
    temp_unschedulable_until: row.temp_unschedulable_until ?? null,
    temp_unschedulable_reason: row.temp_unschedulable_reason ?? null
  } as unknown as Account
}

function accountGroupsForRow(row: PoolAccount): AdminGroup[] {
  return row.group_ids.flatMap((id) => {
    const group = groups.value.find(item => item.id === id)
    if (!group) return []
    return [{
      id: group.id,
      name: group.name,
      platform: group.platform,
      rate_multiplier: group.rate_multiplier ?? 1,
      subscription_type: group.subscription_type ?? 'standard'
    } as unknown as AdminGroup]
  })
}

function accountString(value: unknown): string | undefined {
  return typeof value === 'string' && value.trim() ? value : undefined
}

function accountDisplayEmail(row: PoolAccount): string | undefined {
  return accountString(row.extra?.email_address)
    ?? accountString(row.extra?.email)
    ?? accountString(row.credentials?.email)
    ?? accountString(row.parent_email)
}

function accountPlanType(row: PoolAccount): string | undefined {
  const grokBilling = row.extra?.grok_billing_snapshot as Record<string, unknown> | undefined
  const grokUsage = row.extra?.grok_usage_snapshot as Record<string, unknown> | undefined
  return accountString(row.credentials?.subscription_tier)
    || accountString(grokBilling?.plan)
    || accountString(grokUsage?.subscription_tier)
    || accountString(row.extra?.subscription_tier)
    || accountString(row.credentials?.plan_type)
}

function antigravityTier(row: PoolAccount): { label: string; className: string } | null {
  if (row.platform !== 'antigravity') return null
  const loadCodeAssist = row.extra?.load_code_assist as Record<string, unknown> | undefined
  const tier = loadCodeAssist?.paidTier as Record<string, unknown> | undefined
    || loadCodeAssist?.currentTier as Record<string, unknown> | undefined
  const tierID = accountString(tier?.id)
  if (tierID === 'free-tier') return { label: t('admin.accounts.tier.free'), className: 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300' }
  if (tierID === 'g1-pro-tier') return { label: t('admin.accounts.tier.pro'), className: 'bg-blue-100 text-blue-600 dark:bg-blue-900/40 dark:text-blue-300' }
  if (tierID === 'g1-ultra-tier') return { label: t('admin.accounts.tier.ultra'), className: 'bg-purple-100 text-purple-600 dark:bg-purple-900/40 dark:text-purple-300' }
  return null
}

function openAICompactMeta(row: PoolAccount): { label: string; className: string; dotClass: string } | null {
  if (row.platform !== 'openai' || !['oauth', 'apikey'].includes(row.type)) return null
  const mode = accountString(row.extra?.openai_compact_mode) || 'auto'
  const supported = row.extra?.openai_compact_supported
  if (mode === 'force_on' || (mode === 'auto' && supported === true)) {
    return {
      label: t('admin.accounts.openai.compactSupported'),
      className: 'text-emerald-600 dark:text-emerald-300',
      dotClass: 'bg-emerald-500 shadow-[0_0_0_2px_rgba(16,185,129,0.14)]'
    }
  }
  if (mode === 'force_off' || (mode === 'auto' && supported === false)) {
    return {
      label: t('admin.accounts.openai.compactUnsupported'),
      className: 'text-rose-600 dark:text-rose-300',
      dotClass: 'bg-rose-500 shadow-[0_0_0_2px_rgba(244,63,94,0.14)]'
    }
  }
  return {
    label: t('admin.accounts.openai.compactAuto'),
    className: 'text-slate-500 dark:text-slate-400',
    dotClass: 'bg-slate-300 dark:bg-slate-500'
  }
}

async function updatePrivateAccountPriority(id: number, updates: { priority: number }): Promise<Account> {
  await api.update('accounts', id, updates)
  const row = rows.value.find((item): item is PoolAccount => item.id === id && 'group_ids' in item)
  if (!row) throw new Error('Account is no longer in the private pool list')
  return { ...accountForDisplay(row), ...updates }
}

function handlePrivateAccountUpdated(account: Account) {
  rows.value = rows.value.map(row => {
    if (row.id !== account.id || !('group_ids' in row)) return row
    return { ...row, priority: account.priority }
  })
}

async function toggleAccountSchedulable(account: PoolAccount) {
  if (togglingSchedulable.value !== null) return
  togglingSchedulable.value = account.id
  try {
    const result = await api.setAccountSchedulable(account.id, !account.schedulable)
    rows.value = rows.value.map(row => {
      if (row.id !== account.id || !('group_ids' in row)) return row
      return { ...row, schedulable: result.schedulable }
    })
  } catch (error) {
    app.showError(extractApiErrorMessage(error, t('common.error')))
  } finally {
    togglingSchedulable.value = null
  }
}

function showPrivateTempUnsched(account: Account) {
  const reason = account.temp_unschedulable_reason?.trim()
  app.showInfo(reason || t('admin.accounts.status.tempUnschedulable'))
}

function formatTimestamp(value?: string | null) {
  if (!value) return '—'
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? '—' : date.toLocaleString()
}

function accountForUsage(row: PoolRow): Account {
  return row as unknown as Account
}

function fetchAccountUsage(accountID: number, source?: 'passive' | 'active', force?: boolean): Promise<AccountUsageInfo> {
  return api.getAccountUsage(accountID, source, force)
}

async function loadTodayStats(accountIDs: number[], signal: AbortSignal) {
  todayStatsByAccountId.value = {}
  todayStatsError.value = null
  if (!accountIDs.length) {
    todayStatsLoading.value = false
    return
  }

  todayStatsLoading.value = true
  const stats: Record<string, WindowStats> = {}
  try {
    for (let offset = 0; offset < accountIDs.length; offset += 100) {
      const result = await api.getAccountTodayStats(accountIDs.slice(offset, offset + 100))
      if (signal.aborted) return
      Object.assign(stats, result.stats)
    }
    for (const accountID of accountIDs) {
      stats[String(accountID)] ??= {
        requests: 0,
        tokens: 0,
        cost: 0,
        standard_cost: 0,
        user_cost: 0
      }
    }
    todayStatsByAccountId.value = stats
  } catch {
    if (!signal.aborted) todayStatsError.value = t('common.error')
  } finally {
    if (!signal.aborted) todayStatsLoading.value = false
  }
}

async function loadCurrentConcurrency(accountIDs: number[], signal: AbortSignal) {
  accountRuntimeByAccountId.value = {}
  const current: typeof accountRuntimeByAccountId.value = {}
  try {
    for (let offset = 0; offset < accountIDs.length; offset += 100) {
      const result = await api.getAccountCapacity(accountIDs.slice(offset, offset + 100), signal)
      if (signal.aborted) return
      Object.assign(current, result.accounts)
    }
    if (!signal.aborted) accountRuntimeByAccountId.value = current
  } catch {
    if (!signal.aborted) accountRuntimeByAccountId.value = {}
  }
}

function refreshAccounts() {
  usageRefreshToken.value++
  reload.value++
}

function selectResource(resource: PoolResource) {
  kind.value = resource
  clearSelectedRows()
  page.value = 1
  searchQuery.value = ''
  filters.value = { platform: '', status: '', protocol: '', proxyGroup: '' }
}

function selectAllFiltered() {
  setSelectedIds(filteredRows.value.map(row => row.id))
}

function handleSelectionChange(keys: Array<string | number>) {
  setSelectedIds(keys.map(Number).filter(Number.isSafeInteger))
}

function selectedProxyIDs() {
  const availableProxyIDs = new Set(
    (kind.value === 'proxies' ? rows.value : proxies.value)
      .filter((row): row is PoolProxy => 'host' in row)
      .map(proxy => proxy.id)
  )
  return Array.from(new Set(selectedIds.value)).filter(id => availableProxyIDs.has(id))
}

function selectedProxyTargets() {
  const selected = selectedProxyIDs()
  if (selected.length) return selected
  return filteredRows.value
    .filter((row): row is PoolProxy => 'host' in row)
    .map(proxy => proxy.id)
}

async function forEachConcurrent<T>(items: T[], concurrency: number, action: (item: T) => Promise<void>) {
  let index = 0
  await Promise.all(Array.from({ length: Math.min(concurrency, items.length) }, async () => {
    while (index < items.length) {
      const current = items[index++]
      await action(current)
    }
  }))
}

function updateBusyIDs(source: typeof testingProxyIds, id: number, busy: boolean) {
  const next = new Set(source.value)
  if (busy) next.add(id)
  else next.delete(id)
  source.value = next
}

async function runProxyTest(id: number, notify: boolean) {
  updateBusyIDs(testingProxyIds, id, true)
  try {
    const result = await api.testProxy(id)
    proxyTestResults.value = { ...proxyTestResults.value, [id]: result }
    const proxy = proxies.value.find(item => item.id === id)
    if (proxy) {
      proxy.latency_status = result.success ? 'success' : 'failed'
      proxy.latency_ms = result.latency_ms ?? null
      proxy.latency_message = result.message
      proxy.ip_address = result.ip_address
      proxy.country = result.country
      proxy.country_code = result.country_code
    }
    if (notify) {
      if (result.success) {
        app.showSuccess(result.latency_ms
          ? t('admin.proxies.proxyWorkingWithLatency', { latency: result.latency_ms })
          : t('admin.proxies.proxyWorking'))
      } else {
        app.showError(result.message || t('admin.proxies.proxyTestFailed'))
      }
    }
    return result
  } catch (error) {
    const message = (error as { response?: { data?: { detail?: string } } }).response?.data?.detail
      || t('admin.proxies.failedToTest')
    proxyTestResults.value = { ...proxyTestResults.value, [id]: { success: false, message } }
    const proxy = proxies.value.find(item => item.id === id)
    if (proxy) {
      proxy.latency_status = 'failed'
      proxy.latency_ms = null
      proxy.latency_message = message
    }
    if (notify) app.showError(message)
    return null
  } finally {
    updateBusyIDs(testingProxyIds, id, false)
  }
}

function testProxy(proxy: PoolProxy) {
  void runProxyTest(proxy.id, true)
}

function handleProxyDelete(proxy: PoolProxy) {
  if (proxy.account_count > 0) {
    app.showError(t('admin.proxies.deleteBlockedInUse'))
    return
  }
  removeTarget.value = proxy
}

async function runBatchTests() {
  if (batchTesting.value) return
  const ids = selectedProxyTargets()
  if (ids.length > 100) {
    app.showError(t('admin.proxies.batchTestLimitExceeded', { count: 100 }))
    return
  }
  if (!ids.length) {
    app.showInfo(t('admin.proxies.batchTestEmpty'))
    return
  }
  batchTesting.value = true
  try {
    await forEachConcurrent(ids, 5, async id => { await runProxyTest(id, false) })
    app.showSuccess(t('admin.proxies.batchTestDone', { count: ids.length }))
  } catch {
    app.showError(t('admin.proxies.batchTestFailed'))
  } finally {
    batchTesting.value = false
  }
}

function qualityStatusClass(status: string) {
  if (status === 'pass') return 'badge-success'
  if (status === 'warn') return 'badge-warning'
  return 'badge-danger'
}

function qualityStatusLabel(status: string) {
  if (status === 'pass') return t('admin.proxies.qualityStatusPass')
  if (status === 'warn') return t('admin.proxies.qualityStatusWarn')
  if (status === 'challenge') return t('admin.proxies.qualityStatusChallenge')
  return t('admin.proxies.qualityStatusFail')
}

function proxyTestDisplay(proxy: PoolProxy) {
  const latest = proxyTestResults.value[proxy.id]
  if (latest) return latest
  if (!proxy.latency_status) return null
  return {
    success: proxy.latency_status === 'success',
    latency_ms: proxy.latency_ms,
    message: proxy.latency_message
  }
}

function proxyQualityDisplay(proxy: PoolProxy) {
  const latest = proxyQualityResults.value[proxy.id]
  if (latest) {
    return {
      grade: latest.grade,
      score: latest.score,
      summary: latest.summary,
      status: overallQualityStatus(latest)
    }
  }
  if (proxy.quality_checked == null) return null
  return {
    grade: proxy.quality_grade || '-',
    score: proxy.quality_score ?? '-',
    summary: proxy.quality_summary || '',
    status: proxy.quality_status || 'failed'
  }
}

function overallQualityStatus(result: ProxyQualityCheckResult) {
  if (result.challenge_count > 0) return 'challenge'
  if (result.failed_count > 0) return 'failed'
  if (result.warn_count > 0) return 'warn'
  return 'healthy'
}

function qualityOverallStatusClass(status?: string) {
  if (status === 'healthy') return 'badge-success'
  if (status === 'warn') return 'badge-warning'
  return 'badge-danger'
}

function qualityOverallStatusLabel(status?: string) {
  if (status === 'healthy') return t('admin.proxies.qualityStatusHealthy')
  if (status === 'warn') return t('admin.proxies.qualityStatusWarn')
  if (status === 'challenge') return t('admin.proxies.qualityStatusChallenge')
  return t('admin.proxies.qualityStatusFail')
}

function qualityTargetLabel(target: string) {
  switch (target) {
    case 'base_connectivity': return t('admin.proxies.qualityTargetBase')
    case 'openai': return 'OpenAI'
    case 'anthropic': return 'Anthropic'
    case 'gemini': return 'Gemini'
    case 'grok': return 'Grok'
    case 'kimi': return 'Kimi'
    case 'zhipu': return 'Zhipu GLM'
    case 'deepseek': return 'DeepSeek'
    case 'minimax': return 'MiniMax'
    default: return target
  }
}

async function runOneQualityCheck(proxy: PoolProxy, showReport: boolean) {
  updateBusyIDs(qualityCheckingProxyIds, proxy.id, true)
  try {
    const result = await api.checkProxyQuality(proxy.id)
    proxyQualityResults.value = { ...proxyQualityResults.value, [proxy.id]: result }
    const baseStep = result.items.find(item => item.target === 'base_connectivity')
    proxy.latency_status = baseStep?.status === 'pass' ? 'success' : 'failed'
    proxy.latency_ms = result.base_latency_ms || null
    proxy.latency_message = result.summary
    proxy.ip_address = result.exit_ip
    proxy.country = result.country
    proxy.country_code = result.country_code
    proxy.quality_status = overallQualityStatus(result)
    proxy.quality_score = result.score
    proxy.quality_grade = result.grade
    proxy.quality_summary = result.summary
    proxy.quality_checked = result.checked_at
    proxy.latency_checked_at = new Date(result.checked_at * 1000).toISOString()
    if (showReport) {
      qualityReportProxy.value = proxy
      qualityReport.value = result
      showQualityReportDialog.value = true
      app.showSuccess(t('admin.proxies.qualityCheckDone', { score: result.score, grade: result.grade }))
    }
    return result
  } finally {
    updateBusyIDs(qualityCheckingProxyIds, proxy.id, false)
  }
}

function checkProxyQuality(proxy: PoolProxy) {
  void runOneQualityCheck(proxy, true).catch(error => {
    const message = (error as { response?: { data?: { detail?: string } } }).response?.data?.detail
      || t('admin.proxies.qualityCheckFailed')
    app.showError(message)
  })
}

async function runBatchQualityChecks() {
  if (batchQualityChecking.value) return
  const ids = selectedProxyTargets()
  if (!ids.length) {
    app.showInfo(t('admin.proxies.batchQualityEmpty'))
    return
  }
  const counts = { healthy: 0, warn: 0, challenge: 0, failed: 0 }
  batchQualityChecking.value = true
  try {
    await forEachConcurrent(ids, 3, async id => {
      const proxy = proxies.value.find(item => item.id === id)
      if (!proxy) return
      try {
        const result = await runOneQualityCheck(proxy, false)
        if (result.challenge_count > 0) counts.challenge++
        else if (result.failed_count > 0) counts.failed++
        else if (result.warn_count > 0) counts.warn++
        else counts.healthy++
      } catch {
        counts.failed++
      }
    })
    app.showSuccess(t('admin.proxies.batchQualityDone', {
      count: ids.length, ...counts
    }))
  } catch {
    app.showError(t('admin.proxies.batchQualityFailed'))
  } finally {
    batchQualityChecking.value = false
  }
}

function closeQualityReportDialog() {
  showQualityReportDialog.value = false
  qualityReportProxy.value = undefined
  qualityReport.value = undefined
}

function closeBatchGroupDialog() {
  if (batchGrouping.value) return
  showBatchGroupDialog.value = false
  batchGroupTargetId.value = null
}

async function batchMoveProxies() {
  if (batchGrouping.value) return
  const ids = selectedProxyIDs()
  if (!ids.length) {
    closeBatchGroupDialog()
    return
  }
  if (ids.length > 5000) {
    app.showError(t('admin.proxies.batchMoveLimit'))
    return
  }
  batchGrouping.value = true
  try {
    const result = await api.batchGroupProxies(ids, batchGroupTargetId.value)
    app.showSuccess(t('admin.proxies.batchMoveDone', { count: result.updated }))
    clearSelectedRows()
    showBatchGroupDialog.value = false
    batchGroupTargetId.value = null
    reload.value++
  } catch (error) {
    const status = (error as { status?: number }).status
    if (status === 403) deny()
    else app.showError(t('admin.proxies.batchMoveFailed'))
  } finally {
    batchGrouping.value = false
  }
}

async function batchDeleteProxies() {
  const ids = selectedProxyIDs()
  if (!ids.length || batchDeleting.value) {
    showBatchDeleteDialog.value = false
    return
  }
  if (ids.length > 5000) {
    app.showError(t('admin.proxies.batchMoveLimit'))
    showBatchDeleteDialog.value = false
    return
  }
  batchDeleting.value = true
  try {
    const result = await api.batchDeleteProxies(ids)
    const deleted = result.deleted_ids.length
    const skipped = result.skipped.length
    if (deleted) app.showSuccess(t('admin.proxies.batchDeleteDone', { deleted, skipped }))
    else if (skipped) app.showInfo(t('admin.proxies.batchDeleteSkipped', { skipped }))
    clearSelectedRows()
    showBatchDeleteDialog.value = false
    reload.value++
  } catch (error) {
    const status = (error as { status?: number }).status
    if (status === 403) deny()
    else app.showError(t('admin.proxies.batchDeleteFailed'))
  } finally {
    batchDeleting.value = false
  }
}

function clear() {
  dialog.value = null
  editing.value = removeTarget.value = summary.value = undefined
  rows.value = groups.value = proxies.value = proxyGroups.value = []
  clearSelectedRows()
  proxyTestResults.value = {}
  proxyQualityResults.value = {}
  todayStatsByAccountId.value = {}
  accountRuntimeByAccountId.value = {}
  todayStatsError.value = null
  todayStatsLoading.value = false
  showBatchGroupDialog.value = false
  showBatchDeleteDialog.value = false
  batchGroupTargetId.value = null
  closeQualityReportDialog()
}

function deny() {
  denied.value = true
  clear()
}

watch(owner, () => {
  clear()
  denied.value = false
  selectResource('groups')
})

watch([owner, kind, reload, denied], async ([user, resource], _, onCleanup) => {
  if (!user || denied.value) return
  const controller = new AbortController()
  const { signal } = controller
  onCleanup(() => controller.abort())
  loading.value = true
  failed.value = false
  try {
    const fetchAll = async (target: PoolResource) => {
      const items: PoolRow[] = []
      for (let currentPage = 1; ; currentPage++) {
        const result = await api.list(target, currentPage, 100, signal)
        items.push(...result.items)
        if (!result.items.length || currentPage >= result.pages) return items
      }
    }
    const [stats, result, groupList, proxyList, proxyGroupList] = await Promise.all([
      api.summary(signal),
      fetchAll(resource),
      resource === 'accounts' ? api.choices('groups', signal) : Promise.resolve([]),
      resource === 'accounts' ? api.choices('proxies', signal) : Promise.resolve([]),
      resource === 'proxies' ? api.choices('proxy-groups', signal) : Promise.resolve([])
    ])
    if (signal.aborted) return
    summary.value = stats
    rows.value = result as PoolRow[]
    groups.value = groupList
    proxies.value = proxyList
    proxyGroups.value = proxyGroupList
    if (resource === 'accounts') {
      const accountIDs = (result as PoolRow[]).map(row => row.id)
      await Promise.all([
        loadTodayStats(accountIDs, signal),
        loadCurrentConcurrency(accountIDs, signal)
      ])
    } else {
      todayStatsByAccountId.value = {}
      accountRuntimeByAccountId.value = {}
      todayStatsError.value = null
      todayStatsLoading.value = false
    }
  } catch (error) {
    if (signal.aborted) return
    if ((error as { status?: number }).status === 403) deny()
    else failed.value = true
  } finally {
    if (!signal.aborted) loading.value = false
  }
}, { immediate: true })

function openEditor(row?: PoolRow) {
  if (kind.value === 'accounts' && !row) {
    editing.value = undefined
    dialog.value = 'create-account'
    return
  }
  editing.value = row
  dialog.value = 'edit'
}

const accountFormGroups = computed(() => groups.value
  .filter(group => group.status === 'active')
  .map(group => ({
    ...group,
    description: null,
    rate_multiplier: 1,
    subscription_type: 'standard',
    is_exclusive: false
  })) as unknown as AdminGroup[])

const accountFormProxies = computed(() => proxies.value
  .filter(proxy => proxy.status === 'active')
  .map(proxy => ({
    ...proxy,
    username: proxy.username ?? null,
    status: 'active' as const,
    expires_at: null,
    fallback_mode: 'none' as const,
    expiry_warn_days: 0,
    proxy_group_name: proxy.proxy_group_name ?? null
  })) as unknown as Proxy[])

async function createPrivateAccount(payload: CreateAccountRequest) {
  const proxyID = payload.proxy_id
  const groupIDs = payload.group_ids
  if (!proxyID || !groupIDs?.length) {
    throw new Error(t('privatePool.saveError'))
  }
  const { confirm_mixed_channel_risk: _confirm, upstream_billing_probe_enabled: _probe,
    upstream_billing_group_sync_enabled: _groupSync, ...account } = payload
  const credentials = { ...account.credentials }
  const officialBaseURLs = new Set([
    'https://api.openai.com',
    'https://generativelanguage.googleapis.com',
    'https://api.x.ai/v1',
    'https://api.typesafe.ai',
    'https://apihub.agnes-ai.com/v1',
    'https://tokenrhythm.studio/v1',
    'https://tierflow.cn/v1',
    'https://api.senseaudio.cn/v1',
    'https://api.chatanywhere.tech/v1',
    'https://open.bigmodel.cn/api/paas/v4',
    'https://api.moonshot.cn/v1',
    'https://integrate.api.nvidia.com/v1',
    'https://api.deepseek.com',
    'https://api-inference.modelscope.cn/v1',
    'https://dashscope.aliyuncs.com/compatible-mode/v1',
    'https://api.minimaxi.com/v1',
    'https://ark.cn-beijing.volces.com/api/v3',
    'https://token.sensenova.cn/v1',
    'https://api.anthropic.com'
  ])
  if (typeof credentials.base_url === 'string' && officialBaseURLs.has(credentials.base_url)) {
    delete credentials.base_url
  }
  return api.create('accounts', {
    name: account.name,
    notes: account.notes,
    platform: account.platform,
    type: account.type,
    credentials,
    extra: account.extra,
    group_ids: groupIDs,
    proxy_id: proxyID,
    concurrency: account.concurrency,
    load_factor: account.load_factor,
    priority: account.priority,
    rate_multiplier: account.rate_multiplier,
    expires_at: account.expires_at,
    auto_pause_on_expired: account.auto_pause_on_expired
  })
}

function saved() {
  dialog.value = null
  app.showSuccess(t('common.saved'))
  reload.value++
}

async function mutate(action: () => Promise<void>) {
  if (saving.value || !owner.value) return
  saving.value = true
  try {
    await action()
    saved()
  } catch (error) {
    const status = (error as { status?: number }).status
    if (status === 403) deny()
    else app.showError(t(status === 409 ? 'privatePool.inUse' : 'privatePool.saveError'))
  } finally {
    saving.value = false
  }
}

function toggle(row: PoolRow) {
  if (!('status' in row)) return
  void mutate(() => api.update(kind.value, row.id, { status: row.status === 'active' ? 'disabled' : 'active' }))
}

function remove() {
  const target = removeTarget.value
  removeTarget.value = undefined
  if (target) void mutate(() => api.remove(kind.value, target.id))
}
</script>
