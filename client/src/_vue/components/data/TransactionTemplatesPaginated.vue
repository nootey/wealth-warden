<script setup lang="ts">
import { useSharedStore } from "../../../services/stores/shared_store.ts";
import { useToastStore } from "../../../services/stores/toast_store.ts";
import { usePermissions } from "../../../utils/use_permissions.ts";
import { useCursorPager } from "../../../utils/use_cursor_pager.ts";
import { computed, onMounted, provide, ref, watch } from "vue";
import type { TransactionTemplate } from "../../../models/transaction_models.ts";
import filterHelper from "../../../utils/filter_helper.ts";
import type { Column } from "../../../services/filter_registry.ts";
import dateHelper from "../../../utils/date_helper.ts";
import CustomPaginator from "../base/CustomPaginator.vue";
import LoadingSpinner from "../base/LoadingSpinner.vue";
import ColumnHeader from "../base/ColumnHeader.vue";
import TransactionTemplateForm from "../forms/TransactionTemplateForm.vue";
import vueHelper from "../../../utils/vue_helper.ts";
import { useChartColors } from "../../../style/theme/chartColors.ts";

const emit = defineEmits<{
  (event: "refreshTemplateCount"): void;
}>();

const sharedStore = useSharedStore();
const toastStore = useToastStore();
const { hasPermission } = usePermissions();

const { colors } = useChartColors();

const apiPrefix = "transactions/templates";

const tabOptions = [
  { label: "Transactions", value: "transaction" },
  { label: "Transfers", value: "transfer" },
];
const activeTab = ref<"transaction" | "transfer">("transaction");
const includeInactive = ref(false);

onMounted(async () => {
  await getData();
});

watch(activeTab, async () => {
  pager.reset();
  sort.value = { field: "next_run_at", order: 1 };
  await getData();
});

watch(includeInactive, async () => {
  pager.reset();
  await getData();
});

const loadingRecords = ref(true);
const records = ref<TransactionTemplate[]>([]);
const createModal = ref(false);
const updateModal = ref(false);
const updateRecordID = ref(null);

const params = computed(() => {
  return {
    rowsPerPage: paginator.value.rowsPerPage,
    sort: sort.value,
    filters: null,
    template_type: activeTab.value,
    include_inactive: includeInactive.value,
  };
});
const rows = ref([10, 25]);
const default_rows = ref(rows.value[0]);
const pager = useCursorPager(default_rows.value!);
const paginator = pager.paginator;
const sort = ref({ field: "next_run_at", order: 1 });

const activeColumns = computed<Column[]>(() => {
  if (activeTab.value === "transfer") {
    return [
      { field: "name", header: "Name" },
      { field: "account", header: "From" },
      { field: "to_account", header: "To" },
      { field: "amount", header: "Amount" },
      { field: "frequency", header: "Frequency", hideOnMobile: true },
      { field: "next_run_at", header: "Next run", hideOnMobile: true },
    ];
  }
  return [
    { field: "name", header: "Name" },
    { field: "account", header: "Account", hideOnMobile: true },
    { field: "category", header: "Category" },
    { field: "amount", header: "Amount" },
    { field: "frequency", header: "Frequency", hideOnMobile: true },
    { field: "next_run_at", header: "Next run", hideOnMobile: true },
  ];
});

async function getData() {
  loadingRecords.value = true;

  try {
    let paginationResponse = await sharedStore.getRecordsPaginated(
      apiPrefix,
      { ...params.value },
      pager.cursor.value,
    );
    records.value = paginationResponse.data;
    pager.update(paginationResponse, records.value.length);
    loadingRecords.value = false;
  } catch (error) {
    toastStore.errorResponseToast(error);
  }
}

async function onPage(event: any) {
  if (pager.goTo(event.page, event.rows)) await getData();
}

function refresh() {
  getData();
}

function manipulateDialog(modal: string, value: any) {
  switch (modal) {
    case "addTemplate": {
      if (!hasPermission("manage_data")) {
        toastStore.createInfoToast(
          "Access denied",
          "You don't have permission to perform this action.",
        );
        return;
      }
      createModal.value = value;
      break;
    }
    case "updateTemplate": {
      if (!hasPermission("manage_data")) {
        toastStore.createInfoToast(
          "Access denied",
          "You don't have permission to perform this action.",
        );
        return;
      }
      updateModal.value = true;
      updateRecordID.value = value;
      break;
    }
    default: {
      break;
    }
  }
}

async function handleEmit(emitType: any, data?: any) {
  switch (emitType) {
    case "completeOperation": {
      createModal.value = false;
      updateModal.value = false;
      await getData();
      emit("refreshTemplateCount");
      break;
    }
    case "completeDelete": {
      createModal.value = false;
      updateModal.value = false;
      await getData();
      emit("refreshTemplateCount");
      break;
    }
    case "refreshList": {
      await getData();
      emit("refreshTemplateCount");
      break;
    }
    case "updateTemplate": {
      updateModal.value = true;
      updateRecordID.value = data;
      break;
    }
    default: {
      break;
    }
  }
}

