import { defineStore } from "pinia";
import apiClient from "../api/api_client.ts";
import type {
  ReceiptScan,
  ReceiptScanConfirmReq,
} from "../../models/receipt_scan_models.ts";

export const useReceiptScanStore = defineStore("receipt_scan", {
  state: () => ({
    apiPrefix: "receipt-scans",
  }),
  actions: {
    async getScan(id: number): Promise<ReceiptScan> {
      const res = await apiClient.get(`${this.apiPrefix}/${id}`);
      return res.data;
    },
    async getPhoto(id: number): Promise<Blob> {
      const res = await apiClient.get(`${this.apiPrefix}/${id}/photo`, {
        responseType: "blob",
      });
      return res.data;
    },
    async startScan(photo: File): Promise<{ id: number }> {
      const form = new FormData();
      form.append("photo", photo);
      const res = await apiClient.post(this.apiPrefix, form);
      return res.data;
    },
    async confirmScan(id: number, req: ReceiptScanConfirmReq) {
      const res = await apiClient.post(`${this.apiPrefix}/${id}/confirm`, req);
      return res.data;
    },
    async rejectScan(id: number) {
      const res = await apiClient.post(`${this.apiPrefix}/${id}/reject`);
      return res.data;
    },
    async deleteScan(id: number, deleteTransactions: boolean) {
      const res = await apiClient.delete(`${this.apiPrefix}/${id}`, {
        params: { delete_transactions: deleteTransactions },
      });
      return res.data;
    },
    async retryScan(id: number) {
      const res = await apiClient.post(`${this.apiPrefix}/${id}/retry`);
      return res.data;
    },
  },
});
