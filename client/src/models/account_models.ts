export interface AccountType {
  id: number | null;
  name: string;
  type: string;
  sub_type: string;
  classification: string;
}

export interface AccountBalance {
  balance: string | null;
  market_value: string | null;
  total_balance: string | null;
}

export interface AvailableBalance {
  account_id: number;
  balance: string;
  available: string;
}

export interface VehicleValuation {
  status: "queued" | "processing" | "done" | "failed";
  error: string | null;
  market_price: string | null;
  deduction_pct: string | null;
  price: string | null;
  confidence: string | null;
  updated_at: string;
}

export interface Vehicle {
  make: string | null;
  model: string | null;
  year: number | null;
  km: number | null;
  fuel: string;
  gearbox: string;
  hp: number | null;
  notes: string | null;
  price_sync_disabled: boolean;
  last_valuation: VehicleValuation | null;
}

export interface Account {
  id: number | null;
  name: string;
  account_type: AccountType;
  balance: AccountBalance;
  currency?: string;
  is_active: boolean;
  expected_balance?: string;
  balance_projection?: string;
  opened_at?: Date | null;
  closed_at: Date | null;
  is_default?: boolean;
  credit_limit?: string | null;
  include_in_net_worth: boolean;
  vehicle?: Vehicle;
}

export interface AccountWithOpening extends Account {
  start_balance: string | null;
}

export interface AccountLookup {
  id: number;
  name: string;
  currency: string;
  closed_at: string | null;
}
