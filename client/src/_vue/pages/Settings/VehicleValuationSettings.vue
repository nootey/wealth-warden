<script setup lang="ts">
import { onMounted, ref } from "vue";
import { useRegle } from "@regle/core";
import { between, maxLength, required, requiredIf } from "@regle/rules";
import { useSettingsStore } from "../../../services/stores/settings_store.ts";
import { useToastStore } from "../../../services/stores/toast_store.ts";
import BaseForm from "../../components/base/BaseForm.vue";
import ShowLoading from "../../components/base/ShowLoading.vue";
import SettingsSkeleton from "../../components/layout/SettingsSkeleton.vue";
import ValidationError from "../../components/validation/ValidationError.vue";
import type { VehicleValuationSettings } from "../../../models/settings_models.ts";

const settingsStore = useSettingsStore();
const toastStore = useToastStore();

const settings = ref<VehicleValuationSettings | null>(null);
const saving = ref(false);
const testing = ref(false);

const record = ref({
  enabled: false,
  api_key: "",
  deduction_pct: 5 as number | null,
});
const { r$ } = useRegle(record, {
  enabled: {},
  api_key: {
    required: requiredIf(
      () => record.value.enabled && !settings.value?.has_api_key,
    ),
    maxLength: maxLength(500),
  },
  deduction_pct: { required, between: between(0, 90) },
});

onMounted(loadSettings);

async function loadSettings() {
  try {
    const loaded = await settingsStore.getVehicleValuationSettings();
    record.value = {
      enabled: loaded.enabled,
      api_key: "",
      deduction_pct: Number(loaded.deduction_pct),
    };
    settings.value = loaded;
    r$.$reset();
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}

async function save() {
  const { valid } = await r$.$validate();
  if (!valid) return;
  saving.value = true;
  try {
    toastStore.successResponseToast(
      await settingsStore.updateVehicleValuationSettings({
        ...record.value,
        // An empty field keeps the saved key.
        api_key: record.value.api_key || null,
      }),
    );
    await loadSettings();
  } catch (error) {
    toastStore.errorResponseToast(error);
  } finally {
    saving.value = false;
  }
}

async function removeKey() {
  try {
    toastStore.successResponseToast(
      await settingsStore.updateVehicleValuationSettings({
        enabled: false,
        api_key: "",
        deduction_pct: settings.value?.deduction_pct,
      }),
    );
    await loadSettings();
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}

// Tests the key in the field. An empty field means the saved key.
async function testConnection() {
  if (!settings.value?.url_set) {
    toastStore.createWarnToast(
      "URL missing",
      "An admin must set the provider URL first.",
    );
    return;
  }
  if (!record.value.api_key && !settings.value?.has_api_key) {
    toastStore.createWarnToast("API key missing", "Enter the API key first.");
    return;
  }

  testing.value = true;
  try {
    toastStore.successResponseToast(
      await settingsStore.testVehicleValuationConnection(
        record.value.api_key || null,
      ),
    );
  } catch (error) {
    toastStore.errorResponseToast(error);
  } finally {
    testing.value = false;
  }
}
</script>

<template>
  <div class="flex flex-col w-full gap-4">
    <SettingsSkeleton class="w-full">
      <ShowLoading v-if="!settings" :num-fields="3" />
      <BaseForm
        v-else
        class="w-full flex flex-col gap-4 p-2"
        :disabled="saving"
        @submit="save"
      >
        <div class="w-full flex flex-col gap-2">
          <h3>Vehicle valuations</h3>
          <h5 class="text-muted">
            Set the balance of car accounts to their market price every day.
          </h5>
        </div>

        <span v-if="!settings.available" class="text-sm text-loss">
          The server needs ENCRYPTION_KEY and VEHICLE_VALUATIONS_WEBHOOK_SECRET
          for vehicle valuations.
        </span>
        <span v-else-if="!settings.url_set" class="text-sm text-loss">
          An admin must set the provider URL first.
        </span>

        <div class="flex flex-col gap-1">
          <div class="flex flex-row gap-2 items-center">
            <ToggleSwitch
              v-model="record.enabled"
              input-id="valuations-enabled"
            />
            <label for="valuations-enabled">Sync vehicle prices</label>
          </div>
          <span class="text-sm text-muted">
            Add the make, model, year and kilometres to a car account to include
            it. You can turn the sync off for each car there.
          </span>
        </div>

        <div class="flex flex-col gap-1">
          <ValidationError
            :is-required="record.enabled && !settings.has_api_key"
            :message="r$.api_key.$errors[0]"
          >
            <label>API key</label>
          </ValidationError>
          <div class="flex flex-row gap-2">
            <InputText
              v-model="record.api_key"
              type="password"
              autocomplete="new-password"
              class="w-full"
              size="small"
              :placeholder="
                settings.has_api_key ? 'A key is saved' : 'Enter the API key'
              "
            />
            <Button
              class="outline-button shrink-0"
              label="Test connection"
              :loading="testing"
              :disabled="testing"
              @click="testConnection"
            />
          </div>
          <button
            v-if="settings.has_api_key"
            type="button"
            class="self-start text-xs text-muted hover:text-ink cursor-pointer"
            @click="removeKey"
          >
            Remove the saved key and turn the sync off
          </button>
        </div>

        <div class="flex flex-col gap-1">
          <ValidationError is-required :message="r$.deduction_pct.$errors[0]">
            <label>Deduction (%)</label>
          </ValidationError>
          <InputNumber
            v-model="record.deduction_pct"
            size="small"
            fluid
            suffix=" %"
            :min="0"
            :max="90"
            :max-fraction-digits="2"
          />
          <span class="text-sm text-muted">
            Taken off every market price, because an estimate can be too high.
            Enter 0 to use the price as it is.
          </span>
        </div>

        <Button
          class="main-button ml-auto"
          label="Save"
          :loading="saving"
          :disabled="saving || !settings.available"
          @click="save"
        />
      </BaseForm>
    </SettingsSkeleton>
  </div>
</template>
