<script setup lang="ts">
import { onMounted, ref } from "vue";
import { email, maxValue, minValue, required } from "@regle/rules";
import { useRegle } from "@regle/core";
import SettingsSkeleton from "../../components/layout/SettingsSkeleton.vue";
import ShowLoading from "../../components/base/ShowLoading.vue";
import ValidationError from "../../components/validation/ValidationError.vue";
import { useToastStore } from "../../../services/stores/toast_store.ts";
import { useSettingsStore } from "../../../services/stores/settings_store.ts";
import type {
  LanguageInfo,
  TimezoneInfo,
} from "../../../models/settings_models.ts";

const settingsStore = useSettingsStore();
const toastStore = useToastStore();

const loaded = ref(false);
const saving = ref(false);
const timezones = ref<TimezoneInfo[]>([]);
const languages: LanguageInfo[] = [{ value: "en", label: "English" }];

const settings = ref({
  default_locale: "",
  default_timezone: "",
  support_email: "",
  max_user_accounts: null as number | null,
});

const { r$ } = useRegle(settings, {
  default_locale: { required },
  default_timezone: { required },
  support_email: { email },
  max_user_accounts: {
    required,
    minValue: minValue(1),
    maxValue: maxValue(32767),
  },
});

onMounted(async () => {
  await initSettings();
});

async function initSettings() {
  try {
    const [general, zones] = await Promise.all([
      settingsStore.getGeneralSettings(),
      settingsStore.getAvailableTimezones(),
    ]);
    timezones.value = zones.data;
    settings.value = {
      default_locale: general.data.default_locale,
      default_timezone: general.data.default_timezone,
      support_email: general.data.support_email ?? "",
      max_user_accounts: general.data.max_user_accounts,
    };
    loaded.value = true;
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}

async function saveSettings() {
  const { valid } = await r$.$validate();
  if (!valid) return;

  saving.value = true;
  try {
    const response = await settingsStore.updateGeneralSettings(settings.value);
    toastStore.successResponseToast(response);
  } catch (error) {
    toastStore.errorResponseToast(error);
  } finally {
    saving.value = false;
  }
}
</script>

<template>
  <div class="flex flex-col w-full gap-4">
    <SettingsSkeleton class="w-full">
      <div class="w-full flex flex-col gap-4 p-2">
        <div class="w-full flex flex-col gap-2">
          <h3>General</h3>
          <h5 style="color: var(--text-secondary)">
            Configure general app preferences.
          </h5>
        </div>

        <div v-if="loaded" class="w-full flex flex-col gap-3">
          <div class="flex flex-col gap-1">
            <ValidationError
              :is-required="true"
              :message="r$.default_locale.$errors[0]"
            >
              <label for="default-locale">Default locale</label>
            </ValidationError>
            <Select
              v-model="settings.default_locale"
              label-id="default-locale"
              :options="languages"
              option-label="label"
              option-value="value"
            />
          </div>

          <div class="flex flex-col gap-1">
            <ValidationError
              :is-required="true"
              :message="r$.default_timezone.$errors[0]"
            >
              <label for="default-timezone">Default timezone</label>
            </ValidationError>
            <Select
              v-model="settings.default_timezone"
              label-id="default-timezone"
              filter
              :options="timezones"
              option-label="label"
              option-value="value"
            />
          </div>

          <div class="flex flex-col gap-1">
            <ValidationError :message="r$.support_email.$errors[0]">
              <label for="support-email">Support email</label>
            </ValidationError>
            <InputText id="support-email" v-model="settings.support_email" />
          </div>

          <div class="flex flex-col gap-1">
            <ValidationError
              :is-required="true"
              :message="r$.max_user_accounts.$errors[0]"
            >
              <label for="max-user-accounts">Max user accounts</label>
            </ValidationError>
            <InputNumber
              v-model="settings.max_user_accounts"
              input-id="max-user-accounts"
              :use-grouping="false"
            />
          </div>

          <Button
            class="main-button ml-auto"
            label="Save"
            :disabled="saving"
            @click="saveSettings"
          />
        </div>
        <ShowLoading v-else :num-fields="4" />
      </div>
    </SettingsSkeleton>
  </div>
</template>
