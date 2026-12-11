import type { ConvertTarget } from "@/types/api";

export interface ConvertTargetInfo {
  label: string;
  detail: string;
}

export const convertTargets: Record<ConvertTarget, ConvertTargetInfo> = {
  pdf: { label: "PDF", detail: "Fixed layout, opens anywhere" },
  docx: { label: "Word", detail: ".docx · editable, layout may shift" },
  odt: { label: "OpenDocument text", detail: ".odt · for LibreOffice" },
  pptx: { label: "PowerPoint", detail: ".pptx · one slide per page" },
  txt: { label: "Plain text", detail: ".txt · text only" },
  rtf: { label: "Rich text", detail: ".rtf · basic formatting" },
  md: { label: "Markdown", detail: ".md · headings and lists" },
};
