<template>
  <div ref="containerRef" class="space-y-1.5">
    <label class="block text-sm font-medium text-gray-700 dark:text-gray-300">
      {{ t("admin.accounts.columns.owner") }}
    </label>

    <div class="relative">
      <button
        type="button"
        class="input flex w-full items-center justify-between gap-3 text-left"
        :disabled="disabled"
        :aria-expanded="showDropdown"
        aria-haspopup="listbox"
        @click="toggleDropdown"
      >
        <span class="min-w-0 truncate" :class="modelValue === null && 'text-gray-500 dark:text-gray-400'">
          {{ selectedOwnerLabel }}
        </span>
        <Icon
          name="chevronDown"
          size="sm"
          class="shrink-0 text-gray-400 transition-transform"
          :class="showDropdown && 'rotate-180'"
        />
      </button>

      <div
        v-if="showDropdown"
        class="absolute z-50 mt-1 w-full overflow-hidden rounded-lg border border-gray-200 bg-white shadow-lg dark:border-dark-600 dark:bg-dark-700"
      >
        <div class="border-b border-gray-100 p-2 dark:border-dark-600">
          <div class="relative">
            <Icon
              name="search"
              size="sm"
              class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-gray-400"
            />
            <input
              ref="searchInputRef"
              v-model="searchQuery"
              type="text"
              autocomplete="off"
              class="input input-sm w-full pl-9"
              :placeholder="t('admin.accounts.ownerSelector.searchPlaceholder')"
              @input="scheduleSearch"
            />
          </div>
        </div>

        <div class="max-h-60 overflow-y-auto py-1" role="listbox">
          <button
            type="button"
            role="option"
            :aria-selected="modelValue === null"
            class="flex w-full items-center px-3 py-2 text-left text-sm hover:bg-gray-100 dark:hover:bg-dark-600"
            @click="selectOwner(null)"
          >
            {{ t("admin.accounts.ownerSelector.publicPool") }}
          </button>

          <div
            v-if="searchLoading"
            class="px-3 py-2 text-sm text-gray-500 dark:text-gray-400"
            aria-live="polite"
          >
            {{ t("common.loading") }}
          </div>
          <div
            v-if="searchError"
            class="flex items-center justify-between gap-3 px-3 py-2 text-sm text-red-600 dark:text-red-400"
            role="alert"
          >
            <span>{{ t("admin.accounts.ownerSelector.searchFailed") }}</span>
            <button
              type="button"
              class="shrink-0 font-medium underline"
              @click="retrySearch"
            >
              {{ t("admin.accounts.ownerSelector.retry") }}
            </button>
          </div>
          <div
            v-else-if="
              !searchLoading &&
                searchQuery.trim() &&
                searchResults.length === 0 &&
                searchPage >= searchPages
            "
            class="px-3 py-2 text-sm text-gray-500 dark:text-gray-400"
          >
            {{ t("admin.accounts.ownerSelector.searchEmpty") }}
          </div>
          <template v-if="searchResults.length > 0">
            <button
              v-for="user in searchResults"
              :key="user.id"
              type="button"
              role="option"
              :aria-selected="modelValue === user.id"
              class="flex w-full items-center justify-between gap-3 px-3 py-2 text-left text-sm hover:bg-gray-100 dark:hover:bg-dark-600"
              @click="selectOwner(user)"
            >
              <span class="min-w-0 truncate text-gray-900 dark:text-white">
                <span class="font-medium">{{ user.email }}</span>
                <span
                  v-if="user.username && user.username !== user.email"
                  class="ml-1 text-gray-500 dark:text-gray-400"
                >
                  {{ user.username }}
                </span>
              </span>
              <span class="shrink-0 text-xs text-gray-400">#{{ user.id }}</span>
            </button>
          </template>
          <button
            v-if="searchPage > 0 && searchPage < searchPages"
            type="button"
            class="w-full px-3 py-2 text-center text-sm font-medium text-primary-600 hover:bg-gray-100 dark:text-primary-400 dark:hover:bg-dark-600"
            :disabled="searchLoadingMore"
            @click="loadMore"
          >
            {{ searchLoadingMore ? t("common.loading") : t("admin.accounts.ownerSelector.loadMore") }}
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from "vue";
import { useI18n } from "vue-i18n";
import { adminAPI } from "@/api/admin";
import type { AdminUser } from "@/types";
import Icon from "@/components/icons/Icon.vue";

const props = withDefaults(
  defineProps<{
    modelValue?: number | null;
    disabled?: boolean;
  }>(),
  {
    modelValue: null,
    disabled: false,
  },
);

const emit = defineEmits<{
  "update:modelValue": [value: number | null];
}>();

