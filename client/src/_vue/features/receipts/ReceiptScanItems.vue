<script setup lang="ts">
import { computed, ref } from "vue";
import Decimal from "decimal.js";
import { useRegle } from "@regle/core";
import { maxLength, required } from "@regle/rules";
import {
  decimalMax,
  decimalMin,
  decimalValid,
} from "../../../validators/currency.ts";
import vueHelper from "../../../utils/vue_helper.ts";
import { useSettingsStore } from "../../../services/stores/settings_store.ts";
import AmountInput from "../../components/base/AmountInput.vue";
import ValidationError from "../../components/validation/ValidationError.vue";
import type { ReceiptScanRow } from "../../../models/receipt_scan_models.ts";
import type { Category } from "../../../models/transaction_models.ts";

const props = defineProps<{
  total: string | null;
  currency: string | null;
  shop: string;
  categories: Category[];
  defaultCategoryId: number | null;
  disabled: boolean;
}>();

const emit = defineEmits<{
  (event: "useAsTotal", total: string): void;
}>();

const rows = defineModel<ReceiptScanRow[]>({ required: true });

const settingsStore = useSettingsStore();
const selected = ref<number[]>([]);
const record = computed(() => ({ rows: rows.value }));

const { r$ } = useRegle(record, {
  rows: {
    $each: {
      name: { required, maxLength: maxLength(255) },
      amount: {
        required,
        decimalValid,
        decimalMin: decimalMin("0.01"),
        decimalMax: decimalMax(1_000_000_000),
      },
    },
  },
});

const sum = computed(() =>
  rows.value.reduce(
    (total, row) => total.plus(row.amount ?? 0),
    new Decimal(0),
  ),
);
const difference = computed(() =>
  new Decimal(props.total ?? 0).minus(sum.value),
);
const hasDiscount = computed(() =>
  rows.value.some((row) => new Decimal(row.amount ?? 0).isNegative()),
);
const canMergeByCategory = computed(() => {
  const ids = rows.value.map((r) => r.category_id).filter((id) => id !== null);
  return new Set(ids).size < ids.length;
});

function setAmount(row: ReceiptScanRow, value: number | null | undefined) {
  row.amount = value == null ? null : new Decimal(value).toFixed(2);
}

function merge(parts: ReceiptScanRow[]): ReceiptScanRow {
  return {
    ...parts[0],
    item_ids: parts.flatMap((p) => p.item_ids),
    name: parts
      .map((p) => p.name)
      .filter(Boolean)
      .join(", ")
      .slice(0, 255),
    amount: parts
      .reduce((total, p) => total.plus(p.amount ?? 0), new Decimal(0))
      .toFixed(2),
    category_id: parts.find((p) => p.category_id !== null)?.category_id ?? null,
  };
}

function replaceRows(next: ReceiptScanRow[]) {
  selected.value = [];
  rows.value = next;
  r$.$reset();
}

function mergeSelected() {
  const parts = rows.value.filter((r) => selected.value.includes(r.key));
  if (parts.length < 2) return;
  const merged = merge(parts);
  replaceRows(
    rows.value.flatMap((r) => {
      if (r === parts[0]) return [merged];
      return parts.includes(r) ? [] : [r];
    }),
  );
}

function mergeByCategory() {
  const groups = new Map<string, ReceiptScanRow[]>();
  for (const row of rows.value) {
    // Items without a category have nothing in common, so they stay apart.
    const group = row.category_id === null ? `row-${row.key}` : row.category_id;
    groups.set(`${group}`, [...(groups.get(`${group}`) ?? []), row]);
  }
  replaceRows(
    [...groups.values()].map((g) => (g.length > 1 ? merge(g) : g[0])),
  );
}

