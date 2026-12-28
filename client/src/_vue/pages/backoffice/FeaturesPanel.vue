<script setup lang="ts">
import { onMounted, ref } from "vue";
import ShowLoading from "../../components/base/ShowLoading.vue";
import ValidationError from "../../components/validation/ValidationError.vue";
import { useAuthStore } from "../../../services/stores/auth_store.ts";
import { useBackofficeStore } from "../../../services/stores/backoffice_store.ts";
import { useToastStore } from "../../../services/stores/toast_store.ts";
import { useUserStore } from "../../../services/stores/user_store.ts";
import type {
  FeatureFlag,
  FeatureFlagMode,
  FeatureKey,
} from "../../../models/feature_flag_models.ts";
import type { UserLookup } from "../../../models/user_models.ts";

const authStore = useAuthStore();
const backofficeStore = useBackofficeStore();
const toastStore = useToastStore();
const userStore = useUserStore();

const FLAG_LABELS: Record<FeatureKey, string> = {
  allow_signups: "Open sign ups",
};

const modeOptions: { label: string; value: FeatureFlagMode }[] = [
  { label: "Off", value: "off" },
  { label: "On", value: "on" },
  { label: "Chosen users", value: "users" },
];

const loading = ref(true);
const saving = ref(false);
const flags = ref<FeatureFlag[]>([]);
const userSuggestions = ref<UserLookup[]>([]);

onMounted(async () => {
  await loadFlags();
  loading.value = false;
});

async function loadFlags(): Promise<void> {
  try {
    flags.value = await backofficeStore.getFeatureFlags();
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}

async function searchUsers(event: { query: string }): Promise<void> {
  const q = event.query.trim();
  if (q.length < 2) {
    userSuggestions.value = [];
    return;
  }

  try {
    userSuggestions.value = await userStore.searchUsers(q);
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}

async function saveFlag(
  flag: FeatureFlag,
  change: { mode?: FeatureFlagMode; users?: UserLookup[] },
): Promise<void> {
  // The controls keep their own value, so the flag must change first for a failed save to reset them.
  Object.assign(flag, change);

  saving.value = true;
  try {
    await backofficeStore.updateFeatureFlag(flag.key, {
      mode: flag.mode,
      user_ids: (flag.users ?? []).map((u) => u.id),
    });
    await authStore.getAuthUser();
  } catch (error) {
    toastStore.errorResponseToast(error);
  } finally {
    await loadFlags();
    saving.value = false;
  }
}
</script>

<template>
  <ShowLoading v-if="loading" :num-fields="4" />
  <div v-else class="flex flex-col gap-4">
    <div
      v-for="flag in flags"
      :key="flag.key"
      class="flex flex-col gap-3 p-4 border rounded-md border-surface"
    >
      <div
        class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between"
      >
        <div class="flex flex-col gap-1">
          <span class="font-bold">{{ FLAG_LABELS[flag.key] ?? flag.key }}</span>
          <span class="text-sm text-muted-color">{{ flag.description }}</span>
        </div>
        <SelectButton
          class="shrink-0"
          size="small"
          :model-value="flag.mode"
          :options="modeOptions"
          option-label="label"
          option-value="value"
          :allow-empty="false"
          :disabled="saving"
          @update:model-value="(mode) => saveFlag(flag, { mode })"
        />
      </div>

      <div v-if="flag.mode === 'users'" class="flex flex-col gap-1">
        <ValidationError>
          <label :for="`flag-users-${flag.key}`">Users</label>
        </ValidationError>
        <AutoComplete
          :input-id="`flag-users-${flag.key}`"
          :model-value="flag.users ?? []"
          multiple
          fluid
          size="small"
          option-label="email"
          data-key="id"
          placeholder="Search by email, at least 2 characters"
          :suggestions="userSuggestions"
          :disabled="saving"
          @complete="searchUsers"
          @update:model-value="(users) => saveFlag(flag, { users })"
        />
      </div>
    </div>
  </div>
</template>
