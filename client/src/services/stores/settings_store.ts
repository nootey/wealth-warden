import { defineStore } from "pinia";
import apiClient from "../api/api_client.ts";
import type { ReceiptScanSettings } from "../../models/settings_models.ts";

export const useSettingsStore = defineStore("settings", {
  state: () => ({
    apiPrefix: "settings",
    defaultCurrency: "EUR",
  }),
  actions: {
    async getGeneralSettings() {
      return await apiClient.get(`${this.apiPrefix}`);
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
    async getReceiptScanSettings(): Promise<ReceiptScanSettings> {
      const res = await apiClient.get(`${this.apiPrefix}/receipt-scanning`);
      return res.data;
    },
    async updateReceiptScanSettings(settings: object) {
      const res = await apiClient.put(
        `${this.apiPrefix}/receipt-scanning`,
        settings,
      );
      return res.data;
    },
    async updateReceiptScanUrl(url: string) {
      const res = await apiClient.put(
        `${this.apiPrefix}/receipt-scanning/url`,
        { url },
      );
      return res.data;
    },
    async testReceiptScanConnection(url: string | null, apiKey: string | null) {
      const res = await apiClient.post(
        `${this.apiPrefix}/receipt-scanning/test`,
        { url, api_key: apiKey },
      );
      return res.data;
    },
  },
});