const { t } = useI18n();
const containerRef = ref<HTMLElement | null>(null);
const searchInputRef = ref<HTMLInputElement | null>(null);
const searchQuery = ref("");
const searchResults = ref<AdminUser[]>([]);
const selectedUser = ref<AdminUser | null>(null);
const searchLoading = ref(false);
const searchLoadingMore = ref(false);
const searchError = ref(false);
const showDropdown = ref(false);
const searchPage = ref(0);
const searchPages = ref(1);

let searchTimer: ReturnType<typeof setTimeout> | null = null;
let searchController: AbortController | null = null;
let searchSequence = 0;
let ownerLookupSequence = 0;

const selectedOwnerLabel = computed(() => {
  if (props.modelValue === null) {
    return t("admin.accounts.ownerSelector.publicPool");
  }

  const user = selectedUser.value;
  if (!user || user.id !== props.modelValue) return `#${props.modelValue}`;

  const username = user.username && user.username !== user.email ? ` (${user.username})` : "";
  return `${user.email}${username} · #${user.id}`;
});

function cancelSearch(): void {
  if (searchTimer) {
    clearTimeout(searchTimer);
    searchTimer = null;
  }
  searchController?.abort();
  searchController = null;
  searchSequence += 1;
  searchLoading.value = false;
  searchLoadingMore.value = false;
}

function scheduleSearch(): void {
  cancelSearch();
  searchError.value = false;
  searchResults.value = [];
  searchPage.value = 0;
  searchPages.value = 1;

  const query = searchQuery.value.trim();
  if (!query) return;

  const sequence = searchSequence;
  searchTimer = setTimeout(() => {
    searchTimer = null;
    void searchUsers(query, 1, sequence, false);
  }, 300);
}

async function searchUsers(
  query: string,
  page: number,
  sequence: number,
  append: boolean,
): Promise<void> {
  const controller = new AbortController();
  searchController = controller;
  searchLoading.value = !append;
  searchLoadingMore.value = append;

  try {
    const result = await adminAPI.users.list(
      page,
      50,
      { status: "active", role: "user", search: query, sort_by: "email", sort_order: "asc" },
      { signal: controller.signal },
    );
    if (sequence === searchSequence && !controller.signal.aborted) {
      const eligibleUsers = result.items.filter((user) => user.private_pool_enabled);
      searchResults.value = append
        ? [...searchResults.value, ...eligibleUsers]
        : eligibleUsers;
      searchPage.value = result.page;
      searchPages.value = result.pages;
    }
  } catch {
    if (sequence === searchSequence && !controller.signal.aborted) {
      searchError.value = true;
      if (!append) searchResults.value = [];
    }
  } finally {
    if (sequence === searchSequence) {
      searchLoading.value = false;
      searchLoadingMore.value = false;
      if (searchController === controller) searchController = null;
    }
  }
}

function loadMore(): void {
  if (searchLoadingMore.value || searchPage.value >= searchPages.value) return;
  void searchUsers(
    searchQuery.value.trim(),
    searchPage.value + 1,
    searchSequence,
    true,
  );
}

function retrySearch(): void {
  const query = searchQuery.value.trim();
  if (!query) return;

  cancelSearch();
  searchError.value = false;
  if (searchResults.value.length > 0 && searchPage.value > 0) {
    void searchUsers(query, searchPage.value + 1, searchSequence, true);
  } else {
    searchResults.value = [];
    searchPage.value = 0;
    searchPages.value = 1;
    void searchUsers(query, 1, searchSequence, false);
  }
}

function toggleDropdown(): void {
  if (props.disabled) return;
  if (showDropdown.value) {
    closeDropdown();
    return;
  }

  showDropdown.value = true;
  void nextTick(() => searchInputRef.value?.focus());
}

function closeDropdown(): void {
  showDropdown.value = false;
  cancelSearch();
  searchQuery.value = "";
  searchResults.value = [];
  searchError.value = false;
  searchPage.value = 0;
  searchPages.value = 1;
}

function selectOwner(user: AdminUser | null): void {
  selectedUser.value = user;
  emit("update:modelValue", user?.id ?? null);
  closeDropdown();
}

function handleDocumentClick(event: MouseEvent): void {
  const target = event.target as Node | null;
  if (target && !containerRef.value?.contains(target)) closeDropdown();
}

watch(
  () => props.modelValue,
  async (userId) => {
    const lookupSequence = ++ownerLookupSequence;
    if (userId === null) {
      selectedUser.value = null;
      return;
    }
    if (selectedUser.value?.id === userId) return;

    try {
      const user = await adminAPI.users.getById(userId);
      if (lookupSequence === ownerLookupSequence && props.modelValue === userId) {
        selectedUser.value = user;
      }
    } catch {
      // Keep the ID fallback visible when a preselected user cannot be loaded.
    }
  },
  { immediate: true },
);

onMounted(() => {
  document.addEventListener("click", handleDocumentClick);
});

onUnmounted(() => {
  cancelSearch();
  ownerLookupSequence += 1;
  document.removeEventListener("click", handleDocumentClick);
});
</script>
