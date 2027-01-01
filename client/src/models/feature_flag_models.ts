import type { UserLookup } from "./user_models.ts";

export type FeatureKey =
  "allow_signups" | "receipt_scanning" | "vehicle_valuations";

export type FeatureFlagMode = "off" | "on" | "users";

export interface FeatureFlag {
  key: FeatureKey;
  description: string;
  mode: FeatureFlagMode;
  users: UserLookup[] | null;
}
