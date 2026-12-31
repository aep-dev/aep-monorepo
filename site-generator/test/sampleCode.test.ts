import * as fs from "fs";
import * as path from "path";
import sampleCode from "../src/components/utils/sample";
import { buildLLMsTxt } from "../src/content/aep-markdown";
import { fileURLToPath } from "url";
import { describe, it, expect } from "@jest/globals";

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);

describe("sampleCode", () => {
  it("should process YAML type and book path property", () => {
    const testFilePath = path.join(__dirname, "example.oas.yaml");
    const code = fs.readFileSync(testFilePath, "utf-8");

    const result = sampleCode(
      code,
      "yml",
      "$.components.schemas.book.properties.path",
      "",
    );

    const expectedYaml = `components:
  schemas:
    book:
      properties:
        path:
          type: string
          readOnly: true
`;

    expect(result.trim()).toBe(expectedYaml.trim());
  });

  it("should throw error for invalid JSON path", () => {
    const code = `components:
  schemas:
    book:
      properties:
        path:
          type: string
`;

    expect(() => {
      sampleCode(
        code,
        "yml",
        "$.components.schemas.book.properties.nonexistent",
        "",
      );
    }).toThrow("Invalid JSON Path");
  });

  it("should throw error for unsupported type", () => {
    expect(() => {
      sampleCode("some code", "unsupported", "some.token", "");
    }).toThrow("Type not found");
  });
});

describe("buildLLMsTxt", () => {
  it("should generate sorted llms.txt format from raw AEP bodies", () => {
    const mockAeps = [
      {
        id: "140",
        title: "Field Behavior",
        body: "This AEP defines field behavior patterns.\n\n## Overview\n\nField behavior is important for APIs.",
      },
      {
        id: "1",
        title: "AEP Purpose and Guidelines",
        body: "This document describes the AEP process.\n\n## What is an AEP?\n\nAn AEP is a design document providing information.",
      },
      {
        id: "133",
        title: "Standard Methods: Create",
        body: "This AEP defines create methods.<!-- Comment -->",
      },
    ];

    const result = buildLLMsTxt(mockAeps);

    const lines = result.split("\n");
    const aep1Index = lines.findIndex((line) =>
      line.includes("AEP-1 AEP Purpose"),
    );
    const aep133Index = lines.findIndex((line) =>
      line.includes("AEP-133 Standard Methods"),
    );
    const aep140Index = lines.findIndex((line) =>
      line.includes("AEP-140 Field Behavior"),
    );

    expect(aep1Index).not.toBe(-1);
    expect(aep133Index).not.toBe(-1);
    expect(aep140Index).not.toBe(-1);
    expect(aep1Index).toBeLessThan(aep133Index);
    expect(aep133Index).toBeLessThan(aep140Index);

    expect(result).toContain("\n---\n");
    expect(result).not.toContain("<!-- Comment -->");
    expect(result).toContain("# AEP-1 AEP Purpose and Guidelines");
    expect(result).toContain("# AEP-133 Standard Methods: Create");
    expect(result).toContain("# AEP-140 Field Behavior");
    expect(result).toContain("This document describes the AEP process");
    expect(result).toContain("Field behavior is important for APIs");
    expect(result).toContain("This AEP defines create methods.");
  });
});
