import { defineStore } from "pinia";
import type { ReceiptScanningProvider } from "../../models/settings_models.ts";
import apiClient from "../api/api_client.ts";

export const useSettingsStore = defineStore("settings", {
  state: () => ({
    apiPrefix: "settings",
    defaultCurrency: "EUR",
  }),
  actions: {
    async getGeneralSettings() {
      return await apiClient.get(`${this.apiPrefix}`);
    },
    async updateGeneralSettings(settings: object) {
      return await apiClient.put(`${this.apiPrefix}`, settings);
    },
    async getUserSettings() {
      return await apiClient.get(`${this.apiPrefix}/users`);
    },
    async getAvailableTimezones() {
      return await apiClient.get(`${this.apiPrefix}/timezones`);
    },
    async getAvailableCurrencies() {
      return await apiClient.get(`${this.apiPrefix}/currencies`);
    },
    async updatePreferenceSettings(settings: object) {
      return await apiClient.put(
        `${this.apiPrefix}/users/preferences`,
        settings,
      );
    },
    async updateProfileSettings(settings: object) {
      return await apiClient.put(`${this.apiPrefix}/users/profile`, settings);
    },
    async updateReceiptScanProvider(
      provider: ReceiptScanningProvider,
      url: string,
    ) {
      const res = await apiClient.put(
        `${this.apiPrefix}/receipt-scanning/provider`,
        { provider, url },
      );
      return res.data;
    },
  },
});
