<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import vueHelper from "../../../utils/vue_helper.ts";
import dateHelper from "../../../utils/date_helper.ts";
import { useCursorPager } from "../../../utils/use_cursor_pager.ts";
import { useSharedStore } from "../../../services/stores/shared_store.ts";
import { useToastStore } from "../../../services/stores/toast_store.ts";
import { useWsStore } from "../../../services/stores/ws_store.ts";
import { useReceiptScanStore } from "../../../services/stores/receipt_scan_store.ts";
import CustomPaginator from "../base/CustomPaginator.vue";
import DisplayStatus from "../base/DisplayStatus.vue";
import LoadingSpinner from "../base/LoadingSpinner.vue";
import ReceiptScanDetail from "../../features/receipts/ReceiptScanDetail.vue";
import type { ReceiptScan } from "../../../models/receipt_scan_models.ts";

const emit = defineEmits<{
  (event: "transactionsChanged"): void;
}>();

const sharedStore = useSharedStore();
const toastStore = useToastStore();
const wsStore = useWsStore();
const scanStore = useReceiptScanStore();

const loading = ref(false);
const records = ref<ReceiptScan[]>([]);
const selectedId = ref<number | null>(null);
const detailVisible = computed({
  get: () => selectedId.value !== null,
  set: (visible) => {
    if (!visible) selectedId.value = null;
  },
});

const rows = ref([10, 25, 50, 100]);
const pager = useCursorPager(10);
const paginator = pager.paginator;

let unsubscribe: (() => void) | null = null;

onMounted(async () => {
  unsubscribe = wsStore.on("receipt_scan.updated", () => getData());
  loading.value = true;
  await getData();
  loading.value = false;
});

onBeforeUnmount(() => unsubscribe?.());

async function getData() {
  try {
    const page = await sharedStore.getRecordsPaginated(
      scanStore.apiPrefix,
      { rowsPerPage: paginator.value.rowsPerPage },
      pager.cursor.value,
    );
    records.value = page.data;
    pager.update(page, records.value.length);
  } catch (e) {
    toastStore.errorResponseToast(e);
  }
}

async function onPage(event: { page: number; rows: number }) {
  if (pager.goTo(event.page, event.rows)) await getData();
}

async function onChanged(transactionsChanged: boolean) {
  selectedId.value = null;
  await getData();
  if (transactionsChanged) emit("transactionsChanged");
}
</script>

<template>
  <Dialog
    v-model:visible="detailVisible"
    class="rounded-dialog"
    :breakpoints="{ '901px': '95vw' }"
    :modal="true"
    :style="{ width: '900px' }"
    header="Receipt scan"
  >
    <ReceiptScanDetail
      v-if="selectedId !== null"
      :scan-id="selectedId"
      @changed="onChanged"
    />
  </Dialog>

  <DataTable
    data-key="id"
    class="w-full enhanced-table"
    :loading="loading"
    :value="records"
    row-hover
    :row-class="() => 'cursor-pointer'"
    @row-click="(e) => (selectedId = e.data.id)"
  >
    <template #empty>
      <div class="p-2.5">No scans found.</div>
    </template>
    <template #loading>
      <LoadingSpinner />
    </template>
    <template #footer>
      <CustomPaginator :paginator="paginator" :rows="rows" @on-page="onPage" />
    </template>

    <Column header="Shop">
      <template #body="{ data }">
        <span class="font-medium">{{ data.shop || `Scan ${data.id}` }}</span>
      </template>
    </Column>
    <Column header="Amount">
      <template #body="{ data }">
        <span class="tabular-nums whitespace-nowrap">
          {{
            data.currency
              ? vueHelper.displayAsCurrency(data.amount, data.currency)
              : data.amount
          }}
        </span>
      </template>
    </Column>
    <Column
      header="Receipt date"
      header-class="mobile-hide"
      body-class="mobile-hide"
    >
      <template #body="{ data }">
        {{ data.receipt_date?.slice(0, 10) }}
      </template>
    </Column>
    <Column
      header="Scanned"
      header-class="mobile-hide"
      body-class="mobile-hide"
    >
      <template #body="{ data }">
        {{ dateHelper.formatDate(data.created_at, true) }}
      </template>
    </Column>
    <Column header="Status">
      <template #body="{ data }">
        <DisplayStatus :status="data.status" />
      </template>
    </Column>
  </DataTable>
</template>
