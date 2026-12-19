<template>
  <BaseDialog
    :show="true"
    :title="t(row ? 'privatePool.editTitle' : `privatePool.create.${kind}`)"
    width="wide"
    scrollable
    @close="emit('close')"
  >
    <form class="space-y-4" @submit.prevent="save">
      <label class="block"><span class="input-label">{{ t('common.name') }}</span>
        <input v-model.trim="form.name" class="input" required maxlength="120" autocomplete="off">
      </label>
      <template v-if="kind === 'groups'">
        <label class="block"><span class="input-label">{{ t('privatePool.platform') }}</span>
          <select v-model="form.platform" class="input" required>
            <option value="" disabled>{{ t('common.selectOption') }}</option>
            <option v-for="platform in platforms" :key="platform" :value="platform">{{ platform }}</option>
          </select>
        </label>
      </template>
      <template v-else-if="kind === 'accounts'">
        <label class="block"><span class="input-label">{{ t('privatePool.platform') }}</span>
          <select v-model="form.platform" class="input" required>
            <option value="" disabled>{{ t('common.selectOption') }}</option>
            <option v-for="platform in platforms" :key="platform" :value="platform">{{ platform }}</option>
          </select>
        </label>
        <label class="block"><span class="input-label">{{ t('privatePool.apiKey') }}</span>
          <input v-model="form.api_key" class="input" type="password" :required="!row" autocomplete="new-password">
        </label>
        <label v-if="form.platform === 'tokenrhythm'" class="block"><span class="input-label">{{ t('privatePool.cookie') }}</span>
          <input v-model="form.cookie" class="input" type="password" autocomplete="new-password">
        </label>
        <GroupSelector
          v-model="form.group_ids"
          :groups="selectorGroups"
          searchable
        />
        <p v-if="!selectorGroups.length" class="text-xs text-amber-600">{{ t('privatePool.needGroup') }}</p>
        <div class="block">
          <label class="input-label">{{ t('privatePool.proxy') }}</label>
          <ProxySelector v-model="form.proxy_id" :proxies="activeProxies" :testing-enabled="false" />
          <span class="input-hint">{{ t('privatePool.proxyRequired') }}</span>
        </div>
      </template>
      <template v-else-if="kind === 'proxies'">
        <label class="block"><span class="input-label">{{ t('privatePool.protocol') }}</span>
          <select v-model="form.protocol" class="input" :disabled="managedProxy">
            <option v-if="managedProxy" :value="form.protocol">{{ form.protocol }}</option>
            <option v-for="protocol in protocols" :key="protocol" :value="protocol">{{ protocol }}</option>
          </select>
        </label>
        <label class="block"><span class="input-label">{{ t('privatePool.host') }}</span>
          <input v-model.trim="form.host" class="input" :disabled="managedProxy" required autocomplete="off">
        </label>
        <label class="block"><span class="input-label">{{ t('privatePool.port') }}</span>
          <input v-model.number="form.port" class="input" :disabled="managedProxy" type="number" min="1" max="65535" required>
        </label>
        <label v-if="!managedProxy" class="block"><span class="input-label">{{ t('privatePool.username') }}</span>
          <input v-model.trim="form.username" class="input" :disabled="managedProxy" autocomplete="off">
        </label>
        <label v-if="!managedProxy" class="block"><span class="input-label">{{ t('privatePool.password') }}</span>
          <input v-model="form.password" class="input" :disabled="managedProxy" type="password" autocomplete="new-password">
        </label>
        <label class="block"><span class="input-label">{{ t('privatePool.proxyGroup') }}</span>
          <select v-model.number="form.proxy_group_id" class="input">
            <option :value="0">{{ t('common.none') }}</option>
            <option v-for="group in proxyGroups" :key="group.id" :value="group.id">{{ group.name }}</option>
          </select>
        </label>
      </template>
      <template v-else>
        <p class="text-sm text-gray-600 dark:text-gray-300">{{ t('privatePool.proxyGroupHelp') }}</p>
      </template>
      <p class="text-xs text-gray-500">{{ t('privatePool.secretHint') }}</p>
      <div class="flex justify-end gap-2 border-t border-gray-200 pt-4 dark:border-dark-700">
        <button type="button" class="btn btn-secondary" :disabled="saving" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button type="submit" class="btn btn-primary" :disabled="saving || (kind === 'accounts' && !readyAccount)">
          {{ saving ? t('common.saving') : t('common.save') }}
        </button>
      </div>
    </form>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { privatePoolAPI as api } from '@/api/privatePool'
import BaseDialog from '@/components/common/BaseDialog.vue'
import GroupSelector from '@/components/common/GroupSelector.vue'
import ProxySelector from '@/components/common/ProxySelector.vue'
import { useAppStore } from '@/stores/app'
import type { Group, Proxy } from '@/types'
import type { PoolAccount, PoolGroup, PoolInputs, PoolProxy, PoolProxyGroup, PoolResource, PoolRow } from '@/types/privatePool'

