<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { maxLength, required } from "@regle/rules";
import { useRegle } from "@regle/core";
import ShowLoading from "../../components/base/ShowLoading.vue";
import ValidationError from "../../components/validation/ValidationError.vue";
import { useAuthStore } from "../../../services/stores/auth_store.ts";
import { useBackofficeStore } from "../../../services/stores/backoffice_store.ts";
import { useSettingsStore } from "../../../services/stores/settings_store.ts";
import { useToastStore } from "../../../services/stores/toast_store.ts";
import { useUserStore } from "../../../services/stores/user_store.ts";
import { serviceUrl } from "../../../validators/url.ts";
import type {
  FeatureFlag,
  FeatureFlagMode,
  FeatureKey,
} from "../../../models/feature_flag_models.ts";
import type {
  GeneralSettings,
  ReceiptScanningProvider,
  VehicleValuationProvider,
} from "../../../models/settings_models.ts";
import type { UserLookup } from "../../../models/user_models.ts";

const authStore = useAuthStore();
const backofficeStore = useBackofficeStore();
const settingsStore = useSettingsStore();
const toastStore = useToastStore();
const userStore = useUserStore();

const FLAG_LABELS: Record<FeatureKey, string> = {
  allow_signups: "Open sign ups",
  receipt_scanning: "Receipt scanning",
  vehicle_valuations: "Vehicle valuations",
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

const providerOptions: { label: string; value: ReceiptScanningProvider }[] = [
  { label: "invoicr", value: "invoicr" },
];

const vehicleProviderOptions: {
  label: string;
  value: VehicleValuationProvider;
}[] = [{ label: "car-price-estimator", value: "car-price-estimator" }];

const savedProviderUrl = ref("");
const savedVehicleProviderUrl = ref("");
const services = ref<{
  receipt_scanning_provider: ReceiptScanningProvider;
  receipt_scanning_provider_url: string;
}>({
  receipt_scanning_provider: "invoicr",
  receipt_scanning_provider_url: "",
});
const { r$ } = useRegle(services, {
  receipt_scanning_provider: { required },
  receipt_scanning_provider_url: { serviceUrl, maxLength: maxLength(500) },
});

const vehicleService = ref<{ provider: VehicleValuationProvider; url: string }>(
  { provider: "car-price-estimator", url: "" },
);
const { r$: vehicle$ } = useRegle(vehicleService, {
  provider: { required },
  url: { serviceUrl, maxLength: maxLength(500) },
});

const isTurnedOn = (key: FeatureKey) =>
  flags.value.some((f) => f.key === key && f.mode !== "off");

const providerUrlMissing = computed(
  () => !savedProviderUrl.value && isTurnedOn("receipt_scanning"),
);
const vehicleProviderUrlMissing = computed(
  () => !savedVehicleProviderUrl.value && isTurnedOn("vehicle_valuations"),
);

onMounted(async () => {
  await Promise.all([loadFlags(), loadServices()]);
  loading.value = false;
});

async function loadFlags(): Promise<void> {
  try {
    flags.value = await backofficeStore.getFeatureFlags();
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}

async function loadServices(): Promise<void> {
  try {
    const { data }: { data: GeneralSettings } =
      await settingsStore.getGeneralSettings();
    fillReceiptService(data);
    fillVehicleService(data);
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}

// A save fills only its own fields, so an unsaved change in the other ones stays.
function fillReceiptService(settings: GeneralSettings): void {
  savedProviderUrl.value = settings.receipt_scanning_provider_url ?? "";
  services.value.receipt_scanning_provider = settings.receipt_scanning_provider;
  services.value.receipt_scanning_provider_url = savedProviderUrl.value;
}

function fillVehicleService(settings: GeneralSettings): void {
  savedVehicleProviderUrl.value = settings.vehicle_valuation_provider_url ?? "";
  vehicleService.value = {
    provider: settings.vehicle_valuation_provider,
    url: savedVehicleProviderUrl.value,
  };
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

async function saveProvider(): Promise<void> {
  const { valid } = await r$.$validate();
  if (!valid) return;

  saving.value = true;
  try {
    toastStore.successResponseToast(
      await settingsStore.updateReceiptScanProvider(
        services.value.receipt_scanning_provider,
        services.value.receipt_scanning_provider_url,
      ),
    );
    fillReceiptService((await settingsStore.getGeneralSettings()).data);
  } catch (error) {
    toastStore.errorResponseToast(error);
  } finally {
    saving.value = false;
  }
}

async function saveVehicleProvider(): Promise<void> {
  const { valid } = await vehicle$.$validate();
  if (!valid) return;

  saving.value = true;
  try {
    toastStore.successResponseToast(
      await settingsStore.updateVehicleValuationProvider(
        vehicleService.value.provider,
        vehicleService.value.url,
      ),
    );
    fillVehicleService((await settingsStore.getGeneralSettings()).data);
  } catch (error) {
    toastStore.errorResponseToast(error);
  } finally {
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

    <div class="flex flex-col gap-3 p-4 border rounded-md border-surface">
      <div class="flex flex-col gap-1">
        <span class="font-bold">Service settings</span>
        <span class="text-sm text-muted-color">
          The server sends receipt photos and vehicle details to the providers
          at these addresses, for all users.
        </span>
      </div>

      <Message v-if="providerUrlMissing" severity="warn" size="small">
        Receipt scanning is enabled, but it has no provider URL.
      </Message>

      <div class="flex flex-col gap-1">
        <ValidationError :message="r$.receipt_scanning_provider.$errors[0]">
          <label id="provider">Receipt scanning provider</label>
        </ValidationError>
        <Select
          v-model="services.receipt_scanning_provider"
          aria-labelledby="provider"
          :options="providerOptions"
          option-label="label"
          option-value="value"
          size="small"
          :disabled="saving"
        />
      </div>

      <div class="flex flex-col gap-1">
        <ValidationError :message="r$.receipt_scanning_provider_url.$errors[0]">
          <label for="provider-url">Receipt scanning provider URL</label>
        </ValidationError>
        <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
          <InputText
            id="provider-url"
            v-model="services.receipt_scanning_provider_url"
            class="w-full"
            size="small"
            placeholder="http://localhost:8080"
          />
          <Button
            label="Save"
            class="main-button"
            :disabled="saving"
            @click="saveProvider"
          />
        </div>
      </div>

      <Message v-if="vehicleProviderUrlMissing" severity="warn" size="small">
        Vehicle valuations are enabled, but they have no provider URL.
      </Message>

      <div class="flex flex-col gap-1">
        <ValidationError :message="vehicle$.provider.$errors[0]">
          <label id="vehicle-provider">Vehicle valuation provider</label>
        </ValidationError>
        <Select
          v-model="vehicleService.provider"
          aria-labelledby="vehicle-provider"
          :options="vehicleProviderOptions"
          option-label="label"
          option-value="value"
          size="small"
          :disabled="saving"
        />
      </div>

      <div class="flex flex-col gap-1">
        <ValidationError :message="vehicle$.url.$errors[0]">
          <label for="vehicle-provider-url">
            Vehicle valuation provider URL
          </label>
        </ValidationError>
        <div class="flex flex-col gap-2 sm:flex-row sm:items-center">
          <InputText
            id="vehicle-provider-url"
            v-model="vehicleService.url"
            class="w-full"
            size="small"
            placeholder="http://localhost:9000"
          />
          <Button
            label="Save"
            class="main-button"
            :disabled="saving"
            @click="saveVehicleProvider"
          />
        </div>
      </div>
    </div>
  </div>
</template>
