import { defineStore } from "pinia";
import apiClient from "../api/api_client.ts";
import type {
  ReceiptScanningProvider,
  ReceiptScanSettings,
  VehicleValuationProvider,
  VehicleValuationSettings,
} from "../../models/settings_models.ts";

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
    async testReceiptScanConnection(apiKey: string | null) {
      const res = await apiClient.post(
        `${this.apiPrefix}/receipt-scanning/test`,
        { api_key: apiKey },
      );
      return res.data;
    },
    async getVehicleValuationSettings(): Promise<VehicleValuationSettings> {
      const res = await apiClient.get(`${this.apiPrefix}/vehicle-valuations`);
      return res.data;
    },
    async updateVehicleValuationSettings(settings: object) {
      const res = await apiClient.put(
        `${this.apiPrefix}/vehicle-valuations`,
        settings,
      );
      return res.data;
    },
    async updateVehicleValuationProvider(
      provider: VehicleValuationProvider,
      url: string,
    ) {
      const res = await apiClient.put(
        `${this.apiPrefix}/vehicle-valuations/provider`,
        { provider, url },
      );
      return res.data;
    },
    async testVehicleValuationConnection(apiKey: string | null) {
      const res = await apiClient.post(
        `${this.apiPrefix}/vehicle-valuations/test`,
        { api_key: apiKey },
      );
      return res.data;
    },
  },
});
