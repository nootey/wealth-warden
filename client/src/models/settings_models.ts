export type Accent = "babyblue" | "blurple" | "amber" | "green";

export const ACCENT_OPTIONS: { value: Accent; label: string }[] = [
  { value: "babyblue", label: "Baby Blue" },
  { value: "blurple", label: "Blurple" },
  { value: "amber", label: "Amber" },
  { value: "green", label: "Green" },
];

export type UserSettings = {
  language: string;
  timezone: string;
  theme: string;
  accent: string;
  default_currency: string;
  default_sheet_separator: string;
};

export type ReceiptScanSettings = {
  available: boolean;
  url_set: boolean;
  enabled: boolean;
  has_api_key: boolean;
  account_id: number | null;
  auto_confirm: boolean;
  retention_days: number;
};

export type ReceiptScanningProvider = "invoicr";

export type VehicleValuationSettings = {
  available: boolean;
  url_set: boolean;
  enabled: boolean;
  has_api_key: boolean;
  deduction_pct: string;
};

export type VehicleValuationProvider = "car-price-estimator";

export type GeneralSettings = {
  receipt_scanning_provider: ReceiptScanningProvider;
  receipt_scanning_provider_url: string | null;
  vehicle_valuation_provider: VehicleValuationProvider;
  vehicle_valuation_provider_url: string | null;
  default_locale: string;
  default_timezone: string;
  support_email: string | null;
  max_user_accounts: number;
};

export interface TimezoneInfo {
  value: string;
  label: string;
  offset: number;
  displayName: string;
}

export interface LanguageInfo {
  value: string;
  label: string;
}

export interface CurrencyInfo {
  value: string;
  label: string;
}
