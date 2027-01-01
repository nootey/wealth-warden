export type ReceiptScanStatus =
  "queued" | "processing" | "waiting" | "confirmed" | "rejected" | "failed";

export type ReceiptResultStatus =
  "ok" | "needs_review" | "unchecked" | "not_an_invoice" | "failed";

export interface ReceiptScanItem {
  id: number;
  name: string;
  amount: string;
  category_id: number | null;
  transaction_id: number | null;
}

// A row in the review: one transaction, made of zero or more printed items.
export interface ReceiptScanRow {
  key: number;
  item_ids: number[];
  name: string;
  amount: string | null;
  category_id: number | null;
}

export interface ReceiptScan {
  id: number;
  status: ReceiptScanStatus;
  provider_job_id: string | null;
  result_status: ReceiptResultStatus | null;
  result?: unknown;
  error: string | null;
  shop: string | null;
  receipt_date: string | null;
  amount: string | null;
  currency: string | null;
  category_id: number | null;
  transaction_id: number | null;
  auto_confirmed: boolean;
  photo_removed_at: string | null;
  created_at: string;
  items?: ReceiptScanItem[];
}

export interface ReceiptScanConfirmReq {
  account_id: number;
  shop: string;
  receipt_date: string;
  amount: string;
  currency: string;
  category_id: number | null;
  transactions: Omit<ReceiptScanRow, "key">[];
}
