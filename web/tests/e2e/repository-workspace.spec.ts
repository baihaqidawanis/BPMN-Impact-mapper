import { expect, test } from "@playwright/test";
import { suggestedFolder, workspaceProblem } from "../../src/lib/repositories";

test("suggested folders keep the archive name within the accepted characters", () => {
  expect(suggestedFolder("Simple-Cuti-frontend-main.zip")).toBe("Simple-Cuti-frontend-main");
  expect(suggestedFolder("my backend (v2).ZIP")).toBe("my-backend-v2");
  expect(suggestedFolder(".zip")).toBe("repository");
});

test("a workspace needs one distinct, non-nested folder per archive", () => {
  expect(workspaceProblem(["frontend", "backend"])).toBe("");
  expect(workspaceProblem(["apps/web", "/backend/"])).toBe("");
  expect(workspaceProblem(["frontend", " "])).toContain("Name a folder");
  expect(workspaceProblem(["frontend", "Frontend"])).toContain("overlap");
  expect(workspaceProblem(["apps", "apps/web"])).toContain("overlap");
  expect(workspaceProblem(["../x", "backend"])).toContain("may contain only");
  expect(workspaceProblem(["my app", "backend"])).toContain("may contain only");
});
