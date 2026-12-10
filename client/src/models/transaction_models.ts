import type { Account } from "./account_models.ts";

export type TransactionType =
  | "ledger"
  | "transfer"
  | "adjustment"
  | "trade"
  | "investment_income"
  | "opening";

export function isTransactionEditable(type: TransactionType): boolean {
  return (
    type === "ledger" ||
    type === "transfer" ||
    type === "opening" ||
    type === "adjustment"
  );
}

export function isPartiallyEditable(type: TransactionType): boolean {
  return type === "adjustment" || type === "opening";
}

export function isTransactionDeletable(type: TransactionType): boolean {
  return type === "ledger" || type === "transfer" || type === "adjustment";
}

export function isBulkFieldEditable(type: TransactionType): boolean {
  return type === "ledger";
}

export function isBulkDeletable(type: TransactionType): boolean {
  return type === "ledger" || type === "adjustment";
}

export function isBulkSelectable(type: TransactionType): boolean {
  return isBulkDeletable(type) || isBulkFieldEditable(type);
}

export interface Transaction {
  id: number | null;
  account_id: number | null;
  category_id: number | null;
  category: Category | null;
  direction: string;
  amount: string | null;
  txn_date: Date | null;
  description: string | null;
  account: Account;
  deleted_at: Date | null;
  created_at?: Date;
  updated_at?: Date;
  transaction_type: TransactionType;
}

export interface BulkTransactionRow {
  direction: string;
  amount: string | null;
  category: Category | null;
  description: string | null;
  idempotency_key: string;
}

export interface Transfer {
  id?: number | null;
  source_id: number | null;
  destination_id: number | null;
  amount: string | null;
  notes: string | null;
  deleted_at: Date | null;
  created_at?: Date | null;
  updated_at?: Date | null;
  from: Transaction | null;
  to: Transaction | null;
}

export interface TransactionBatchTotals {
  count: number;
  income: string;
  expenses: string;
}

export interface Category {
  id?: number | null;
  name: string;
  display_name: string;
  classification: string;
  necessity: "need" | "want" | null;
  parent_id: number | null;
  is_default: boolean;
  deleted_at: Date | null;
}

export interface CategoryGroup {
  id?: number | null;
  name: string;
  classification: string;
  description: string | null;
  categories?: Category[];
}

export interface CategoryOrGroup {
  id: number;
  name: string;
  is_group: boolean;
  classification: string;
  category_ids: number[];
}

export interface TemplateSummary {
  monthly_expense: string;
  monthly_income: string;
  this_month_expense: string;
  this_month_income: string;
  monthly_transfer: string;
  this_month_transfer: string;
  current_income: string;
  current_expense: string;
  projected_net: string;
}

export type TemplateState =
  "active" | "paused" | "completed" | "expired" | "executed";

export type TemplateScheduleType = "recurring" | "once";

export interface TransactionTemplate {
  id: number | null;
  name: string;
  template_type: string;
  schedule_type: TemplateScheduleType;
  account_id: number | null;
  to_account_id?: number | null;
  category_id: number | null;
  direction: string;
  amount: string | null;
  period: string;
  frequency: string;
  next_run_at: Date | null;
  last_run_at?: Date | null;
  run_count?: number;
  end_date?: Date | null;
  max_runs?: number | null;
  is_active: boolean;
  state?: TemplateState;
  category: Category | null;
  account: Account;
  to_account?: Account | null;
}