const props = defineProps<{
  kind: PoolResource; row?: PoolRow; platforms: string[]
  groups: PoolGroup[]; proxies: PoolProxy[]; proxyGroups: PoolProxyGroup[]
}>()
const emit = defineEmits<{ close: []; saved: []; denied: [] }>()
const { t } = useI18n()
const app = useAppStore()
const saving = ref(false)
const protocols: PoolProxy['protocol'][] = ['http', 'https', 'socks5', 'socks5h']
const blank = () => ({ name: '', platform: '', api_key: '', cookie: '', group_ids: [] as number[], proxy_id: 0,
  protocol: 'http' as PoolProxy['protocol'], host: '', port: 1080, username: '', password: '', proxy_group_id: 0 })
const form = reactive(blank())
const managedProxy = computed(() => props.kind === 'proxies' && Boolean(props.row && 'managed' in props.row && props.row.managed))
const compatibleGroups = computed(() => props.groups)
const selectorGroups = computed(() => compatibleGroups.value
  .filter(group => isCompatible(group.platform))
  .map(group => ({
    ...group,
    description: null,
    rate_multiplier: 1,
    subscription_type: 'standard' as const
  })) as unknown as Group[])
const activeProxies = computed(() => props.proxies
  .filter(proxy => proxy.status === 'active')
  .map(proxy => ({
    ...proxy,
    username: proxy.username ?? null,
    status: 'active' as const,
    expires_at: null,
    fallback_mode: 'none' as const,
    expiry_warn_days: 0,
    proxy_group_name: null
  })) as unknown as Proxy[])
const readyAccount = computed(() => props.kind !== 'accounts' || (
  (props.row || form.api_key.trim()) && form.platform && form.group_ids.some(id => isCompatible(
    compatibleGroups.value.find(group => group.id === id)?.platform ?? ''
  ) && selectorGroups.value.some(group => group.id === id)) &&
  activeProxies.value.some(proxy => proxy.id === form.proxy_id)
))
function isCompatible(platform: string) { return !form.platform || platform === form.platform }

watch(() => [props.row, props.kind] as const, ([row, kind]) => {
  Object.assign(form, blank())
  if (!row) return
  form.name = row.name
  if (kind === 'groups' && 'platform' in row) form.platform = row.platform
  if (kind === 'accounts' && 'platform' in row) {
    const account = row as PoolAccount
    form.platform = account.platform
    form.group_ids = [...account.group_ids]
    form.proxy_id = account.proxy_id
  }
  if (kind === 'proxies' && 'host' in row) {
    const proxy = row as PoolProxy
    Object.assign(form, { protocol: proxy.protocol, host: proxy.host, port: proxy.port,
      username: proxy.username ?? '', proxy_group_id: proxy.proxy_group_id ?? 0 })
  }
}, { immediate: true })

async function save() {
  if (saving.value || !form.name.trim() || (props.kind === 'accounts' && !readyAccount.value)) return
  saving.value = true
  try {
    const kind = props.kind
    let payload: PoolInputs[typeof kind]
    if (kind === 'groups') payload = { name: form.name.trim(), platform: form.platform }
    else if (kind === 'accounts') payload = {
      name: form.name.trim(), platform: form.platform, type: 'apikey',
      ...(form.api_key || form.cookie ? { credentials: {
        ...(form.api_key ? { api_key: form.api_key } : {}),
        ...(form.cookie ? { tokenrhythm_cookie: form.cookie } : {})
      } } : {}),
      group_ids: form.group_ids, proxy_id: form.proxy_id
    }
    else if (kind === 'proxies') payload = managedProxy.value
      ? { name: form.name.trim(), protocol: form.protocol, host: form.host, port: form.port }
      : {
        name: form.name.trim(), protocol: form.protocol, host: form.host, port: form.port,
        ...(form.username ? { username: form.username } : {}),
        ...(form.password ? { password: form.password } : {}),
        ...(form.proxy_group_id ? { proxy_group_id: form.proxy_group_id } : {})
      }
    else payload = { name: form.name.trim() }
    if (props.row && kind === 'proxies' && managedProxy.value) {
      await api.update('proxies', props.row.id, {
        name: form.name.trim(),
        proxy_group_id: form.proxy_group_id || null
      })
    }
    else if (props.row) await api.update(kind, props.row.id, payload)
    else await api.create(kind, payload)
    emit('saved')
  } catch (error) {
    if ((error as { status?: number }).status === 403) emit('denied')
    else app.showError(t('privatePool.saveError'))
  } finally { saving.value = false }
}
</script>
