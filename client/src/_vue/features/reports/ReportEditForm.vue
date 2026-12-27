<script setup lang="ts">
import { computed, onMounted, reactive, ref } from "vue";
import { maxLength, required } from "@regle/rules";
import { useRegle } from "@regle/core";
import { useSharedStore } from "../../../services/stores/shared_store.ts";
import { useToastStore } from "../../../services/stores/toast_store.ts";
import { useTransactionStore } from "../../../services/stores/transaction_store.ts";
import { useAccountStore } from "../../../services/stores/account_store.ts";
import { usePermissions } from "../../../utils/use_permissions.ts";
import vueHelper from "../../../utils/vue_helper.ts";
import ValidationError from "../../components/validation/ValidationError.vue";
import BaseForm from "../../components/base/BaseForm.vue";
import AuditTrail from "../../components/base/AuditTrail.vue";
import ShowLoading from "../../components/base/ShowLoading.vue";
import type { Report } from "../../../models/analytics_models.ts";

const props = defineProps<{ report: Report }>();
const emit = defineEmits<{ (e: "complete"): void }>();

const sharedStore = useSharedStore();
const toastStore = useToastStore();
const transactionStore = useTransactionStore();
const accountStore = useAccountStore();
const { hasPermission } = usePermissions();

const loading = ref(true);
const submitting = ref(false);

const form = reactive({
  name: props.report.name,
  description: props.report.metadata?.Note ?? "",
});
const rules = {
  name: { required, maxLength: maxLength(255) },
  description: { maxLength: maxLength(500) },
};
const { r$ } = useRegle(form, rules);

onMounted(async () => {
  try {
    await Promise.all([
      transactionStore.categories.length
        ? undefined
        : transactionStore.getCategories(),
      accountStore.accounts.length
        ? undefined
        : accountStore.getAllAccounts(false, true),
    ]);
  } catch (e) {
    toastStore.errorResponseToast(e);
  } finally {
    loading.value = false;
  }
});

function categoryNames(ids?: number[] | null) {
  if (!ids?.length) return "None";
  return ids
    .map((id) => {
      const category = transactionStore.categories.find((c) => c.id === id);
      return category
        ? (category.display_name ?? category.name)
        : "Deleted category";
    })
    .join(", ");
}

const accountLabel = computed(() => {
  const settings = props.report.metadata;
  if (!settings?.AccountID) return "All accounts";

  const account = accountStore.accounts.find(
    (a) => a.id === settings.AccountID,
  );
  if (!account) return "Closed or deleted account";
  return settings.AccountTypeOnly
    ? `All ${vueHelper.formatString(account.account_type.sub_type)} accounts`
    : account.name;
});

const settingRows = computed(() => {
  const settings = props.report.metadata;
  if (!settings) return [];
  return [
    {
      label: "Primary categories",
      value: categoryNames(settings.InflowCategoryIDs),
    },
    {
      label: "Secondary categories",
      value: categoryNames(settings.OutflowCategoryIDs),
    },
    {
      label: "Years",
      value: settings.AllTime
        ? "All time"
        : [...(settings.Years ?? [])].sort((a, b) => a - b).join(", "),
    },
    { label: "Account", value: accountLabel.value },
    { label: "Description filter", value: settings.Description || "None" },
  ];
});

async function save() {
  if (!hasPermission("manage_data")) {
    toastStore.createInfoToast(
      "Access denied",
      "You don't have permission to perform this action.",
    );
    return;
  }

  const { valid: isValid } = await r$.$validate();
  if (!isValid) return;

  submitting.value = true;
  try {
    const response = await sharedStore.updateRecord(
      "analytics/reports",
      props.report.id,
      { name: form.name, description: form.description },
    );
    toastStore.successResponseToast(response);
    emit("complete");
  } catch (e) {
    toastStore.errorResponseToast(e);
  } finally {
    submitting.value = false;
  }
}
</script>

<template>
  <BaseForm
    v-if="!loading"
    class="flex flex-col gap-4 p-1"
    :disabled="submitting"
    @submit="save"
  >
    <div class="flex flex-col w-full gap-1">
      <ValidationError :is-required="true" :message="r$.name.$errors[0]">
        <label>Name</label>
      </ValidationError>
      <InputText v-model="form.name" size="small" />
    </div>

    <div class="flex flex-col w-full gap-1">
      <ValidationError
        :is-required="false"
        :message="r$.description.$errors[0]"
      >
        <label>Description</label>
      </ValidationError>
      <Textarea v-model="form.description" size="small" rows="2" auto-resize />
    </div>

    <div v-if="settingRows.length" class="flex flex-col w-full gap-2">
      <span class="font-bold text-sm">Settings</span>
      <div
        v-for="row in settingRows"
        :key="row.label"
        class="flex flex-row gap-4 justify-between text-sm"
      >
        <span class="shrink-0" style="color: var(--text-secondary)">
          {{ row.label }}
        </span>
        <span class="text-right break-words min-w-0">{{ row.value }}</span>
      </div>
    </div>

    <AuditTrail
      :record-id="props.report.id"
      :events="['create', 'update']"
      :categories="['report']"
    />

    <Button
      class="main-button"
      label="Update report"
      :disabled="submitting"
      :loading="submitting"
      @click="save"
    />
  </BaseForm>
  <ShowLoading v-else :num-fields="4" />
</template>
