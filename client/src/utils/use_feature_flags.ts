import { useAuthStore } from "../services/stores/auth_store.ts";
import type { FeatureKey } from "../models/feature_flag_models.ts";

export function useFeatureFlags() {
  const auth = useAuthStore();

  const hasFeature = (key: FeatureKey) =>
    auth.user?.features?.includes(key) ?? false;

  return { hasFeature };
}
