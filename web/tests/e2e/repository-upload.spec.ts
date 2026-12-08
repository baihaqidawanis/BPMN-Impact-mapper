import { expect, test } from "@playwright/test";

function crc32(data: Buffer): number {
  let crc = ~0;
  for (const byte of data) {
    crc ^= byte;
    for (let k = 0; k < 8; k++) crc = (crc >>> 1) ^ (0xedb88320 & -(crc & 1));
  }
  return ~crc >>> 0;
}

// zip builds a stored (uncompressed) ZIP archive, enough for the upload endpoint.
function zip(files: Record<string, string>): Buffer {
  const parts: Buffer[] = [];
  const directory: Buffer[] = [];
  let offset = 0;
  for (const [name, text] of Object.entries(files)) {
    const fileName = Buffer.from(name, "utf8");
    const data = Buffer.from(text, "utf8");
    const crc = crc32(data);
    const local = Buffer.alloc(30);
    local.writeUInt32LE(0x04034b50, 0);
    local.writeUInt16LE(20, 4);
    local.writeUInt16LE(0x0800, 6);
    local.writeUInt32LE(crc, 14);
    local.writeUInt32LE(data.length, 18);
    local.writeUInt32LE(data.length, 22);
    local.writeUInt16LE(fileName.length, 26);
    parts.push(local, fileName, data);
    const central = Buffer.alloc(46);
    central.writeUInt32LE(0x02014b50, 0);
    central.writeUInt16LE(20, 4);
    central.writeUInt16LE(20, 6);
    central.writeUInt16LE(0x0800, 8);
    central.writeUInt32LE(crc, 16);
    central.writeUInt32LE(data.length, 20);
    central.writeUInt32LE(data.length, 24);
    central.writeUInt16LE(fileName.length, 28);
    central.writeUInt32LE(offset, 42);
    directory.push(central, fileName);
    offset += local.length + fileName.length + data.length;
  }
  const listing = Buffer.concat(directory);
  const end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0);
  end.writeUInt16LE(Object.keys(files).length, 8);
  end.writeUInt16LE(Object.keys(files).length, 10);
  end.writeUInt32LE(listing.length, 12);
  end.writeUInt32LE(offset, 16);
  return Buffer.concat([...parts, listing, end]);
}

test("separate frontend and backend archives upload as one workspace snapshot", async ({ page }) => {
  await page.goto("/?view=analysis");
  const archives = page.locator('input[type="file"][accept=".zip,application/zip"]');
  await archives.setInputFiles([
    { name: "shop-fe-main.zip", mimeType: "application/zip", buffer: zip({ "shop-fe-main/app.tsx": "export const app = 1\n" }) },
    { name: "shop-be-main.zip", mimeType: "application/zip", buffer: zip({ "shop-be-main/main.go": "package main\n" }) },
  ]);
  const workspace = page.getByRole("group", { name: "Repositories of one workspace" });
  const frontend = workspace.getByLabel("shop-fe-main.zip → folder");
  const backend = workspace.getByLabel("shop-be-main.zip → folder");
  await expect(frontend).toHaveValue("shop-fe-main");
  await frontend.fill("frontend");
  await backend.fill("Frontend");
  await workspace.getByRole("button", { name: "Upload as one workspace" }).click();
  await expect(page.getByRole("status").filter({ hasText: "overlap" })).toBeVisible();

  await backend.fill("backend");
  await workspace.screenshot({ path: "test-results/repository-workspace-folders.png" });
  await workspace.getByRole("button", { name: "Upload as one workspace" }).click();
  await expect(page.getByRole("status").filter({ hasText: "shop-be-main + shop-fe-main · 2 files · backend/, frontend/" })).toBeVisible();
  await expect(workspace).toHaveCount(0);
  await expect(page.locator('input[name="repo_path"]')).toHaveValue(/[\\/][0-9a-f]{16}[\\/]src$/);
  await page.screenshot({ path: "test-results/repository-workspace.png", fullPage: true });
});