function addRow() {
  const first = rows.value.length === 0;
  rows.value = [
    ...rows.value,
    {
      key: Math.max(0, ...rows.value.map((r) => r.key)) + 1,
      item_ids: [],
      name: first ? props.shop : "",
      amount:
        difference.value.isPositive() && !difference.value.isZero()
          ? difference.value.toFixed(2)
          : null,
      category_id: first ? props.defaultCategoryId : null,
    },
  ];
}

function removeRow(row: ReceiptScanRow) {
  replaceRows(rows.value.filter((r) => r !== row));
}

defineExpose({
  validate: async () =>
    rows.value.length === 0 ||
    ((await r$.$validate()).valid && difference.value.isZero()),
});
</script>

<template>
  <div class="flex flex-col gap-3">
    <div
      v-if="rows.length > 0"
      class="flex flex-row flex-wrap items-center justify-between gap-2"
    >
      <label>Items</label>
      <div class="flex flex-row gap-2">
        <Button
          v-if="selected.length > 1"
          class="outline-button"
          size="small"
          :label="`Merge ${selected.length}`"
          :disabled="disabled"
          @click="mergeSelected"
        />
        <Button
          v-if="canMergeByCategory"
          class="outline-button"
          size="small"
          label="Merge by category"
          :disabled="disabled"
          @click="mergeByCategory"
        />
      </div>
    </div>

    <div
      v-for="(row, i) in rows"
      :key="row.key"
      class="flex flex-row items-start gap-3 rounded-xl border border-line p-3"
    >
      <Checkbox
        v-if="rows.length > 1"
        v-model="selected"
        :value="row.key"
        :disabled="disabled"
        :aria-label="`Select ${row.name}`"
        class="mt-2"
      />
      <div class="flex flex-col gap-2 flex-1 min-w-0">
        <ValidationError :message="r$.rows.$each[i]?.name.$errors[0]" />
        <InputText
          v-model="row.name"
          size="small"
          placeholder="Item"
          aria-label="Item"
          :disabled="disabled"
        />
        <ValidationError :message="r$.rows.$each[i]?.amount.$errors[0]" />
        <div class="grid grid-cols-5 gap-2">
          <div class="col-span-2 min-w-0">
            <AmountInput
              :model-value="row.amount === null ? null : Number(row.amount)"
              size="small"
              fluid
              :min-fraction-digits="2"
              :max-fraction-digits="2"
              :locale="
                vueHelper.getCurrencyLocale(settingsStore.defaultCurrency)
              "
              :disabled="disabled"
              @update:model-value="(v) => setAmount(row, v)"
            />
          </div>
          <Select
            v-model="row.category_id"
            class="col-span-3 min-w-0"
            :options="categories"
            option-label="display_name"
            option-value="id"
            filter
            show-clear
            size="small"
            placeholder="Select category"
            :disabled="disabled"
          />
        </div>
      </div>
      <button
        type="button"
        class="mt-2 text-muted hover:text-ink cursor-pointer"
        :aria-label="`Remove ${row.name}`"
        :disabled="disabled"
        @click="removeRow(row)"
      >
        <i class="pi pi-times text-sm" />
      </button>
    </div>

    <span v-if="hasDiscount" class="text-sm text-loss">
      Merge the discount with an item. A transaction cannot be negative.
    </span>
    <div
      v-if="rows.length > 0 && !difference.isZero()"
      class="flex flex-row items-center justify-between gap-2 text-sm text-loss"
    >
      <span>
        The items add up to
        {{
          vueHelper.displayAsCurrency(sum.toFixed(2), currency ?? undefined)
        }}, not the total.
      </span>
      <Button
        class="outline-button shrink-0"
        size="small"
        label="Use as total"
        :disabled="disabled || !sum.isPositive()"
        @click="emit('useAsTotal', sum.toFixed(2))"
      />
    </div>

    <button
      type="button"
      class="self-start text-sm text-muted hover:text-ink cursor-pointer"
      :disabled="disabled"
      @click="addRow"
    >
      {{ rows.length > 0 ? "Add item" : "Split into items" }}
    </button>
  </div>
</template>
