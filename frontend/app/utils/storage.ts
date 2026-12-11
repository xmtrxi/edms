import type { StorageKind } from "@/types/api";

export interface StorageField {
  key: string;
  label: string;
  placeholder?: string;
  secret?: boolean;
  optional?: boolean;
  hint?: string;
}

export interface StorageKindInfo {
  label: string;
  description: string;
  tone: string;
  fields: StorageField[];
}

export const storageKinds: Record<StorageKind, StorageKindInfo> = {
  local: {
    label: "Server folder",
    description: "A directory on this server, inside the paths your administrator allows.",
    tone: "bg-slate-500/10 text-slate-600 dark:text-slate-300",
    fields: [{ key: "path", label: "Folder path", placeholder: "/srv/edms/finance" }],
  },
  s3: {
    label: "Amazon S3 or compatible",
    description: "AWS S3, Cloudflare R2, Wasabi, MinIO and other S3-compatible buckets.",
    tone: "bg-amber-500/10 text-amber-600 dark:text-amber-400",
    fields: [
      { key: "bucket", label: "Bucket", placeholder: "company-documents" },
      { key: "region", label: "Region", placeholder: "eu-west-1" },
      {
        key: "endpoint",
        label: "Endpoint",
        placeholder: "https://<account>.r2.cloudflarestorage.com",
        optional: true,
        hint: "Leave empty for AWS. Needed for R2, Wasabi and MinIO.",
      },
      { key: "access_key_id", label: "Access key ID" },
      { key: "secret_access_key", label: "Secret access key", secret: true },
    ],
  },
  sharepoint: {
    label: "SharePoint",
    description: "A SharePoint site's document library, through a Microsoft Entra app.",
    tone: "bg-teal-500/10 text-teal-600 dark:text-teal-400",
    fields: [
      { key: "tenant_id", label: "Tenant ID" },
      { key: "client_id", label: "Application (client) ID" },
      { key: "client_secret", label: "Client secret", secret: true },
      {
        key: "site_id",
        label: "Site ID",
        placeholder: "contoso.sharepoint.com,<site-guid>,<web-guid>",
      },
    ],
  },
  gdrive: {
    label: "Google Drive",
    description: "A folder in a Google Drive. Sign in with Google; no keys to copy.",
    tone: "bg-blue-500/10 text-blue-600 dark:text-blue-400",
    fields: [],
  },
};

/** Describes where an engine keeps files, for cards and pickers. */
export const storageLocation = (kind: StorageKind, settings: Record<string, string>): string => {
  switch (kind) {
    case "local":
      return settings.path ?? "";
    case "s3":
      return [settings.bucket, settings.region].filter(Boolean).join(" · ");
    case "sharepoint":
      return settings.site_id?.split(",")[0] ?? "";
    case "gdrive":
      return [settings.account, settings.folder_name].filter(Boolean).join(" · ");
  }
  return "";
};
