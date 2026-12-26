<script setup lang="ts">
import { computed, onMounted, ref } from "vue";
import { useRegle } from "@regle/core";
import {
  between,
  integer,
  maxLength,
  required,
  requiredIf,
  withMessage,
} from "@regle/rules";
import { usePermissions } from "../../../utils/use_permissions.ts";
import { useAccountStore } from "../../../services/stores/account_store.ts";
import { useSettingsStore } from "../../../services/stores/settings_store.ts";
import { useToastStore } from "../../../services/stores/toast_store.ts";
import BaseForm from "../../components/base/BaseForm.vue";
import ShowLoading from "../../components/base/ShowLoading.vue";
import SettingsSkeleton from "../../components/layout/SettingsSkeleton.vue";
import ValidationError from "../../components/validation/ValidationError.vue";
import type { Account } from "../../../models/account_models.ts";
import type { ReceiptScanSettings } from "../../../models/settings_models.ts";

const accountStore = useAccountStore();
const settingsStore = useSettingsStore();
const toastStore = useToastStore();
const { hasPermission } = usePermissions();

const isRoot = computed(() => hasPermission("root_access"));
const settings = ref<ReceiptScanSettings | null>(null);
const accounts = ref<Account[]>([]);
const saving = ref(false);
const testing = ref(false);

// The url rule of Regle refuses hosts without a dot, such as localhost.
const httpUrl = withMessage(
  (v: unknown) =>
    !v || (/^https?:\/\//i.test(String(v)) && URL.canParse(String(v))),
  "Enter a URL that starts with http:// or https://",
);

const server = ref({ url: "" });
const { r$: serverRules } = useRegle(server, {
  url: { httpUrl, maxLength: maxLength(500) },
});

const record = ref({
  enabled: false,
  api_key: "",
  account_id: null as number | null,
  auto_confirm: false,
  retention_days: 14 as number | null,
});
const { r$ } = useRegle(record, {
  enabled: {},
  api_key: {
    required: requiredIf(
      () => record.value.enabled && !settings.value?.has_api_key,
    ),
    maxLength: maxLength(500),
  },
  account_id: { required: requiredIf(() => record.value.auto_confirm) },
  auto_confirm: {},
  retention_days: { required, integer, between: between(0, 3650) },
});

onMounted(async () => {
  try {
    const all: Account[] = await accountStore.getAllAccounts(true, true);
    accounts.value = all.filter((a) => a.is_active && !a.closed_at);
    if (isRoot.value) {
      const general = await settingsStore.getGeneralSettings();
      server.value.url = general.data.invoicr_url ?? "";
    }
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
  await loadSettings();
});

async function loadSettings() {
  try {
    const loaded = await settingsStore.getReceiptScanSettings();
    record.value = {
      enabled: loaded.enabled,
      api_key: "",
      account_id:
        accounts.value.find((a) => a.id === loaded.account_id)?.id ?? null,
      auto_confirm: loaded.auto_confirm,
      retention_days: loaded.retention_days,
    };
    settings.value = loaded;
    r$.$reset();
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}

async function saveUrl() {
  const { valid } = await serverRules.$validate();
  if (!valid) return;
  try {
    toastStore.successResponseToast(
      await settingsStore.updateReceiptScanUrl(server.value.url ?? ""),
    );
    const { url_set } = await settingsStore.getReceiptScanSettings();
    if (settings.value) settings.value.url_set = url_set;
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
      await settingsStore.updateReceiptScanSettings({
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
      await settingsStore.updateReceiptScanSettings({
        ...record.value,
        enabled: false,
        api_key: "",
      }),
    );
    await loadSettings();
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}

// Tests what is in the fields, saved or not. An empty field means the saved value.
async function testConnection() {
  if (isRoot.value && !(await serverRules.$validate()).valid) return;
  if (!server.value.url && !settings.value?.url_set) {
    toastStore.createWarnToast(
      "URL missing",
      isRoot.value
        ? "Enter the invoicr URL first."
        : "An admin must set the invoicr URL first.",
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
      await settingsStore.testReceiptScanConnection(
        server.value.url || null,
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
    <SettingsSkeleton v-if="isRoot" class="w-full">
      <BaseForm class="w-full flex flex-col gap-4 p-2" @submit="saveUrl">
        <div class="w-full flex flex-col gap-2">
          <h3>Server</h3>
          <h5 class="text-muted">
            The address of invoicr, for all users. Only you can change it.
          </h5>
        </div>
        <div class="flex flex-col gap-1">
          <ValidationError :message="serverRules.url.$errors[0]">
            <label>invoicr URL</label>
          </ValidationError>
          <InputText
            v-model="server.url"
            size="small"
            placeholder="http://localhost:8080"
          />
        </div>
        <Button class="main-button ml-auto" label="Save" @click="saveUrl" />
      </BaseForm>
    </SettingsSkeleton>

    <SettingsSkeleton class="w-full">
      <ShowLoading v-if="!settings" :num-fields="4" />
      <BaseForm
        v-else
        class="w-full flex flex-col gap-4 p-2"
        :disabled="saving"
        @submit="save"
      >
        <div class="w-full flex flex-col gap-2">
          <h3>Receipt scanning</h3>
          <h5 class="text-muted">
            Create expense transactions from photos of receipts.
          </h5>
        </div>

        <span v-if="!settings.available" class="text-sm text-loss">
          The server has no encryption key. Set ENCRYPTION_KEY to use receipt
          scanning.
        </span>
        <span v-else-if="!settings.url_set" class="text-sm text-loss">
          An admin must set the invoicr URL first.
        </span>

        <div class="flex flex-row gap-2 items-center">
          <ToggleSwitch v-model="record.enabled" input-id="scan-enabled" />
          <label for="scan-enabled">Scan receipts</label>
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
            Remove the saved key and turn scanning off
          </button>
        </div>

        <div class="flex flex-col gap-1">
          <ValidationError
            :is-required="record.auto_confirm"
            :message="r$.account_id.$errors[0]"
          >
            <label>Default account</label>
          </ValidationError>
          <Select
            v-model="record.account_id"
            :options="accounts"
            option-label="name"
            option-value="id"
            filter
            show-clear
            size="small"
            placeholder="Select account"
          />
        </div>

        <div class="flex flex-col gap-1">
          <div class="flex flex-row gap-2 items-center">
            <ToggleSwitch v-model="record.auto_confirm" input-id="scan-auto" />
            <label for="scan-auto">Auto confirm</label>
          </div>
          <span class="text-sm text-muted">
            Creates the transaction without a review if the receipt was read
            without doubt, the currency matches the default account, you have
            confirmed the shop and its items before, and no expense has the same
            amount and date.
          </span>
        </div>

        <div class="flex flex-col gap-1">
          <ValidationError is-required :message="r$.retention_days.$errors[0]">
            <label>Keep receipt photos (days)</label>
          </ValidationError>
          <InputNumber
            v-model="record.retention_days"
            size="small"
            fluid
            :min="0"
            :max="3650"
            :use-grouping="false"
          />
          <span class="text-sm text-muted">
            Older photos are deleted every night, together with rejected and
            failed scans. Transactions and confirmed scans stay. Enter 0 to keep
            everything.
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