function switchSort(column: string) {
  if (sort.value.field === column) {
    sort.value.order = filterHelper.toggleSort(sort.value.order);
  } else {
    sort.value.order = 1;
  }
  sort.value.field = column;
  pager.reset();
  getData();
}

provide("switchSort", switchSort);

defineExpose({ refresh });
</script>

<template>
  <Dialog
    v-model:visible="createModal"
    class="rounded-dialog"
    :breakpoints="{ '501px': '90vw' }"
    :modal="true"
    :style="{ width: '500px' }"
    header="Add template"
  >
    <TransactionTemplateForm
      mode="create"
      :template-type="activeTab"
      @complete-operation="handleEmit('completeOperation')"
    />
  </Dialog>

  <Dialog
    v-model:visible="updateModal"
    position="right"
    class="rounded-dialog"
    :breakpoints="{ '501px': '90vw' }"
    :modal="true"
    :style="{ width: '500px' }"
    header="Template details"
  >
    <TransactionTemplateForm
      mode="update"
      :record-id="updateRecordID"
      @complete-operation="handleEmit('completeOperation')"
      @complete-delete="handleEmit('completeDelete')"
      @refresh-list="handleEmit('refreshList')"
    />
  </Dialog>

  <div
    class="flex flex-col justify-center w-full gap-4"
    style="max-width: 1000px"
  >
    <div
      class="flex flex-row justify-between items-center text-center gap-2 w-full"
    >
      <SelectButton
        v-model="activeTab"
        :options="tabOptions"
        option-label="label"
        option-value="value"
        :allow-empty="false"
        size="small"
      />
      <div class="flex items-center gap-1 ml-auto">
        <ToggleSwitch
          v-model="includeInactive"
          input-id="templates-include-inactive"
          class="scale-75"
        />
        <label
          for="templates-include-inactive"
          class="text-xs text-muted whitespace-nowrap"
        >
          Show inactive
        </label>
      </div>
      <Button
        class="main-button"
        @click="manipulateDialog('addTemplate', true)"
      >
        <div class="flex flex-row gap-1 items-center">
          <i class="pi pi-plus" />
          <span> New </span>
          <span class="mobile-hide"> Template </span>
        </div>
      </Button>
    </div>

    <div
      class="flex items-center gap-2 px-2"
      style="color: var(--text-secondary)"
    >
      <i class="pi pi-info-circle text-xs" />
      <span class="text-xs">
        Monthly templates with fewer than 6 remaining occurrences are treated as
        one-time projections.
      </span>
    </div>

    <div class="flex flex-row gap-2 w-full">
      <DataTable
        class="w-full enhanced-table"
        size="small"
        data-key="id"
        :loading="loadingRecords"
        :value="records"
        scrollable
        :row-class="vueHelper.isActiveRowClass"
        scroll-direction="both"
      >
        <template #empty>
          <div style="padding: 10px">No records found.</div>
        </template>
        <template #loading>
          <LoadingSpinner />
        </template>
        <template #footer>
          <CustomPaginator
            :paginator="paginator"
            :rows="rows"
            @on-page="onPage"
          />
        </template>

        <Column
          v-for="col of activeColumns"
          :key="col.field"
          :field="col.field"
          :header-class="col.hideOnMobile ? 'mobile-hide ' : ''"
          :body-class="col.hideOnMobile ? 'mobile-hide ' : ''"
        >
          <template #header>
            <ColumnHeader
              :header="col.header"
              :field="col.field"
              :sortable="true"
              :sort="sort"
            />
          </template>
          <template #body="{ data }">
            <template
              v-if="col.field === 'next_run_at' || col.field === 'end_date'"
            >
              {{ dateHelper.formatDate(data[col.field], false) }}
            </template>
            <template v-else-if="col.field === 'name'">
              <span
                class="hover"
                @click="handleEmit('updateTemplate', data.id)"
              >
                {{ data[col.field] }}
              </span>
            </template>
            <template
              v-else-if="col.field === 'account' || col.field === 'to_account'"
            >
              <span v-tooltip.top="data[col.field]?.name" class="truncate-text">
                {{ data[col.field]?.name }}
              </span>
            </template>
            <template v-else-if="col.field === 'amount'">
              <span
                class="font-medium tabular-nums whitespace-nowrap"
                :style="{
                  color: data.direction === 'income' ? colors.pos : undefined,
                }"
              >
                {{ data.direction === "income" ? "+" : ""
                }}{{
                  vueHelper.displayAsCurrency(
                    data.direction == "expense"
                      ? data.amount * -1
                      : data.amount,
                  )
                }}
              </span>
            </template>
            <template v-else-if="col.field === 'category'">
              {{ data[col.field]?.display_name }}
            </template>
            <template
              v-else-if="
                col.field === 'frequency' && data.schedule_type === 'once'
              "
            >
              Once
            </template>
            <template
              v-else-if="col.field === 'direction' || col.field === 'frequency'"
            >
              {{ vueHelper.capitalize(data[col.field]) }}
            </template>
            <template v-else>
              {{ data[col.field] }}
            </template>
          </template>
        </Column>
      </DataTable>
    </div>
  </div>
</template>

<style scoped>
.hover {
  font-weight: bold;
}
.hover:hover {
  cursor: pointer;
  text-decoration: underline;
}
</style>
