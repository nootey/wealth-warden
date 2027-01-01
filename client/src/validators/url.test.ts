import { describe, expect, it } from "vitest";
import { serviceUrl } from "./url.ts";

describe("serviceUrl", () => {
  it.each([
    ["", true],
    ["http://localhost:8080", true],
    ["http://172.17.0.1:8080/api", true],
    ["http://host.docker.internal:8080", true],
    ["localhost:8080", false],
    ["invoicr.lan", false],
    ["ftp://invoicr.lan", false],
    ["http://user:pass@invoicr.lan", false],
    ["http://invoicr.lan?key=1", false],
  ])("%s -> %s", (value, valid) => {
    expect(serviceUrl.validator(value)).toBe(valid);
  });
});
