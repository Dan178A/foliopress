import type { ValidationIssue } from "@/lib/contract";

export type EditorStatus =
  | { kind: "idle" }
  | { kind: "saving" }
  | { kind: "ready"; pages: number | null }
  | { kind: "invalid"; issues: ValidationIssue[] }
  | { kind: "error"; message: string; issues: ValidationIssue[] };
