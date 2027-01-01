<script setup lang="ts">
import { ref } from "vue";
import UploadDropzone from "../../components/base/UploadDropzone.vue";
import { useReceiptScanStore } from "../../../services/stores/receipt_scan_store.ts";
import { useToastStore } from "../../../services/stores/toast_store.ts";

const emit = defineEmits<{
  (event: "completeStart"): void;
}>();

const scanStore = useReceiptScanStore();
const toastStore = useToastStore();

const PHOTO_TYPES = ["image/jpeg", "image/png", "image/webp"];
const MAX_BYTES = 15 * 1024 * 1024;

const photo = ref<File | null>(null);
const submitting = ref(false);
const dropzoneRef = ref<InstanceType<typeof UploadDropzone> | null>(null);
const cameraRef = ref<HTMLInputElement | null>(null);

function setPhoto(file: File | undefined) {
  if (!file) return;
  if (!PHOTO_TYPES.includes(file.type) || file.size > MAX_BYTES) {
    toastStore.createWarnToast(
      "Photo not accepted",
      "Use one JPG, PNG or WebP photo of at most 15 MB.",
    );
    return;
  }
  photo.value = file;
}

function onCamera(event: Event) {
  const input = event.target as HTMLInputElement;
  dropzoneRef.value?.clear();
  setPhoto(input.files?.[0]);
  // Lets the same photo be picked again.
  input.value = "";
}

function clear() {
  photo.value = null;
}

async function startScan() {
  if (!photo.value || submitting.value) return;

  submitting.value = true;
  try {
    await scanStore.startScan(photo.value);
    toastStore.successResponseToast({
      title: "Success",
      message: "Scan started",
    });
    emit("completeStart");
  } catch (error) {
    toastStore.errorResponseToast(error);
  } finally {
    submitting.value = false;
  }
}
</script>

<template>
  <div class="flex flex-col gap-4 p-1">
    <UploadDropzone
      ref="dropzoneRef"
      :accept="PHOTO_TYPES.join(',')"
      :files="photo ? [photo] : []"
      :max-file-size="MAX_BYTES"
      :disabled="submitting"
      :status="{ label: 'Ready', severity: 'info' }"
      hint="One JPG, PNG or WebP photo, up to 15 MB"
      @select="(e) => setPhoto(e.files[e.files.length - 1])"
      @remove="clear"
      @clear="clear"
    />

    <input
      ref="cameraRef"
      type="file"
      class="hidden"
      :accept="PHOTO_TYPES.join(',')"
      capture="environment"
      @change="onCamera"
    />
    <Button
      class="outline-button hidden! pointer-coarse:inline-flex!"
      :disabled="submitting"
      @click="cameraRef?.click()"
    >
      <div class="flex flex-row gap-2 items-center">
        <i class="pi pi-camera" />
        <span>Take photo</span>
      </div>
    </Button>

    <Button
      class="main-button"
      label="Start scan"
      :disabled="!photo || submitting"
      :loading="submitting"
      @click="startScan"
    />
  </div>
</template>
