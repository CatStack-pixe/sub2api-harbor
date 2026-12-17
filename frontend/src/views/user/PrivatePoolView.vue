<template>
  <AppLayout>
    <div v-if="!owner || denied" role="alert" class="card card-body">{{ t('privatePool.denied') }}</div>
    <div v-else class="space-y-5">
      <div class="grid grid-cols-3 gap-2 sm:gap-4">
        <button
          v-for="tab in poolTabs" :key="tab" :aria-pressed="activeTab === tab"
          class="card p-3 text-left sm:p-5"
          :class="{ 'ring-2 ring-primary-500': activeTab === tab }"
          @click="select(tab)"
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
      <section class="card">
        <div class="card-header flex flex-wrap items-center justify-between gap-3">
          <h2 class="font-semibold">{{ t(`privatePool.${kind}`) }}</h2>
          <div class="flex flex-wrap gap-2">
            <button v-if="activeTab === 'proxies'" class="btn btn-secondary btn-sm"
              @click="select(kind === 'proxies' ? 'proxy-groups' : 'proxies')">
              {{ t(kind === 'proxies' ? 'privatePool.proxy-groups' : 'privatePool.proxies') }}
            </button>
            <button class="btn btn-ghost btn-sm" :disabled="loading" @click="reload++">{{ t('common.refresh') }}</button>
            <button v-if="kind === 'accounts' || kind === 'proxies'" class="btn btn-secondary btn-sm"
              :disabled="!ready" @click="dialog = 'import'">{{ t('common.import') }}</button>
            <button class="btn btn-primary btn-sm" :disabled="!ready" @click="openEditor()">
              {{ t(`privatePool.create.${kind}`) }}
            </button>
          </div>
        </div>
        <p v-if="loading" class="card-body text-center" role="status">{{ t('common.loading') }}</p>
        <p v-else-if="failed" class="card-body text-center" role="alert">{{ t('privatePool.loadError') }}</p>
        <p v-else-if="!rows.length" class="card-body text-center text-gray-500">{{ t('common.noData') }}</p>
        <div v-else class="overflow-x-auto">
          <table class="table">
            <thead>
              <tr>
                <th>{{ t('common.name') }}</th>
                <th>{{ t('privatePool.bindings') }}</th>
                <th v-if="kind !== 'proxy-groups'">{{ t('common.status') }}</th>
                <th class="text-right">{{ t('common.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in rows" :key="row.id">
                <td>
                  <div class="font-medium">{{ row.name }}</div>
                  <small v-if="'platform' in row">{{ row.platform }}</small>
                  <small v-if="'host' in row">{{ row.protocol }}://{{ row.host }}:{{ row.port }}</small>
                </td>
                <td>
                  <template v-if="'group_ids' in row">
                    <div>{{ row.group_ids.map(id => lookup(groups, id)).join(', ') }}</div>
                    <small>{{ t('privatePool.proxy') }} · {{ lookup(proxies, row.proxy_id) }}</small>
                  </template>
                  <template v-else-if="'account_count' in row">
                    <div v-if="'proxy_group_id' in row && row.proxy_group_id">{{ lookup(proxyGroups, row.proxy_group_id) }}</div>
                    {{ t('privatePool.accountCount', { count: row.account_count }) }}
                  </template>
                  <template v-else>{{ t('privatePool.proxyCount', { count: row.total_count }) }}</template>
                </td>
                <td v-if="'status' in row">
                  <span class="badge" :class="row.status === 'active' ? 'badge-success' : 'badge-gray'">
                    {{ t(`privatePool.status.${row.status}`) }}
                  </span>
                </td>
                <td>
                  <div class="flex justify-end gap-1 whitespace-nowrap">
                    <button v-if="'status' in row" class="btn btn-ghost btn-sm" :disabled="saving" @click="toggle(row)">
                      {{ t(row.status === 'active' ? 'privatePool.disable' : 'privatePool.enable') }}
                    </button>
                    <button class="btn btn-ghost btn-sm" :disabled="saving" @click="openEditor(row)">{{ t('common.edit') }}</button>
                    <button class="btn btn-ghost btn-sm text-red-600" :disabled="saving" @click="removeTarget = row">{{ t('common.delete') }}</button>
                  </div>
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <Pagination v-if="ready && total > pageSize" v-model:page="page" :total="total"
          :page-size="pageSize" :show-page-size-selector="false" />
      </section>
      <PoolEditor v-if="dialog === 'edit' && summary" :kind="kind" :row="editing" :platforms="summary.platforms"
        :groups="groups" :proxies="proxies" :proxy-groups="proxyGroups"
        @close="dialog = null" @saved="saved" @denied="deny" />
      <PoolImportDialog v-if="dialog === 'import' && (kind === 'accounts' || kind === 'proxies')"
        :kind="kind" :groups="groups" :proxies="proxies" :proxy-groups="proxyGroups"
        @close="dialog = null" @imported="reload++" @denied="deny" />
      <ConfirmDialog v-if="removeTarget" show danger :title="t('common.delete')"
        :message="t('privatePool.remove', { name: removeTarget.name })" :confirm-text="t('common.delete')"
        @confirm="remove" @cancel="removeTarget = undefined" />
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { privatePoolAPI as api } from '@/api/privatePool'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import PoolEditor from '@/components/user/private-pool/PoolEditor.vue'
import PoolImportDialog from '@/components/user/private-pool/PoolImportDialog.vue'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { poolTabs, type PoolResource, type PoolRow, type PoolSummary, type PoolGroup,
  type PoolProxy, type PoolProxyGroup } from '@/types/privatePool'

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
const total = ref(0)
const page = ref(1)
const pageSize = 20
const reload = ref(0)
const loading = ref(false)
const saving = ref(false)
const failed = ref(false)
const denied = ref(false)
const ready = computed(() => !!summary.value && !loading.value && !failed.value && !saving.value)
const dialog = ref<'edit' | 'import' | null>(null)
const editing = ref<PoolRow>()
const removeTarget = ref<PoolRow>()

function lookup(items: PoolRow[], id: number) {
  return items.find(item => item.id === id)?.name ?? `#${id}`
}

function select(resource: PoolResource) {
  kind.value = resource
  page.value = 1
}

function clear() {
  dialog.value = null
  editing.value = removeTarget.value = summary.value = undefined
  rows.value = groups.value = proxies.value = proxyGroups.value = []
}

function deny() {
  denied.value = true
  clear()
}

watch(owner, () => {
  clear()
  denied.value = false
  select('groups')
})

watch([owner, kind, page, reload, denied], async ([user, resource, currentPage], _, onCleanup) => {
  if (!user || denied.value) return
  const controller = new AbortController()
  const { signal } = controller
  onCleanup(() => controller.abort())
  loading.value = true
  failed.value = false
  try {
    const [stats, result, groupList, proxyList, proxyGroupList] = await Promise.all([
      api.summary(signal),
      api.list(resource, currentPage, pageSize, signal),
      resource === 'accounts' ? api.choices('groups', signal) : [],
      resource === 'accounts' ? api.choices('proxies', signal) : [],
      resource === 'proxies' ? api.choices('proxy-groups', signal) : []
    ])
    if (signal.aborted) return
    summary.value = stats
    groups.value = groupList
    proxies.value = proxyList
    proxyGroups.value = proxyGroupList
    rows.value = result.items
    total.value = result.total
    if (!result.items.length && currentPage > 1) page.value--
  } catch (error) {
    if (signal.aborted) return
    if ((error as { status?: number }).status === 403) deny()
    else failed.value = true
  } finally {
    if (!signal.aborted) loading.value = false
  }
}, { immediate: true })

function openEditor(row?: PoolRow) {
  editing.value = row
  dialog.value = 'edit'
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
