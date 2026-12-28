import { defineStore } from "pinia";
import apiClient from "../api/api_client.ts";
import type {
  FeatureFlag,
  FeatureFlagMode,
} from "../../models/feature_flag_models.ts";

export const useBackofficeStore = defineStore("backoffice", {
  state: () => ({
    apiPrefix: "backoffice",
  }),
  getters: {},
  actions: {
    async getFeatureFlags(): Promise<FeatureFlag[]> {
      const response = await apiClient.get(`${this.apiPrefix}/features`);
      return response.data ?? [];
    },
    async updateFeatureFlag(
      key: string,
      payload: { mode: FeatureFlagMode; user_ids: number[] },
    ) {
      return await apiClient.put(`${this.apiPrefix}/features/${key}`, payload);
    },
    async backFillAssetCashflow() {
      const response = await apiClient.post(
        `${this.apiPrefix}/backfill/asset-cash-flows`,
      );
      return response.data;
    },
    async correctFeeAccounting() {
      const response = await apiClient.post(
        `${this.apiPrefix}/correct/fee-accounting`,
      );
      return response.data;
    },
    async backfillIncomeExchangeRates() {
      const response = await apiClient.post(
        `${this.apiPrefix}/backfill/income-fx-rates`,
      );
      return response.data;
    },
    async migrateZeroCostTrades() {
      const response = await apiClient.post(
        `${this.apiPrefix}/migrate/zero-cost-trades`,
      );
      return response.data;
    },
  },
});
