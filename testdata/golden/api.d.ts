// TypeScript declarations for the Paperless-ngx API, generated from its schema.

/** What a binary operation returns: the response body, written to a file. */
interface DownloadedFile {
  /** Where the file was written, inside PAPERLESS_MCP_DOWNLOAD_DIR. */
  path: string;
  contentType: string;
  bytes: number;
  filename: string;
}

interface AISuggestions {
  correspondents: number[];
  dates: string[];
  document_types: number[];
  storage_paths: number[];
  suggested_correspondents: string[];
  suggested_document_types: string[];
  suggested_storage_paths: string[];
  suggested_tags: string[];
  tags: number[];
  title: string | null;
}

/**
 * * `1` - IMAP
 * * `2` - Gmail OAuth
 * * `3` - Outlook OAuth
 */
type AccountTypeEnum = 1 | 2 | 3;

interface AcknowledgeTasks {
  result: number;
}

interface AcknowledgeTasksViewRequest {
  /** @default false */
  all?: boolean;
  tasks?: number[];
}

interface Actor {
  id: number;
  username: string;
}

interface ApplicationConfiguration {
  ai_enabled?: boolean | null;
  /**
   * @format uri
   * @pattern (?:jpg|png|gif|svg)$
   */
  app_logo?: string | null;
  /** @maxLength 48 */
  app_title?: string | null;
  archive_file_generation?: ArchiveFileGenerationEnum | BlankEnum | NullEnum;
  /** @maxLength 32 */
  barcode_asn_prefix?: string | null;
  /**
   * @format int64
   * @minimum 1
   */
  barcode_dpi?: number | null;
  barcode_enable_asn?: boolean | null;
  barcode_enable_tag?: boolean | null;
  barcode_enable_tiff_support?: boolean | null;
  /**
   * @format int64
   * @minimum 1
   */
  barcode_max_pages?: number | null;
  barcode_retain_split_pages?: boolean | null;
  barcode_store_values?: boolean | null;
  /** @maxLength 32 */
  barcode_string?: string | null;
  barcode_tag_mapping: unknown;
  barcode_tag_split?: boolean | null;
  /** @minimum 1 */
  barcode_upscale?: number | null;
  barcodes_enabled?: boolean | null;
  color_conversion_strategy?: ColorConversionStrategyEnum | BlankEnum | NullEnum;
  deskew?: boolean | null;
  readonly externally_configured_variables: string[];
  readonly id: number;
  /**
   * @format int64
   * @minimum 1
   */
  image_dpi?: number | null;
  /** @maxLength 32 */
  language?: string | null;
  /** @maxLength 1024 */
  llm_api_key?: string | null;
  llm_backend?: LlmBackendEnum | BlankEnum | NullEnum;
  /**
   * @format int64
   * @minimum 1
   */
  llm_context_size?: number | null;
  /** @maxLength 1024 */
  llm_embedding_api_key?: string | null;
  llm_embedding_backend?: LlmEmbeddingBackendEnum | BlankEnum | NullEnum;
  /**
   * @format int64
   * @minimum 1
   */
  llm_embedding_chunk_size?: number | null;
  /** @maxLength 256 */
  llm_embedding_endpoint?: string | null;
  /** @maxLength 128 */
  llm_embedding_model?: string | null;
  /** @maxLength 256 */
  llm_endpoint?: string | null;
  /** @maxLength 128 */
  llm_model?: string | null;
  /** @maxLength 32 */
  llm_output_language?: string | null;
  /**
   * @format int64
   * @minimum 1
   */
  llm_request_timeout?: number | null;
  /** @minimum 0 */
  max_image_pixels?: number | null;
  mode?: ModeEnum | BlankEnum | NullEnum;
  output_type?: OutputTypeEnum | BlankEnum | NullEnum;
  /**
   * @format int64
   * @minimum 1
   */
  pages?: number | null;
  /** @maxLength 1024 */
  remote_ocr_api_key?: string | null;
  /** @maxLength 256 */
  remote_ocr_endpoint?: string | null;
  remote_ocr_engine?: RemoteOcrEngineEnum | BlankEnum | NullEnum;
  remote_ocr_mode?: RemoteOcrModeEnum | BlankEnum | NullEnum;
  rotate_pages?: boolean | null;
  /** @minimum 0 */
  rotate_pages_threshold?: number | null;
  unpaper_clean?: UnpaperCleanEnum | BlankEnum | NullEnum;
  user_args: unknown;
}

interface ApplicationConfigurationRequest {
  ai_enabled?: boolean | null;
  /**
   * A local file path; it must be inside PAPERLESS_MCP_UPLOAD_DIRS.
   * @pattern (?:jpg|png|gif|svg)$
   */
  app_logo?: string | null;
  /** @maxLength 48 */
  app_title?: string | null;
  archive_file_generation?: ArchiveFileGenerationEnum | BlankEnum | NullEnum;
  /** @maxLength 32 */
  barcode_asn_prefix?: string | null;
  /**
   * @format int64
   * @minimum 1
   */
  barcode_dpi?: number | null;
  barcode_enable_asn?: boolean | null;
  barcode_enable_tag?: boolean | null;
  barcode_enable_tiff_support?: boolean | null;
  /**
   * @format int64
   * @minimum 1
   */
  barcode_max_pages?: number | null;
  barcode_retain_split_pages?: boolean | null;
  barcode_store_values?: boolean | null;
  /** @maxLength 32 */
  barcode_string?: string | null;
  barcode_tag_mapping: unknown;
  barcode_tag_split?: boolean | null;
  /** @minimum 1 */
  barcode_upscale?: number | null;
  barcodes_enabled?: boolean | null;
  color_conversion_strategy?: ColorConversionStrategyEnum | BlankEnum | NullEnum;
  deskew?: boolean | null;
  /**
   * @format int64
   * @minimum 1
   */
  image_dpi?: number | null;
  /** @maxLength 32 */
  language?: string | null;
  /**
   * @minLength 1
   * @maxLength 1024
   */
  llm_api_key?: string | null;
  llm_backend?: LlmBackendEnum | BlankEnum | NullEnum;
  /**
   * @format int64
   * @minimum 1
   */
  llm_context_size?: number | null;
  /**
   * @minLength 1
   * @maxLength 1024
   */
  llm_embedding_api_key?: string | null;
  llm_embedding_backend?: LlmEmbeddingBackendEnum | BlankEnum | NullEnum;
  /**
   * @format int64
   * @minimum 1
   */
  llm_embedding_chunk_size?: number | null;
  /** @maxLength 256 */
  llm_embedding_endpoint?: string | null;
  /** @maxLength 128 */
  llm_embedding_model?: string | null;
  /** @maxLength 256 */
  llm_endpoint?: string | null;
  /** @maxLength 128 */
  llm_model?: string | null;
  /** @maxLength 32 */
  llm_output_language?: string | null;
  /**
   * @format int64
   * @minimum 1
   */
  llm_request_timeout?: number | null;
  /** @minimum 0 */
  max_image_pixels?: number | null;
  mode?: ModeEnum | BlankEnum | NullEnum;
  output_type?: OutputTypeEnum | BlankEnum | NullEnum;
  /**
   * @format int64
   * @minimum 1
   */
  pages?: number | null;
  /**
   * @minLength 1
   * @maxLength 1024
   */
  remote_ocr_api_key?: string | null;
  /** @maxLength 256 */
  remote_ocr_endpoint?: string | null;
  remote_ocr_engine?: RemoteOcrEngineEnum | BlankEnum | NullEnum;
  remote_ocr_mode?: RemoteOcrModeEnum | BlankEnum | NullEnum;
  rotate_pages?: boolean | null;
  /** @minimum 0 */
  rotate_pages_threshold?: number | null;
  unpaper_clean?: UnpaperCleanEnum | BlankEnum | NullEnum;
  user_args: unknown;
}

/**
 * * `auto` - auto
 * * `always` - always
 * * `never` - never
 */
type ArchiveFileGenerationEnum = "auto" | "always" | "never";

interface ArchiveMetadataEntry {
  key: string;
  namespace: string;
  prefix: string;
  value: string;
}

/**
 * * `1` - Do not assign a correspondent
 * * `2` - Use mail address
 * * `3` - Use name (or mail address if not available)
 * * `4` - Use correspondent selected below
 */
type AssignCorrespondentFromEnum = 1 | 2 | 3 | 4;

/**
 * * `1` - Use subject as title
 * * `2` - Use attachment filename as title
 * * `3` - Do not assign title from rule
 */
type AssignTitleFromEnum = 1 | 2 | 3;

/**
 * * `1` - Only process attachments.
 * * `2` - Process all files, including 'inline' attachments.
 */
type AttachmentTypeEnum = 1 | 2;

/**
 * * `Codabar` - Codabar
 * * `Code39` - Code 39
 * * `Code39Std` - Code 39 Standard
 * * `Code39Ext` - Code 39 Extended
 * * `Code32` - Code 32
 * * `PZN` - Pharmazentralnummer
 * * `Code93` - Code 93
 * * `Code128` - Code 128
 * * `ITF` - ITF
 * * `ITF14` - ITF-14
 * * `DataBar` - DataBar
 * * `DataBarOmni` - DataBar Omni
 * * `DataBarStk` - DataBar Stacked
 * * `DataBarStkOmni` - DataBar Stacked Omni
 * * `DataBarLtd` - DataBar Limited
 * * `DataBarExp` - DataBar Expanded
 * * `DataBarExpStk` - DataBar Expanded Stacked
 * * `EANUPC` - EAN/UPC
 * * `EAN13` - EAN-13
 * * `EAN8` - EAN-8
 * * `EAN5` - EAN-5
 * * `EAN2` - EAN-2
 * * `ISBN` - ISBN
 * * `UPCA` - UPC-A
 * * `UPCE` - UPC-E
 * * `Telepen` - Telepen
 * * `TelepenAlpha` - Telepen Alpha
 * * `TelepenNumeric` - Telepen Numeric
 * * `OtherBarcode` - Other barcode
 * * `DXFilmEdge` - DX Film Edge
 * * `PDF417` - PDF417
 * * `CompactPDF417` - Compact PDF417
 * * `MicroPDF417` - MicroPDF417
 * * `Aztec` - Aztec
 * * `AztecCode` - Aztec Code
 * * `AztecRune` - Aztec Rune
 * * `QRCode` - QR Code
 * * `QRCodeModel1` - QR Code Model 1
 * * `QRCodeModel2` - QR Code Model 2
 * * `MicroQRCode` - Micro QR Code
 * * `RMQRCode` - rMQR Code
 * * `DataMatrix` - Data Matrix
 * * `MaxiCode` - MaxiCode
 */
type BarcodeFormatEnum = "Codabar" | "Code39" | "Code39Std" | "Code39Ext" | "Code32" | "PZN" | "Code93" | "Code128" | "ITF" | "ITF14" | "DataBar" | "DataBarOmni" | "DataBarStk" | "DataBarStkOmni" | "DataBarLtd" | "DataBarExp" | "DataBarExpStk" | "EANUPC" | "EAN13" | "EAN8" | "EAN5" | "EAN2" | "ISBN" | "UPCA" | "UPCE" | "Telepen" | "TelepenAlpha" | "TelepenNumeric" | "OtherBarcode" | "DXFilmEdge" | "PDF417" | "CompactPDF417" | "MicroPDF417" | "Aztec" | "AztecCode" | "AztecRune" | "QRCode" | "QRCodeModel1" | "QRCodeModel2" | "MicroQRCode" | "RMQRCode" | "DataMatrix" | "MaxiCode";

interface BasicUser {
  /** @maxLength 150 */
  first_name?: string;
  readonly id: number;
  /** @maxLength 150 */
  last_name?: string;
  /**
   * Required. 150 characters or fewer. Letters, digits and @/./+/-/_ only.
   * @maxLength 150
   * @pattern ^[\w.@+-]+$
   */
  username: string;
}

interface BasicUserRequest {
  /** @maxLength 150 */
  first_name?: string;
  /** @maxLength 150 */
  last_name?: string;
  /**
   * Required. 150 characters or fewer. Letters, digits and @/./+/-/_ only.
   * @minLength 1
   * @maxLength 150
   * @pattern ^[\w.@+-]+$
   */
  username: string;
}

type BlankEnum = "";

interface BulkDeleteMailRequestRequest {
  mail_ids: number[];
}

interface BulkDeleteMailResponse {
  deleted_mail_ids: number[];
  result: string;
}

interface BulkDownloadRequest {
  /** @default false */
  all?: boolean;
  /** @default "none" */
  compression?: CompressionEnum;
  /** @default "archive" */
  content?: ContentEnum;
  documents?: number[];
  excluded_documents?: number[];
  filters?: {
    [key: string]: unknown;
  };
  /** @default false */
  follow_formatting?: boolean;
}

interface BulkEditDocumentsResult {
  result: string;
  task_id: string;
}

interface BulkEditObjectsRequest {
  /** @default false */
  all?: boolean;
  filters?: {
    [key: string]: unknown;
  };
  /** @default false */
  merge?: boolean;
  object_type: ObjectTypeEnum;
  objects?: number[];
  operation: OperationEnum;
  owner?: number | null;
  permissions?: SetPermissionsRequest;
}

interface BulkEditRequest {
  /** @default false */
  all?: boolean;
  documents?: number[];
  excluded_documents?: number[];
  filters?: {
    [key: string]: unknown;
  };
  /** @default false */
  from_webui?: boolean;
  method: MethodEnum;
  /** @default {} */
  parameters?: {
    [key: string]: unknown;
  };
}

interface BulkEditResult {
  result: string;
}

interface ChatStreaming {
  document_id?: number | null;
  /** @maxLength 4000 */
  q: string;
}

interface ChatStreamingRequest {
  document_id?: number | null;
  /**
   * @minLength 1
   * @maxLength 4000
   */
  q: string;
}

interface Classifier {
  error: string;
  /** @format date-time */
  last_trained: string;
  status: string;
}

/**
 * * `LeaveColorUnchanged` - LeaveColorUnchanged
 * * `RGB` - RGB
 * * `UseDeviceIndependentColor` - UseDeviceIndependentColor
 * * `Gray` - Gray
 * * `CMYK` - CMYK
 */
type ColorConversionStrategyEnum = "LeaveColorUnchanged" | "RGB" | "UseDeviceIndependentColor" | "Gray" | "CMYK";

/**
 * * `none` - none
 * * `deflated` - deflated
 * * `bzip2` - bzip2
 * * `lzma` - lzma
 */
type CompressionEnum = "none" | "deflated" | "bzip2" | "lzma";

/**
 * * `1` - Only process attachments.
 * * `2` - Process full Mail (with embedded attachments in file) as .eml
 * * `3` - Process full Mail (with embedded attachments in file) as .eml + process attachments as separate documents
 */
type ConsumptionScopeEnum = 1 | 2 | 3;

/**
 * * `archive` - archive
 * * `originals` - originals
 * * `both` - both
 */
type ContentEnum = "archive" | "originals" | "both";

interface Correspondent {
  readonly document_count: number;
  readonly id: number;
  is_insensitive?: boolean;
  /** @format date */
  readonly last_correspondence: string;
  /** @maxLength 256 */
  match?: string;
  /** @minimum 0 */
  matching_algorithm?: MatchingAlgorithm;
  /** @maxLength 128 */
  name: string;
  owner?: number | null;
  readonly permissions: {
    change?: {
      groups?: number[];
      users?: number[];
    };
    view?: {
      groups?: number[];
      users?: number[];
    };
  };
  readonly slug: string;
  readonly user_can_change: boolean;
}

interface CorrespondentCounts {
  document_count: number;
  id: number;
}

interface CorrespondentRequest {
  is_insensitive?: boolean;
  /** @maxLength 256 */
  match?: string;
  /** @minimum 0 */
  matching_algorithm?: MatchingAlgorithm;
  /**
   * @minLength 1
   * @maxLength 128
   */
  name: string;
  owner?: number | null;
  set_permissions?: SetPermissionsRequest;
}

interface CustomField {
  data_type: DataTypeEnum;
  readonly document_count: number;
  /** Extra data for the custom field, such as select options */
  extra_data?: unknown;
  readonly id: number;
  /** @maxLength 128 */
  name: string;
}

interface CustomFieldCounts {
  document_count: number;
  id: number;
}

interface CustomFieldInstance {
  field: number;
  /**
   * Given the *incoming* primitive data, return the value for this field
   * that should be validated and transformed to a native value.
   */
  value: string | number | {
    [key: string]: unknown;
  } | null;
}

interface CustomFieldInstanceRequest {
  field: number;
  /**
   * Given the *incoming* primitive data, return the value for this field
   * that should be validated and transformed to a native value.
   */
  value: string | number | {
    [key: string]: unknown;
  } | null;
}

interface CustomFieldRequest {
  data_type: DataTypeEnum;
  /** Extra data for the custom field, such as select options */
  extra_data?: unknown;
  /**
   * @minLength 1
   * @maxLength 128
   */
  name: string;
}

/**
 * * `string` - string
 * * `url` - url
 * * `date` - date
 * * `boolean` - boolean
 * * `integer` - integer
 * * `float` - float
 * * `monetary` - monetary
 * * `documentlink` - documentlink
 * * `select` - select
 * * `longtext` - longtext
 */
type DataTypeEnum = "string" | "url" | "date" | "boolean" | "integer" | "float" | "monetary" | "documentlink" | "select" | "longtext";

interface Database {
  error: string;
  migration_status: MigrationStatus;
  status: string;
  type: string;
  url: string;
}

interface DeleteDocumentsRequest {
  /** @default false */
  all?: boolean;
  documents?: number[];
  excluded_documents?: number[];
  filters?: {
    [key: string]: unknown;
  };
  /** @default false */
  from_webui?: boolean;
}

interface DeleteDocumentsResult {
  result: string;
  task_id: string;
}

/**
 * * `table` - Table
 * * `smallCards` - Small Cards
 * * `largeCards` - Large Cards
 */
type DisplayModeEnum = "table" | "smallCards" | "largeCards";

/** Adds update nested feature */
interface Document {
  /** @format date-time */
  readonly added: string;
  /**
   * The position of this document in your physical document archive.
   * @format int64
   * @minimum 0
   * @maximum 4294967295
   */
  archive_serial_number?: number | null;
  readonly archived_file_name: string | null;
  /** The raw, text-only data of the document. This field is primarily used for searching. */
  content?: string;
  correspondent: number | null;
  /** @format date */
  created?: string;
  /**
   * @format date
   * @deprecated
   */
  created_date?: string;
  custom_fields?: CustomFieldInstance[];
  /** @format date-time */
  readonly deleted_at: string | null;
  document_type: number | null;
  readonly duplicate_documents: DuplicateDocumentSummary[];
  readonly id: number;
  readonly is_shared_by_requester: boolean;
  readonly mime_type: string;
  /** @format date-time */
  readonly modified: string;
  readonly notes: Notes[];
  readonly original_file_name: string | null;
  owner?: number | null;
  readonly page_count: number | null;
  readonly permissions: {
    change?: {
      groups?: number[];
      users?: number[];
    };
    view?: {
      groups?: number[];
      users?: number[];
    };
  };
  readonly root_document: number;
  storage_path: number | null;
  tags: number[];
  /** @maxLength 128 */
  title?: string;
  readonly user_can_change: boolean;
  readonly versions: DocumentVersionInfo[];
}

interface DocumentBarcode {
  format: BarcodeFormatEnum;
  /**
   * Page of the original file, starting at 1
   * @format int64
   * @minimum 0
   */
  page: number;
  value: string;
}

/** Adds update nested feature */
interface DocumentRequest {
  /**
   * The position of this document in your physical document archive.
   * @format int64
   * @minimum 0
   * @maximum 4294967295
   */
  archive_serial_number?: number | null;
  /** The raw, text-only data of the document. This field is primarily used for searching. */
  content?: string;
  correspondent: number | null;
  /** @format date */
  created?: string;
  /**
   * @format date
   * @deprecated
   */
  created_date?: string;
  custom_fields?: CustomFieldInstanceRequest[];
  document_type: number | null;
  owner?: number | null;
  /** @default false */
  remove_inbox_tags?: boolean | null;
  set_permissions?: SetPermissionsRequest;
  storage_path: number | null;
  tags: number[];
  /** @maxLength 128 */
  title?: string;
}

interface DocumentRootResponse {
  root_id: number;
}

interface DocumentSelectionRequest {
  /** @default false */
  all?: boolean;
  documents?: number[];
  excluded_documents?: number[];
  filters?: {
    [key: string]: unknown;
  };
}

interface DocumentType {
  readonly document_count: number;
  readonly id: number;
  is_insensitive?: boolean;
  /** @maxLength 256 */
  match?: string;
  /** @minimum 0 */
  matching_algorithm?: MatchingAlgorithm;
  /** @maxLength 128 */
  name: string;
  owner?: number | null;
  readonly permissions: {
    change?: {
      groups?: number[];
      users?: number[];
    };
    view?: {
      groups?: number[];
      users?: number[];
    };
  };
  readonly slug: string;
  readonly user_can_change: boolean;
}

interface DocumentTypeCounts {
  document_count: number;
  id: number;
}

interface DocumentTypeRequest {
  is_insensitive?: boolean;
  /** @maxLength 256 */
  match?: string;
  /** @minimum 0 */
  matching_algorithm?: MatchingAlgorithm;
  /**
   * @minLength 1
   * @maxLength 128
   */
  name: string;
  owner?: number | null;
  set_permissions?: SetPermissionsRequest;
}

interface DocumentVersionInfo {
  /** @format date-time */
  added: string;
  checksum?: string | null;
  id: number;
  is_root: boolean;
  version_index: number | null;
  version_label?: string | null;
}

interface DocumentVersionRequest {
  /** A local file path; it must be inside PAPERLESS_MCP_UPLOAD_DIRS. */
  document: string;
  /** @maxLength 64 */
  version_label?: string | null;
}

interface DuplicateDocumentSummary {
  /** @format date-time */
  deleted_at: string | null;
  id: number;
  title: string;
}

interface EditPdfDocumentsRequest {
  /** @default false */
  delete_original?: boolean;
  documents: number[];
  /** @default false */
  from_webui?: boolean;
  /** @default true */
  include_metadata?: boolean;
  operations: PdfEditOperationRequest[];
  /**
   * @minLength 1
   * @default "latest_version"
   */
  source_mode?: string;
  /** @default false */
  update_document?: boolean;
}

interface EditPdfDocumentsResult {
  result: string;
  task_id: string;
}

interface EmailDocumentRequestRequest {
  /**
   * Comma-separated email addresses
   * @minLength 1
   */
  addresses: string;
  /** @minLength 1 */
  message: string;
  /** @minLength 1 */
  subject: string;
  /**
   * Use archive version of documents if available
   * @default true
   */
  use_archive_version?: boolean;
}

interface EmailDocumentResponse {
  message: string;
}

interface EmailDocumentsResponse {
  message: string;
}

interface EmailRequest {
  /**
   * Comma-separated email addresses
   * @minLength 1
   */
  addresses: string;
  documents: number[];
  /** @minLength 1 */
  message: string;
  /** @minLength 1 */
  subject: string;
  /**
   * Use archive version of documents if available
   * @default true
   */
  use_archive_version?: boolean;
}

/**
 * * `archive` - Archive
 * * `original` - Original
 */
type FileVersionEnum = "archive" | "original";

interface Group {
  readonly id: number;
  /** @maxLength 150 */
  name: string;
  permissions: string[];
}

interface GroupRequest {
  /**
   * @minLength 1
   * @maxLength 150
   */
  name: string;
  permissions: string[];
}

/**
 * * `archive` - Archive
 * * `bank` - Bank
 * * `basket` - Basket
 * * `bell` - Bell
 * * `bookmark` - Bookmark
 * * `boxes` - Boxes
 * * `briefcase` - Briefcase
 * * `building` - Building
 * * `calculator` - Calculator
 * * `calendar` - Calendar
 * * `camera` - Camera
 * * `card-checklist` - Checklist
 * * `cash` - Cash
 * * `chat-left-text` - Chat
 * * `check-circle` - Check
 * * `clipboard` - Clipboard
 * * `clock-history` - Clock
 * * `credit-card` - Credit card
 * * `download` - Download
 * * `envelope` - Envelope
 * * `exclamation-triangle` - Warning
 * * `file-earmark` - File
 * * `file-earmark-check` - Checked file
 * * `file-earmark-lock` - Locked file
 * * `file-earmark-medical` - Medical file
 * * `file-earmark-person` - Person file
 * * `file-earmark-spreadsheet` - Spreadsheet
 * * `file-text` - Text file
 * * `files` - Files
 * * `folder` - Folder
 * * `funnel` - Filter
 * * `gear` - Gear
 * * `globe2` - Globe
 * * `hash` - Hash
 * * `heart` - Heart
 * * `house` - House
 * * `inbox` - Inbox
 * * `journals` - Journals
 * * `list-task` - Task list
 * * `newspaper` - Newspaper
 * * `paperclip` - Attachment
 * * `people` - People
 * * `person` - Person
 * * `printer` - Printer
 * * `receipt` - Receipt
 * * `safe` - Safe
 * * `search` - Search
 * * `send` - Send
 * * `shop` - Shop
 * * `stack` - Stack
 * * `stars` - Stars
 * * `tag` - Tag
 * * `tags` - Tags
 * * `telephone` - Telephone
 * * `truck` - Truck
 * * `upc-scan` - Barcode
 * * `wallet2` - Wallet
 */
type IconEnum = "archive" | "bank" | "basket" | "bell" | "bookmark" | "boxes" | "briefcase" | "building" | "calculator" | "calendar" | "camera" | "card-checklist" | "cash" | "chat-left-text" | "check-circle" | "clipboard" | "clock-history" | "credit-card" | "download" | "envelope" | "exclamation-triangle" | "file-earmark" | "file-earmark-check" | "file-earmark-lock" | "file-earmark-medical" | "file-earmark-person" | "file-earmark-spreadsheet" | "file-text" | "files" | "folder" | "funnel" | "gear" | "globe2" | "hash" | "heart" | "house" | "inbox" | "journals" | "list-task" | "newspaper" | "paperclip" | "people" | "person" | "printer" | "receipt" | "safe" | "search" | "send" | "shop" | "stack" | "stars" | "tag" | "tags" | "telephone" | "truck" | "upc-scan" | "wallet2";

/**
 * * `1` - No encryption
 * * `2` - Use SSL
 * * `3` - Use STARTTLS
 */
type ImapSecurityEnum = 1 | 2 | 3;

interface Index {
  error: string;
  /** @format date-time */
  last_modified: string;
  status: string;
}

/**
 * * `openai-like` - OpenAI-compatible
 * * `ollama` - Ollama
 */
type LlmBackendEnum = "openai-like" | "ollama";

/**
 * * `openai-like` - OpenAI-compatible
 * * `huggingface` - Huggingface
 * * `ollama` - Ollama
 */
type LlmEmbeddingBackendEnum = "openai-like" | "huggingface" | "ollama";

interface LogEntry {
  action: string;
  actor: Actor;
  changes: {
    [key: string]: unknown;
  };
  id: number;
  /** @format date-time */
  timestamp: string;
}

interface MailAccount {
  /** @minimum 0 */
  account_type?: AccountTypeEnum;
  /**
   * The character set to use when communicating with the mail server, such as 'UTF-8' or 'US-ASCII'.
   * @maxLength 256
   */
  character_set?: string;
  /**
   * The expiration date of the refresh token.
   * @format date-time
   */
  expiration?: string | null;
  readonly id: number;
  imap_port: number;
  /** @minimum 0 */
  imap_security?: ImapSecurityEnum;
  /** @maxLength 256 */
  imap_server: string;
  is_token?: boolean;
  /** @maxLength 256 */
  name: string;
  owner?: number | null;
  password: string;
  readonly user_can_change: boolean;
  /** @maxLength 256 */
  username: string;
}

interface MailAccountProcessResponse {
  /** @default "OK" */
  result?: string;
}

interface MailAccountRequest {
  /** @minimum 0 */
  account_type?: AccountTypeEnum;
  /**
   * The character set to use when communicating with the mail server, such as 'UTF-8' or 'US-ASCII'.
   * @minLength 1
   * @maxLength 256
   */
  character_set?: string;
  /**
   * The expiration date of the refresh token.
   * @format date-time
   */
  expiration?: string | null;
  imap_port: number;
  /** @minimum 0 */
  imap_security?: ImapSecurityEnum;
  /**
   * @minLength 1
   * @maxLength 256
   */
  imap_server: string;
  is_token?: boolean;
  /**
   * @minLength 1
   * @maxLength 256
   */
  name: string;
  owner?: number | null;
  /** @minLength 1 */
  password: string;
  set_permissions?: SetPermissionsRequest;
  /**
   * @minLength 1
   * @maxLength 256
   */
  username: string;
}

interface MailAccountTestResponse {
  success: boolean;
}

interface MailRule {
  account: number;
  /** @minimum 0 */
  action?: MailRuleActionEnum;
  /** @default "" */
  action_parameter?: string | null;
  assign_correspondent?: number | null;
  /** @minimum 0 */
  assign_correspondent_from?: AssignCorrespondentFromEnum;
  assign_document_type?: number | null;
  assign_owner_from_rule?: boolean;
  assign_tags?: (number | null)[];
  /** @minimum 0 */
  assign_title_from?: AssignTitleFromEnum;
  /**
   * Inline attachments include embedded images, so it's best to combine this option with a filename filter.
   *
   * * `1` - Only process attachments.
   * * `2` - Process all files, including 'inline' attachments.
   * @minimum 0
   */
  attachment_type?: AttachmentTypeEnum;
  /** @minimum 0 */
  consumption_scope?: ConsumptionScopeEnum;
  enabled?: boolean;
  /**
   * Do not consume documents which entirely match this filename if specified. Wildcards such as *.pdf or *invoice* are allowed. Case insensitive.
   * @maxLength 256
   */
  filter_attachment_filename_exclude?: string | null;
  /**
   * Only consume documents which entirely match this filename if specified. Wildcards such as *.pdf or *invoice* are allowed. Case insensitive.
   * @maxLength 256
   */
  filter_attachment_filename_include?: string | null;
  /** @maxLength 256 */
  filter_body?: string | null;
  /** @maxLength 256 */
  filter_from?: string | null;
  /** @maxLength 256 */
  filter_subject?: string | null;
  /** @maxLength 256 */
  filter_to?: string | null;
  /**
   * Subfolders must be separated by a delimiter, often a dot ('.') or slash ('/'), but it varies by mail server.
   * @maxLength 256
   */
  folder?: string;
  readonly id: number;
  /**
   * Specified in days.
   * @format int64
   * @minimum 0
   */
  maximum_age?: number;
  /** @maxLength 256 */
  name: string;
  order?: number;
  owner?: number | null;
  /** @minimum 0 */
  pdf_layout?: PdfLayoutEnum;
  /** If True, no further rules will be processed after this one if any document is queued. */
  stop_processing?: boolean;
  readonly user_can_change: boolean;
}

/**
 * * `1` - Delete
 * * `2` - Move to specified folder
 * * `3` - Mark as read, don't process read mails
 * * `4` - Flag the mail, don't process flagged mails
 * * `5` - Tag the mail with specified tag, don't process tagged mails
 */
type MailRuleActionEnum = 1 | 2 | 3 | 4 | 5;

interface MailRuleRequest {
  account: number;
  /** @minimum 0 */
  action?: MailRuleActionEnum;
  /** @default "" */
  action_parameter?: string | null;
  assign_correspondent?: number | null;
  /** @minimum 0 */
  assign_correspondent_from?: AssignCorrespondentFromEnum;
  assign_document_type?: number | null;
  assign_owner_from_rule?: boolean;
  assign_tags?: (number | null)[];
  /** @minimum 0 */
  assign_title_from?: AssignTitleFromEnum;
  /**
   * Inline attachments include embedded images, so it's best to combine this option with a filename filter.
   *
   * * `1` - Only process attachments.
   * * `2` - Process all files, including 'inline' attachments.
   * @minimum 0
   */
  attachment_type?: AttachmentTypeEnum;
  /** @minimum 0 */
  consumption_scope?: ConsumptionScopeEnum;
  enabled?: boolean;
  /**
   * Do not consume documents which entirely match this filename if specified. Wildcards such as *.pdf or *invoice* are allowed. Case insensitive.
   * @maxLength 256
   */
  filter_attachment_filename_exclude?: string | null;
  /**
   * Only consume documents which entirely match this filename if specified. Wildcards such as *.pdf or *invoice* are allowed. Case insensitive.
   * @maxLength 256
   */
  filter_attachment_filename_include?: string | null;
  /** @maxLength 256 */
  filter_body?: string | null;
  /** @maxLength 256 */
  filter_from?: string | null;
  /** @maxLength 256 */
  filter_subject?: string | null;
  /** @maxLength 256 */
  filter_to?: string | null;
  /**
   * Subfolders must be separated by a delimiter, often a dot ('.') or slash ('/'), but it varies by mail server.
   * @minLength 1
   * @maxLength 256
   */
  folder?: string;
  /**
   * Specified in days.
   * @format int64
   * @minimum 0
   */
  maximum_age?: number;
  /**
   * @minLength 1
   * @maxLength 256
   */
  name: string;
  order?: number;
  owner?: number | null;
  /** @minimum 0 */
  pdf_layout?: PdfLayoutEnum;
  set_permissions?: SetPermissionsRequest;
  /** If True, no further rules will be processed after this one if any document is queued. */
  stop_processing?: boolean;
}

/**
 * * `0` - None
 * * `1` - Any word
 * * `2` - All words
 * * `3` - Exact match
 * * `4` - Regular expression
 * * `5` - Fuzzy word
 * * `6` - Automatic
 */
type MatchingAlgorithm = 0 | 1 | 2 | 3 | 4 | 5 | 6;

interface MergeDocumentsAsVersionsRequest {
  documents: number[];
  /** @default false */
  from_webui?: boolean;
  root_document_id: number;
  /** @maxLength 64 */
  version_label?: string | null;
}

interface MergeDocumentsAsVersionsResult {
  result: string;
  task_id: string;
}

interface MergeDocumentsRequest {
  /** @default false */
  archive_fallback?: boolean;
  /** @default false */
  delete_originals?: boolean;
  documents: number[];
  /** @default false */
  from_webui?: boolean;
  metadata_document_id?: number | null;
  /**
   * @minLength 1
   * @default "latest_version"
   */
  source_mode?: string;
}

interface MergeDocumentsResult {
  result: string;
  task_id: string;
}

interface Metadata {
  archive_checksum?: string | null;
  archive_media_filename?: string | null;
  archive_metadata?: ArchiveMetadataEntry[] | null;
  archive_size?: number | null;
  barcodes: DocumentBarcode[];
  has_archive_version: boolean;
  lang: string;
  media_filename: string;
  original_checksum: string;
  original_filename: string;
  original_metadata: OriginalMetadataEntry[];
  original_mime_type: string;
  original_size: number;
}

/**
 * * `set_correspondent` - set_correspondent
 * * `set_document_type` - set_document_type
 * * `set_storage_path` - set_storage_path
 * * `add_tag` - add_tag
 * * `remove_tag` - remove_tag
 * * `modify_tags` - modify_tags
 * * `modify_custom_fields` - modify_custom_fields
 * * `set_permissions` - set_permissions
 * * `run_workflow` - run_workflow
 * * `delete` - delete
 * * `reprocess` - reprocess
 * * `rotate` - rotate
 * * `merge` - merge
 * * `edit_pdf` - edit_pdf
 * * `remove_password` - remove_password
 * * `split` - split
 * * `delete_pages` - delete_pages
 */
type MethodEnum = "set_correspondent" | "set_document_type" | "set_storage_path" | "add_tag" | "remove_tag" | "modify_tags" | "modify_custom_fields" | "set_permissions" | "run_workflow" | "delete" | "reprocess" | "rotate" | "merge" | "edit_pdf" | "remove_password" | "split" | "delete_pages";

interface MigrationStatus {
  latest_migration: string | null;
  unapplied_migrations: string[];
}

interface MimeTypeCount {
  mime_type: string;
  mime_type_count: number;
}

/**
 * * `auto` - auto
 * * `force` - force
 * * `redo` - redo
 * * `off` - off
 */
type ModeEnum = "auto" | "force" | "redo" | "off";

interface NoteCreateRequest {
  /** @default "plain" */
  format?: NoteFormatEnum;
  /** @minLength 1 */
  note: string;
}

/**
 * * `plain` - Plain
 * * `markdown` - Markdown
 */
type NoteFormatEnum = "plain" | "markdown";

interface Notes {
  /** @format date-time */
  created?: string;
  format?: NoteFormatEnum;
  readonly id: number;
  /** Note for the document */
  note?: string;
  readonly user: BasicUser;
}

interface NotesRequest {
  /** @format date-time */
  created?: string;
  format?: NoteFormatEnum;
  /** Note for the document */
  note?: string;
}

type NullEnum = null;

/**
 * * `tags` - tags
 * * `correspondents` - correspondents
 * * `document_types` - document_types
 * * `storage_paths` - storage_paths
 */
type ObjectTypeEnum = "tags" | "correspondents" | "document_types" | "storage_paths";

/** The body of an error response from the OCR template actions. */
interface OcrError {
  readonly error: string;
}

interface OcrTemplate {
  combine_formats?: {
    [key: string]: string;
  };
  /** @format date-time */
  readonly created: string;
  enabled?: boolean;
  readonly id: number;
  is_insensitive?: boolean;
  /** @maxLength 256 */
  match?: string;
  /** @minimum 0 */
  matching_algorithm?: WorkflowTriggerMatchingAlgorithmEnum;
  /** @maxLength 128 */
  name: string;
  owner?: number | null;
  /** Document used for previewing zones in the editor */
  sample_document?: number | null;
  /**
   * Height of the image the zones were drawn on (px)
   * @format int64
   * @minimum 1
   */
  source_height: number;
  /**
   * Width of the image the zones were drawn on (px)
   * @format int64
   * @minimum 1
   */
  source_width: number;
  /** @format date-time */
  readonly updated: string;
  readonly user_can_change: boolean;
  zones?: OcrTemplateZone[];
}

interface OcrTemplateRequest {
  combine_formats?: {
    [key: string]: string;
  };
  enabled?: boolean;
  is_insensitive?: boolean;
  /** @maxLength 256 */
  match?: string;
  /** @minimum 0 */
  matching_algorithm?: WorkflowTriggerMatchingAlgorithmEnum;
  /**
   * @minLength 1
   * @maxLength 128
   */
  name: string;
  owner?: number | null;
  /** Document used for previewing zones in the editor */
  sample_document?: number | null;
  set_permissions?: SetPermissionsRequest;
  /**
   * Height of the image the zones were drawn on (px)
   * @format int64
   * @minimum 1
   */
  source_height: number;
  /**
   * Width of the image the zones were drawn on (px)
   * @format int64
   * @minimum 1
   */
  source_width: number;
  zones?: OcrTemplateZoneRequest[];
}

interface OcrTemplateTestRequest {
  document: number;
  zone: OcrTemplateZoneTestRequest;
}

/** The extraction preview returned for an ad-hoc zone. */
interface OcrTemplateTestResult {
  readonly raw_text: string | null;
  readonly regex: string | null;
  /** Whether the value fully matches the regex, or null when not checked. */
  readonly regex_match: boolean | null;
  readonly value: string | null;
}

interface OcrTemplateZone {
  /** Target custom field (only used when target is 'custom_field') */
  custom_field?: number | null;
  /**
   * Python strptime format for the 'Parse date' transform (e.g. %d.%m.%Y). Blank = auto-detect.
   * @maxLength 64
   */
  date_format?: string;
  /**
   * Zone height (px)
   * @format int64
   * @minimum 1
   */
  height: number;
  readonly id: number;
  /**
   * Descriptive name for this zone (e.g. 'Invoice Number')
   * @maxLength 128
   */
  name: string;
  /**
   * Tesseract language code(s), e.g. 'deu+eng'
   * @maxLength 32
   */
  ocr_language?: string;
  /**
   * @format int64
   * @minimum 0
   */
  order?: number;
  /**
   * Page (1 = first, -1 = last; blank = first page)
   * @format int64
   */
  page?: number | null;
  /**
   * Where the extracted value is written: a custom field, or a built-in document field (title, ASN, created date)
   *
   * * `custom_field` - Custom field
   * * `title` - Title
   * * `asn` - Archive serial number
   * * `created` - Date created
   */
  target?: TargetEnum;
  transform?: TransformEnum;
  /**
   * Optional regex pattern. Extracted text is only accepted if it fully matches.
   * @maxLength 256
   */
  validation_regex?: string;
  /**
   * Zone width (px)
   * @format int64
   * @minimum 1
   */
  width: number;
  /**
   * Left edge (px)
   * @format int64
   * @minimum 0
   */
  x: number;
  /**
   * Top edge (px)
   * @format int64
   * @minimum 0
   */
  y: number;
  /**
   * Height of the page image this zone was drawn on (px). Falls back to template source_height if unset.
   * @format int64
   * @minimum 0
   */
  zone_source_height?: number | null;
  /**
   * Width of the page image this zone was drawn on (px). Falls back to template source_width if unset.
   * @format int64
   * @minimum 0
   */
  zone_source_width?: number | null;
}

interface OcrTemplateZoneRequest {
  /** Target custom field (only used when target is 'custom_field') */
  custom_field?: number | null;
  /**
   * Python strptime format for the 'Parse date' transform (e.g. %d.%m.%Y). Blank = auto-detect.
   * @maxLength 64
   */
  date_format?: string;
  /**
   * Zone height (px)
   * @format int64
   * @minimum 1
   */
  height: number;
  /**
   * Descriptive name for this zone (e.g. 'Invoice Number')
   * @minLength 1
   * @maxLength 128
   */
  name: string;
  /**
   * Tesseract language code(s), e.g. 'deu+eng'
   * @minLength 1
   * @maxLength 32
   */
  ocr_language?: string;
  /**
   * @format int64
   * @minimum 0
   */
  order?: number;
  /**
   * Page (1 = first, -1 = last; blank = first page)
   * @format int64
   */
  page?: number | null;
  /**
   * Where the extracted value is written: a custom field, or a built-in document field (title, ASN, created date)
   *
   * * `custom_field` - Custom field
   * * `title` - Title
   * * `asn` - Archive serial number
   * * `created` - Date created
   */
  target?: TargetEnum;
  transform?: TransformEnum;
  /**
   * Optional regex pattern. Extracted text is only accepted if it fully matches.
   * @maxLength 256
   */
  validation_regex?: string;
  /**
   * Zone width (px)
   * @format int64
   * @minimum 1
   */
  width: number;
  /**
   * Left edge (px)
   * @format int64
   * @minimum 0
   */
  x: number;
  /**
   * Top edge (px)
   * @format int64
   * @minimum 0
   */
  y: number;
  /**
   * Height of the page image this zone was drawn on (px). Falls back to template source_height if unset.
   * @format int64
   * @minimum 0
   */
  zone_source_height?: number | null;
  /**
   * Width of the page image this zone was drawn on (px). Falls back to template source_width if unset.
   * @format int64
   * @minimum 0
   */
  zone_source_width?: number | null;
}

interface OcrTemplateZoneTestRequest {
  /**
   * Python strptime format for the 'Parse date' transform (e.g. %d.%m.%Y). Blank = auto-detect.
   * @maxLength 64
   */
  date_format?: string;
  /** @minimum 2 */
  height: number;
  /**
   * @minLength 1
   * @default "test"
   */
  name?: string;
  /**
   * Tesseract language code(s), e.g. 'deu+eng'
   * @minLength 1
   * @maxLength 32
   */
  ocr_language?: string;
  /**
   * Page (1 = first, -1 = last; blank = first page)
   * @format int64
   */
  page?: number | null;
  transform?: TransformEnum;
  /**
   * Optional regex pattern. Extracted text is only accepted if it fully matches.
   * @maxLength 256
   */
  validation_regex?: string;
  /** @minimum 2 */
  width: number;
  /**
   * @minimum 0
   * @default 0
   */
  x?: number;
  /**
   * @minimum 0
   * @default 0
   */
  y?: number;
  /**
   * Height of the page image this zone was drawn on (px). Falls back to template source_height if unset.
   * @format int64
   * @minimum 1
   */
  zone_source_height?: number | null;
  /**
   * Width of the page image this zone was drawn on (px). Falls back to template source_width if unset.
   * @format int64
   * @minimum 1
   */
  zone_source_width?: number | null;
}

/**
 * * `set_permissions` - set_permissions
 * * `delete` - delete
 */
type OperationEnum = "set_permissions" | "delete";

interface OriginalMetadataEntry {
  key: string;
  namespace: string;
  prefix: string;
  value: string;
}

/**
 * * `pdf` - pdf
 * * `pdfa` - pdfa
 * * `pdfa-1` - pdfa-1
 * * `pdfa-2` - pdfa-2
 * * `pdfa-3` - pdfa-3
 */
type OutputTypeEnum = "pdf" | "pdfa" | "pdfa-1" | "pdfa-2" | "pdfa-3";

interface PaginatedCorrespondentList {
  count: number;
  /** @format uri */
  next?: string | null;
  /** @format uri */
  previous?: string | null;
  results: Correspondent[];
}

interface PaginatedCustomFieldList {
  count: number;
  /** @format uri */
  next?: string | null;
  /** @format uri */
  previous?: string | null;
  results: CustomField[];
}

interface PaginatedDocumentList {
  count: number;
  /** @format uri */
  next?: string | null;
  /** @format uri */
  previous?: string | null;
  results: Document[];
}

interface PaginatedDocumentTypeList {
  count: number;
  /** @format uri */
  next?: string | null;
  /** @format uri */
  previous?: string | null;
  results: DocumentType[];
}

interface PaginatedGroupList {
  count: number;
  /** @format uri */
  next?: string | null;
  /** @format uri */
  previous?: string | null;
  results: Group[];
}

interface PaginatedLogEntryList {
  count: number;
  /** @format uri */
  next?: string | null;
  /** @format uri */
  previous?: string | null;
  results: LogEntry[];
}

interface PaginatedMailAccountList {
  count: number;
  /** @format uri */
  next?: string | null;
  /** @format uri */
  previous?: string | null;
  results: MailAccount[];
}

interface PaginatedMailRuleList {
  count: number;
  /** @format uri */
  next?: string | null;
  /** @format uri */
  previous?: string | null;
  results: MailRule[];
}

interface PaginatedOcrTemplateList {
  count: number;
  /** @format uri */
  next?: string | null;
  /** @format uri */
  previous?: string | null;
  results: OcrTemplate[];
}

interface PaginatedProcessedMailList {
  count: number;
  /** @format uri */
  next?: string | null;
  /** @format uri */
  previous?: string | null;
  results: ProcessedMail[];
}

interface PaginatedSavedViewList {
  count: number;
  /** @format uri */
  next?: string | null;
  /** @format uri */
  previous?: string | null;
  results: SavedView[];
}

interface PaginatedShareLinkBundleList {
  count: number;
  /** @format uri */
  next?: string | null;
  /** @format uri */
  previous?: string | null;
  results: ShareLinkBundle[];
}

interface PaginatedShareLinkList {
  count: number;
  /** @format uri */
  next?: string | null;
  /** @format uri */
  previous?: string | null;
  results: ShareLink[];
}

interface PaginatedStoragePathList {
  count: number;
  /** @format uri */
  next?: string | null;
  /** @format uri */
  previous?: string | null;
  results: StoragePath[];
}

interface PaginatedTagList {
  count: number;
  /** @format uri */
  next?: string | null;
  /** @format uri */
  previous?: string | null;
  results: Tag[];
}

interface PaginatedTaskSerializerV10List {
  count: number;
  /** @format uri */
  next?: string | null;
  /** @format uri */
  previous?: string | null;
  results: TaskSerializerV10[];
}

interface PaginatedUserList {
  count: number;
  /** @format uri */
  next?: string | null;
  /** @format uri */
  previous?: string | null;
  results: User[];
}

interface PaginatedWorkflowActionList {
  count: number;
  /** @format uri */
  next?: string | null;
  /** @format uri */
  previous?: string | null;
  results: WorkflowAction[];
}

interface PaginatedWorkflowList {
  count: number;
  /** @format uri */
  next?: string | null;
  /** @format uri */
  previous?: string | null;
  results: Workflow[];
}

interface PaginatedWorkflowTriggerList {
  count: number;
  /** @format uri */
  next?: string | null;
  /** @format uri */
  previous?: string | null;
  results: WorkflowTrigger[];
}

interface PaperlessAuthToken {
  readonly token: string;
}

interface PaperlessAuthTokenRequest {
  /** @minLength 1 */
  code?: string;
  /** @minLength 1 */
  password: string;
  /** @minLength 1 */
  username: string;
}

interface PatchedApplicationConfigurationRequest {
  ai_enabled?: boolean | null;
  /**
   * A local file path; it must be inside PAPERLESS_MCP_UPLOAD_DIRS.
   * @pattern (?:jpg|png|gif|svg)$
   */
  app_logo?: string | null;
  /** @maxLength 48 */
  app_title?: string | null;
  archive_file_generation?: ArchiveFileGenerationEnum | BlankEnum | NullEnum;
  /** @maxLength 32 */
  barcode_asn_prefix?: string | null;
  /**
   * @format int64
   * @minimum 1
   */
  barcode_dpi?: number | null;
  barcode_enable_asn?: boolean | null;
  barcode_enable_tag?: boolean | null;
  barcode_enable_tiff_support?: boolean | null;
  /**
   * @format int64
   * @minimum 1
   */
  barcode_max_pages?: number | null;
  barcode_retain_split_pages?: boolean | null;
  barcode_store_values?: boolean | null;
  /** @maxLength 32 */
  barcode_string?: string | null;
  barcode_tag_mapping?: unknown;
  barcode_tag_split?: boolean | null;
  /** @minimum 1 */
  barcode_upscale?: number | null;
  barcodes_enabled?: boolean | null;
  color_conversion_strategy?: ColorConversionStrategyEnum | BlankEnum | NullEnum;
  deskew?: boolean | null;
  /**
   * @format int64
   * @minimum 1
   */
  image_dpi?: number | null;
  /** @maxLength 32 */
  language?: string | null;
  /**
   * @minLength 1
   * @maxLength 1024
   */
  llm_api_key?: string | null;
  llm_backend?: LlmBackendEnum | BlankEnum | NullEnum;
  /**
   * @format int64
   * @minimum 1
   */
  llm_context_size?: number | null;
  /**
   * @minLength 1
   * @maxLength 1024
   */
  llm_embedding_api_key?: string | null;
  llm_embedding_backend?: LlmEmbeddingBackendEnum | BlankEnum | NullEnum;
  /**
   * @format int64
   * @minimum 1
   */
  llm_embedding_chunk_size?: number | null;
  /** @maxLength 256 */
  llm_embedding_endpoint?: string | null;
  /** @maxLength 128 */
  llm_embedding_model?: string | null;
  /** @maxLength 256 */
  llm_endpoint?: string | null;
  /** @maxLength 128 */
  llm_model?: string | null;
  /** @maxLength 32 */
  llm_output_language?: string | null;
  /**
   * @format int64
   * @minimum 1
   */
  llm_request_timeout?: number | null;
  /** @minimum 0 */
  max_image_pixels?: number | null;
  mode?: ModeEnum | BlankEnum | NullEnum;
  output_type?: OutputTypeEnum | BlankEnum | NullEnum;
  /**
   * @format int64
   * @minimum 1
   */
  pages?: number | null;
  /**
   * @minLength 1
   * @maxLength 1024
   */
  remote_ocr_api_key?: string | null;
  /** @maxLength 256 */
  remote_ocr_endpoint?: string | null;
  remote_ocr_engine?: RemoteOcrEngineEnum | BlankEnum | NullEnum;
  remote_ocr_mode?: RemoteOcrModeEnum | BlankEnum | NullEnum;
  rotate_pages?: boolean | null;
  /** @minimum 0 */
  rotate_pages_threshold?: number | null;
  unpaper_clean?: UnpaperCleanEnum | BlankEnum | NullEnum;
  user_args?: unknown;
}

interface PatchedCorrespondentRequest {
  is_insensitive?: boolean;
  /** @maxLength 256 */
  match?: string;
  /** @minimum 0 */
  matching_algorithm?: MatchingAlgorithm;
  /**
   * @minLength 1
   * @maxLength 128
   */
  name?: string;
  owner?: number | null;
  set_permissions?: SetPermissionsRequest;
}

interface PatchedCustomFieldRequest {
  data_type?: DataTypeEnum;
  /** Extra data for the custom field, such as select options */
  extra_data?: unknown;
  /**
   * @minLength 1
   * @maxLength 128
   */
  name?: string;
}

/** Adds update nested feature */
interface PatchedDocumentRequest {
  /**
   * The position of this document in your physical document archive.
   * @format int64
   * @minimum 0
   * @maximum 4294967295
   */
  archive_serial_number?: number | null;
  /** The raw, text-only data of the document. This field is primarily used for searching. */
  content?: string;
  correspondent?: number | null;
  /** @format date */
  created?: string;
  /**
   * @format date
   * @deprecated
   */
  created_date?: string;
  custom_fields?: CustomFieldInstanceRequest[];
  document_type?: number | null;
  owner?: number | null;
  /** @default false */
  remove_inbox_tags?: boolean | null;
  set_permissions?: SetPermissionsRequest;
  storage_path?: number | null;
  tags?: number[];
  /** @maxLength 128 */
  title?: string;
}

interface PatchedDocumentTypeRequest {
  is_insensitive?: boolean;
  /** @maxLength 256 */
  match?: string;
  /** @minimum 0 */
  matching_algorithm?: MatchingAlgorithm;
  /**
   * @minLength 1
   * @maxLength 128
   */
  name?: string;
  owner?: number | null;
  set_permissions?: SetPermissionsRequest;
}

interface PatchedDocumentVersionLabelRequest {
  /** @maxLength 64 */
  version_label?: string | null;
}

interface PatchedGroupRequest {
  /**
   * @minLength 1
   * @maxLength 150
   */
  name?: string;
  permissions?: string[];
}

interface PatchedMailAccountRequest {
  /** @minimum 0 */
  account_type?: AccountTypeEnum;
  /**
   * The character set to use when communicating with the mail server, such as 'UTF-8' or 'US-ASCII'.
   * @minLength 1
   * @maxLength 256
   */
  character_set?: string;
  /**
   * The expiration date of the refresh token.
   * @format date-time
   */
  expiration?: string | null;
  imap_port?: number;
  /** @minimum 0 */
  imap_security?: ImapSecurityEnum;
  /**
   * @minLength 1
   * @maxLength 256
   */
  imap_server?: string;
  is_token?: boolean;
  /**
   * @minLength 1
   * @maxLength 256
   */
  name?: string;
  owner?: number | null;
  /** @minLength 1 */
  password?: string;
  set_permissions?: SetPermissionsRequest;
  /**
   * @minLength 1
   * @maxLength 256
   */
  username?: string;
}

interface PatchedMailRuleRequest {
  account?: number;
  /** @minimum 0 */
  action?: MailRuleActionEnum;
  /** @default "" */
  action_parameter?: string | null;
  assign_correspondent?: number | null;
  /** @minimum 0 */
  assign_correspondent_from?: AssignCorrespondentFromEnum;
  assign_document_type?: number | null;
  assign_owner_from_rule?: boolean;
  assign_tags?: (number | null)[];
  /** @minimum 0 */
  assign_title_from?: AssignTitleFromEnum;
  /**
   * Inline attachments include embedded images, so it's best to combine this option with a filename filter.
   *
   * * `1` - Only process attachments.
   * * `2` - Process all files, including 'inline' attachments.
   * @minimum 0
   */
  attachment_type?: AttachmentTypeEnum;
  /** @minimum 0 */
  consumption_scope?: ConsumptionScopeEnum;
  enabled?: boolean;
  /**
   * Do not consume documents which entirely match this filename if specified. Wildcards such as *.pdf or *invoice* are allowed. Case insensitive.
   * @maxLength 256
   */
  filter_attachment_filename_exclude?: string | null;
  /**
   * Only consume documents which entirely match this filename if specified. Wildcards such as *.pdf or *invoice* are allowed. Case insensitive.
   * @maxLength 256
   */
  filter_attachment_filename_include?: string | null;
  /** @maxLength 256 */
  filter_body?: string | null;
  /** @maxLength 256 */
  filter_from?: string | null;
  /** @maxLength 256 */
  filter_subject?: string | null;
  /** @maxLength 256 */
  filter_to?: string | null;
  /**
   * Subfolders must be separated by a delimiter, often a dot ('.') or slash ('/'), but it varies by mail server.
   * @minLength 1
   * @maxLength 256
   */
  folder?: string;
  /**
   * Specified in days.
   * @format int64
   * @minimum 0
   */
  maximum_age?: number;
  /**
   * @minLength 1
   * @maxLength 256
   */
  name?: string;
  order?: number;
  owner?: number | null;
  /** @minimum 0 */
  pdf_layout?: PdfLayoutEnum;
  set_permissions?: SetPermissionsRequest;
  /** If True, no further rules will be processed after this one if any document is queued. */
  stop_processing?: boolean;
}

interface PatchedOcrTemplateRequest {
  combine_formats?: {
    [key: string]: string;
  };
  enabled?: boolean;
  is_insensitive?: boolean;
  /** @maxLength 256 */
  match?: string;
  /** @minimum 0 */
  matching_algorithm?: WorkflowTriggerMatchingAlgorithmEnum;
  /**
   * @minLength 1
   * @maxLength 128
   */
  name?: string;
  owner?: number | null;
  /** Document used for previewing zones in the editor */
  sample_document?: number | null;
  set_permissions?: SetPermissionsRequest;
  /**
   * Height of the image the zones were drawn on (px)
   * @format int64
   * @minimum 1
   */
  source_height?: number;
  /**
   * Width of the image the zones were drawn on (px)
   * @format int64
   * @minimum 1
   */
  source_width?: number;
  zones?: OcrTemplateZoneRequest[];
}

interface PatchedProfileRequest {
  email?: string;
  /** @maxLength 150 */
  first_name?: string;
  /** @maxLength 150 */
  last_name?: string;
  /** @minLength 1 */
  password?: string;
}

interface PatchedSavedViewRequest {
  display_fields?: string[] | null;
  display_mode?: DisplayModeEnum | BlankEnum | NullEnum;
  filter_rules?: SavedViewFilterRuleRequest[];
  icon?: IconEnum;
  /**
   * @minLength 1
   * @maxLength 128
   */
  name?: string;
  owner?: number | null;
  /**
   * @format int64
   * @minimum 1
   */
  page_size?: number | null;
  set_permissions?: SetPermissionsRequest;
  /** @maxLength 128 */
  sort_field?: string | null;
  sort_reverse?: boolean;
}

interface PatchedStoragePathRequest {
  is_insensitive?: boolean;
  /** @maxLength 256 */
  match?: string;
  /** @minimum 0 */
  matching_algorithm?: MatchingAlgorithm;
  /**
   * @minLength 1
   * @maxLength 128
   */
  name?: string;
  owner?: number | null;
  /** @minLength 1 */
  path?: string;
  set_permissions?: SetPermissionsRequest;
}

interface PatchedTagRequest {
  /**
   * @minLength 1
   * @maxLength 7
   */
  color?: string;
  /** Marks this tag as an inbox tag: All newly consumed documents will be tagged with inbox tags. */
  is_inbox_tag?: boolean;
  is_insensitive?: boolean;
  /** @maxLength 256 */
  match?: string;
  /** @minimum 0 */
  matching_algorithm?: MatchingAlgorithm;
  /**
   * @minLength 1
   * @maxLength 128
   */
  name?: string;
  owner?: number | null;
  parent?: number | null;
  set_permissions?: SetPermissionsRequest;
}

interface PatchedUserRequest {
  /** @format date-time */
  date_joined?: string;
  email?: string;
  /** @maxLength 150 */
  first_name?: string;
  /** The groups this user belongs to. A user will get all permissions granted to each of their groups. */
  groups?: number[];
  /** Designates whether this user should be treated as active. Unselect this instead of deleting accounts. */
  is_active?: boolean;
  /** Designates whether the user can log into this admin site. */
  is_staff?: boolean;
  /** Designates that this user has all permissions without explicitly assigning them. */
  is_superuser?: boolean;
  /** @maxLength 150 */
  last_name?: string;
  /** @minLength 1 */
  password?: string;
  user_permissions?: string[];
  /**
   * Required. 150 characters or fewer. Letters, digits and @/./+/-/_ only.
   * @minLength 1
   * @maxLength 150
   * @pattern ^[\w.@+-]+$
   */
  username?: string;
}

interface PatchedWorkflowActionRequest {
  /** Create suggested tags, correspondents, document types and storage paths that do not already exist instead of skipping them. */
  ai_create_missing?: boolean;
  /** Apply suggestions even if the document already has a value for that field. Tags are always added to, never replaced. */
  ai_overwrite_existing?: boolean;
  /** Which of the AI-suggested fields to apply to the document. */
  ai_suggestion_fields?: unknown;
  assign_change_groups?: number[];
  assign_change_users?: number[];
  assign_correspondent?: number | null;
  assign_custom_fields?: number[];
  /** Optional values to assign to the custom fields. */
  assign_custom_fields_values?: unknown;
  assign_document_type?: number | null;
  assign_owner?: number | null;
  assign_storage_path?: number | null;
  assign_tags?: (number | null)[];
  /** Assign a document title, must  be a Jinja2 template, see documentation. */
  assign_title?: string | null;
  assign_view_groups?: number[];
  assign_view_users?: number[];
  email?: WorkflowActionEmailRequest | null;
  id?: number | null;
  /** Passwords to try when removing PDF protection. Separate with commas or new lines. */
  passwords?: unknown;
  remove_all_correspondents?: boolean;
  remove_all_custom_fields?: boolean;
  remove_all_document_types?: boolean;
  remove_all_owners?: boolean;
  remove_all_permissions?: boolean;
  remove_all_storage_paths?: boolean;
  remove_all_tags?: boolean;
  remove_change_groups?: number[];
  remove_change_users?: number[];
  remove_correspondents?: number[];
  remove_custom_fields?: number[];
  remove_document_types?: number[];
  remove_owners?: number[];
  remove_storage_paths?: number[];
  remove_tags?: number[];
  remove_view_groups?: number[];
  remove_view_users?: number[];
  /** @minimum 0 */
  type?: WorkflowActionTypeEnum;
  webhook?: WorkflowActionWebhookRequest | null;
}

interface PatchedWorkflowRequest {
  actions?: WorkflowActionRequest[];
  enabled?: boolean;
  /**
   * @minLength 1
   * @maxLength 256
   */
  name?: string;
  order?: number;
  triggers?: WorkflowTriggerRequest[];
}

interface PatchedWorkflowTriggerRequest {
  /** JSON-encoded custom field query expression. */
  filter_custom_field_query?: string | null;
  /**
   * Only consume documents which entirely match this filename if specified. Wildcards such as *.pdf or *invoice* are allowed. Case insensitive.
   * @maxLength 256
   */
  filter_filename?: string | null;
  filter_has_all_tags?: number[];
  filter_has_any_correspondents?: number[];
  filter_has_any_document_types?: number[];
  filter_has_any_storage_paths?: number[];
  filter_has_correspondent?: number | null;
  filter_has_document_type?: number | null;
  filter_has_not_correspondents?: number[];
  filter_has_not_document_types?: number[];
  filter_has_not_storage_paths?: number[];
  filter_has_not_tags?: number[];
  filter_has_storage_path?: number | null;
  filter_has_tags?: number[];
  filter_mailrule?: number | null;
  /**
   * Only consume documents with a path that matches this if specified. Wildcards specified as * are allowed. Case insensitive.
   * @maxLength 256
   */
  filter_path?: string | null;
  id?: number | null;
  is_insensitive?: boolean;
  /** @maxLength 256 */
  match?: string;
  /** @minimum 0 */
  matching_algorithm?: WorkflowTriggerMatchingAlgorithmEnum;
  schedule_date_custom_field?: number | null;
  /**
   * The field to check for a schedule trigger.
   *
   * * `added` - Added
   * * `created` - Created
   * * `modified` - Modified
   * * `custom_field` - Custom Field
   */
  schedule_date_field?: ScheduleDateFieldEnum;
  /** If the schedule should be recurring. */
  schedule_is_recurring?: boolean;
  /**
   * The number of days to offset the schedule trigger by.
   * @format int64
   */
  schedule_offset_days?: number;
  /**
   * The number of days between recurring schedule triggers.
   * @format int64
   * @minimum 1
   */
  schedule_recurring_interval_days?: number;
  /** @default [1,2,3] */
  sources?: SourcesEnum[];
  type?: WorkflowTriggerTypeEnum;
}

interface PdfEditOperationRequest {
  /** @minimum 0 */
  doc?: number;
  /** @minimum 1 */
  page: number;
  rotate?: number;
}

/**
 * * `0` - System default
 * * `1` - Text, then HTML
 * * `2` - HTML, then text
 * * `3` - HTML only
 * * `4` - Text only
 */
type PdfLayoutEnum = 0 | 1 | 2 | 3 | 4;

interface PermissionSet {
  groups?: number[] | null;
  users?: number[] | null;
}

interface PermissionSetRequest {
  groups?: number[] | null;
  users?: number[] | null;
}

interface PostDocumentRequest {
  /**
   * @format int64
   * @minimum 0
   * @maximum 4294967295
   */
  archive_serial_number?: number;
  correspondent?: number | null;
  /** @format date-time */
  created?: string | null;
  custom_fields?: unknown;
  /** A local file path; it must be inside PAPERLESS_MCP_UPLOAD_DIRS. */
  document: string;
  document_type?: number | null;
  from_webui?: boolean;
  storage_path?: number | null;
  tags?: number[];
  /** @minLength 1 */
  title?: string;
}

interface ProcessedMail {
  readonly error: string | null;
  readonly folder: string;
  readonly id: number;
  owner?: number | null;
  /** @format date-time */
  readonly processed: string;
  /** @format date-time */
  readonly received: string;
  readonly rule: number;
  readonly status: string;
  readonly subject: string;
  readonly uid: string;
}

interface Profile {
  readonly auth_token: string;
  email?: string;
  /** @maxLength 150 */
  first_name?: string;
  readonly has_usable_password: boolean;
  readonly is_mfa_enabled: boolean;
  /** @maxLength 150 */
  last_name?: string;
  password?: string;
  readonly social_accounts: SocialAccount[];
}

/** * `no_template` - no_template */
type ReasonEnum = "no_template";

interface RebuildBundleError {
  detail: string;
}

interface ReleaseNotes {
  /** GitHub release objects */
  releases: {
    [key: string]: unknown;
  }[];
  stars: number | null;
  version: string;
}

/** * `azureai` - Azure AI Document Intelligence */
type RemoteOcrEngineEnum = "azureai";

/**
 * * `always` - All supported documents
 * * `workflow_only` - Only when a workflow enables it
 */
type RemoteOcrModeEnum = "always" | "workflow_only";

interface RemoteVersion {
  update_available: boolean;
  version: string;
}

interface RemovePasswordDocumentsRequest {
  /** @default false */
  delete_original?: boolean;
  documents: number[];
  /** @default false */
  from_webui?: boolean;
  /** @default true */
  include_metadata?: boolean;
  /** @minLength 1 */
  password: string;
  /**
   * @minLength 1
   * @default "latest_version"
   */
  source_mode?: string;
  /** @default false */
  update_document?: boolean;
}

interface RemovePasswordDocumentsResult {
  result: string;
  task_id: string;
}

interface ReprocessDocumentsRequest {
  /** @default false */
  all?: boolean;
  documents?: number[];
  excluded_documents?: number[];
  filters?: {
    [key: string]: unknown;
  };
  /** @default false */
  from_webui?: boolean;
  /** @default false */
  remote_ocr?: boolean;
}

interface ReprocessDocumentsResult {
  result: string;
  task_id: string;
}

/**
 * * `OK` - OK
 * * `skipped` - skipped
 */
type ResultEnum = "OK" | "skipped";

interface RotateDocumentsRequest {
  /** @default false */
  all?: boolean;
  degrees: number;
  documents?: number[];
  excluded_documents?: number[];
  filters?: {
    [key: string]: unknown;
  };
  /** @default false */
  from_webui?: boolean;
  /**
   * @minLength 1
   * @default "latest_version"
   */
  source_mode?: string;
}

interface RotateDocumentsResult {
  result: string;
  task_id: string;
}

/**
 * * `0` - title contains
 * * `1` - content contains
 * * `2` - ASN is
 * * `3` - correspondent is
 * * `4` - document type is
 * * `5` - is in inbox
 * * `6` - has tag
 * * `7` - has any tag
 * * `8` - created before
 * * `9` - created after
 * * `10` - created year is
 * * `11` - created month is
 * * `12` - created day is
 * * `13` - added before
 * * `14` - added after
 * * `15` - modified before
 * * `16` - modified after
 * * `17` - does not have tag
 * * `18` - does not have ASN
 * * `19` - title or content contains
 * * `20` - fulltext query
 * * `21` - more like this
 * * `22` - has tags in
 * * `23` - ASN greater than
 * * `24` - ASN less than
 * * `25` - storage path is
 * * `26` - has correspondent in
 * * `27` - does not have correspondent in
 * * `28` - has document type in
 * * `29` - does not have document type in
 * * `30` - has storage path in
 * * `31` - does not have storage path in
 * * `32` - owner is
 * * `33` - has owner in
 * * `34` - does not have owner
 * * `35` - does not have owner in
 * * `36` - has custom field value
 * * `37` - is shared by me
 * * `38` - has custom fields
 * * `39` - has custom field in
 * * `40` - does not have custom field in
 * * `41` - does not have custom field
 * * `42` - custom fields query
 * * `43` - created to
 * * `44` - created from
 * * `45` - added to
 * * `46` - added from
 * * `47` - mime type is
 * * `48` - simple title search
 * * `49` - simple text search
 * * `50` - has duplicates
 */
type RuleTypeEnum = 0 | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 | 9 | 10 | 11 | 12 | 13 | 14 | 15 | 16 | 17 | 18 | 19 | 20 | 21 | 22 | 23 | 24 | 25 | 26 | 27 | 28 | 29 | 30 | 31 | 32 | 33 | 34 | 35 | 36 | 37 | 38 | 39 | 40 | 41 | 42 | 43 | 44 | 45 | 46 | 47 | 48 | 49 | 50;

interface RunTask {
  task_id: string;
}

interface RunTaskError {
  error: string;
}

interface RunTaskRequest {
  task_type: TaskTypeEnum;
}

interface RunZoneOcrDocumentsRequest {
  /** @default false */
  all?: boolean;
  documents?: number[];
  excluded_documents?: number[];
  filters?: {
    [key: string]: unknown;
  };
  /** @default false */
  from_webui?: boolean;
  template?: number | null;
}

interface RunZoneOcrDocumentsResult {
  result: string;
  task_id: string;
}

interface RunZoneOcrRequest {
  /** @default false */
  from_webui?: boolean;
  template?: number | null;
}

/** The response of queueing zone OCR on one document. */
interface RunZoneOcrResponse {
  /**
   * Present only when the run was skipped.
   *
   * * `no_template` - no_template
   */
  readonly reason: ReasonEnum;
  /**
   * OK when the run was queued, skipped when it was not.
   *
   * * `OK` - OK
   * * `skipped` - skipped
   */
  readonly result: ResultEnum;
  /** The queued task. Absent when the run was skipped. */
  readonly task_id: string;
}

interface SanityCheck {
  error: string;
  /** @format date-time */
  last_run: string;
  status: string;
}

interface SavedView {
  display_fields?: string[] | null;
  display_mode?: DisplayModeEnum | BlankEnum | NullEnum;
  filter_rules: SavedViewFilterRule[];
  icon?: IconEnum;
  readonly id: number;
  /** @maxLength 128 */
  name: string;
  owner?: number | null;
  /**
   * @format int64
   * @minimum 1
   */
  page_size?: number | null;
  readonly permissions: {
    change?: {
      groups?: number[];
      users?: number[];
    };
    view?: {
      groups?: number[];
      users?: number[];
    };
  };
  /** @maxLength 128 */
  sort_field?: string | null;
  sort_reverse?: boolean;
  readonly user_can_change: boolean;
}

interface SavedViewFilterRule {
  /** @minimum 0 */
  rule_type: RuleTypeEnum;
  /** @maxLength 255 */
  value?: string | null;
}

interface SavedViewFilterRuleRequest {
  /** @minimum 0 */
  rule_type: RuleTypeEnum;
  /** @maxLength 255 */
  value?: string | null;
}

interface SavedViewRequest {
  display_fields?: string[] | null;
  display_mode?: DisplayModeEnum | BlankEnum | NullEnum;
  filter_rules: SavedViewFilterRuleRequest[];
  icon?: IconEnum;
  /**
   * @minLength 1
   * @maxLength 128
   */
  name: string;
  owner?: number | null;
  /**
   * @format int64
   * @minimum 1
   */
  page_size?: number | null;
  set_permissions?: SetPermissionsRequest;
  /** @maxLength 128 */
  sort_field?: string | null;
  sort_reverse?: boolean;
}

/**
 * * `added` - Added
 * * `created` - Created
 * * `modified` - Modified
 * * `custom_field` - Custom Field
 */
type ScheduleDateFieldEnum = "added" | "created" | "modified" | "custom_field";

interface SearchResult {
  correspondents: Correspondent[];
  custom_fields: CustomField[];
  document_types: DocumentType[];
  documents: Document[];
  groups: Group[];
  mail_accounts: MailAccount[];
  mail_rules: MailRule[];
  saved_views: SavedView[];
  storage_paths: StoragePath[];
  tags: Tag[];
  total: number;
  users: User[];
  workflows: Workflow[];
}

interface SelectionData {
  selected_correspondents: CorrespondentCounts[];
  selected_custom_fields: CustomFieldCounts[];
  selected_document_types: DocumentTypeCounts[];
  selected_storage_paths: StoragePathCounts[];
  selected_tags: TagCounts[];
}

interface SetPermissions {
  change?: PermissionSet;
  view?: PermissionSet;
}

interface SetPermissionsRequest {
  change?: PermissionSetRequest;
  view?: PermissionSetRequest;
}

interface ShareLink {
  /** @format date-time */
  readonly created: string;
  document?: number;
  readonly document_title: string;
  /** @format date-time */
  expiration?: string | null;
  file_version?: FileVersionEnum;
  readonly id: number;
  /** @pattern ^[-a-zA-Z0-9_]+$ */
  readonly slug: string;
}

interface ShareLinkBundle {
  /** @format date-time */
  readonly built_at: string | null;
  /** @format date-time */
  readonly created: string;
  readonly document_count: number;
  readonly documents: number[];
  /** @format date-time */
  readonly expiration: string | null;
  file_version?: FileVersionEnum;
  readonly id: number;
  readonly last_error: unknown;
  readonly size_bytes: number | null;
  /** @pattern ^[-a-zA-Z0-9_]+$ */
  readonly slug: string;
  readonly status: ShareLinkBundleStatusEnum;
}

interface ShareLinkBundleRequest {
  document_ids: number[];
  /** @minimum 1 */
  expiration_days?: number | null;
  file_version?: FileVersionEnum;
}

/**
 * * `pending` - Pending
 * * `processing` - Processing
 * * `ready` - Ready
 * * `failed` - Failed
 */
type ShareLinkBundleStatusEnum = "pending" | "processing" | "ready" | "failed";

interface ShareLinkRequest {
  document?: number;
  /** @format date-time */
  expiration?: string | null;
  file_version?: FileVersionEnum;
}

interface SocialAccount {
  readonly id: number;
  readonly name: string;
  /** @maxLength 200 */
  provider: string;
}

interface SocialAccountProvider {
  login_url: string;
  name: string;
}

interface SocialAccountRequest {
  /**
   * @minLength 1
   * @maxLength 200
   */
  provider: string;
}

/**
 * * `1` - Consume Folder
 * * `2` - Api Upload
 * * `3` - Mail Fetch
 * * `4` - Web UI
 */
type SourcesEnum = 1 | 2 | 3 | 4;

interface Statistics {
  character_count: number;
  correspondent_count: number;
  current_asn: number;
  document_file_type_counts: MimeTypeCount[];
  document_type_count: number;
  documents_inbox: number | null;
  documents_total: number;
  /** The first inbox tag, kept for backwards compatibility */
  inbox_tag: number | null;
  inbox_tags: number[] | null;
  storage_path_count: number;
  tag_count: number;
}

interface Storage {
  available: number;
  total: number;
}

interface StoragePath {
  readonly document_count: number;
  readonly id: number;
  is_insensitive?: boolean;
  /** @maxLength 256 */
  match?: string;
  /** @minimum 0 */
  matching_algorithm?: MatchingAlgorithm;
  /** @maxLength 128 */
  name: string;
  owner?: number | null;
  path: string;
  readonly slug: string;
  readonly user_can_change: boolean;
}

interface StoragePathCounts {
  document_count: number;
  id: number;
}

interface StoragePathRequest {
  is_insensitive?: boolean;
  /** @maxLength 256 */
  match?: string;
  /** @minimum 0 */
  matching_algorithm?: MatchingAlgorithm;
  /**
   * @minLength 1
   * @maxLength 128
   */
  name: string;
  owner?: number | null;
  /** @minLength 1 */
  path: string;
  set_permissions?: SetPermissionsRequest;
}

interface StoragePathTestRequest {
  document: number;
  /** @minLength 1 */
  path: string;
}

interface Suggestions {
  correspondents: number[];
  dates: string[];
  document_types: number[];
  storage_paths: number[];
  tags: number[];
}

interface SystemStatus {
  classifier: Classifier;
  database: Database;
  index: Index;
  install_type: string;
  pngx_version: string;
  sanity_check: SanityCheck;
  server_os: string;
  storage: Storage;
  tasks: Tasks;
}

interface Tag {
  readonly children: number[];
  /** @maxLength 7 */
  color?: string;
  readonly document_count: number;
  readonly id: number;
  /** Marks this tag as an inbox tag: All newly consumed documents will be tagged with inbox tags. */
  is_inbox_tag?: boolean;
  is_insensitive?: boolean;
  /** @maxLength 256 */
  match?: string;
  /** @minimum 0 */
  matching_algorithm?: MatchingAlgorithm;
  /** @maxLength 128 */
  name: string;
  owner?: number | null;
  parent?: number | null;
  readonly slug: string;
  readonly text_color: string;
  readonly user_can_change: boolean;
}

interface TagCounts {
  document_count: number;
  id: number;
}

interface TagRequest {
  /**
   * @minLength 1
   * @maxLength 7
   */
  color?: string;
  /** Marks this tag as an inbox tag: All newly consumed documents will be tagged with inbox tags. */
  is_inbox_tag?: boolean;
  is_insensitive?: boolean;
  /** @maxLength 256 */
  match?: string;
  /** @minimum 0 */
  matching_algorithm?: MatchingAlgorithm;
  /**
   * @minLength 1
   * @maxLength 128
   */
  name: string;
  owner?: number | null;
  parent?: number | null;
  set_permissions?: SetPermissionsRequest;
}

/**
 * * `custom_field` - Custom field
 * * `title` - Title
 * * `asn` - Archive serial number
 * * `created` - Date created
 */
type TargetEnum = "custom_field" | "title" | "asn" | "created";

/** Task serializer for API v10+ using new field names. */
interface TaskSerializerV10 {
  readonly acknowledged: boolean;
  /** @format date-time */
  readonly date_created: string;
  /** @format date-time */
  readonly date_done: string | null;
  /** @format date-time */
  readonly date_started: string | null;
  /** Elapsed time from start to completion */
  readonly duration_seconds: number | null;
  readonly id: number;
  /** Structured input parameters for the task */
  readonly input_data: unknown;
  readonly owner: number | null;
  readonly related_document_ids: number[];
  /** Structured result data from task execution */
  readonly result_data: unknown;
  readonly status: TaskSerializerV10StatusEnum;
  readonly status_display: string;
  /** Celery task ID */
  readonly task_id: string;
  /**
   * The kind of work being performed
   *
   * * `consume_file` - Consume File
   * * `train_classifier` - Train Classifier
   * * `sanity_check` - Sanity Check
   * * `index_optimize` - Index Optimize
   * * `mail_fetch` - Mail Fetch
   * * `llm_index` - LLM Index
   * * `empty_trash` - Empty Trash
   * * `check_workflows` - Check Workflows
   * * `bulk_update` - Bulk Update
   * * `reprocess_document` - Reprocess Document
   * * `build_share_link` - Build Share Link
   * * `bulk_delete` - Bulk Delete
   * * `apply_ai_suggestions` - Apply AI Suggestions
   */
  readonly task_type: TaskTypeEnum;
  readonly task_type_display: string;
  /**
   * What initiated this task
   *
   * * `scheduled` - Scheduled
   * * `web_ui` - Web UI
   * * `api_upload` - API Upload
   * * `folder_consume` - Folder Consume
   * * `email_consume` - Email Consume
   * * `system` - System
   * * `manual` - Manual
   */
  readonly trigger_source: TriggerSourceEnum;
  readonly trigger_source_display: string;
  /** Time from task creation to worker pickup */
  readonly wait_time_seconds: number | null;
}

/**
 * * `pending` - Pending
 * * `started` - Started
 * * `success` - Success
 * * `failure` - Failure
 * * `revoked` - Revoked
 */
type TaskSerializerV10StatusEnum = "pending" | "started" | "success" | "failure" | "revoked";

interface TaskStatusCounts {
  all: number;
  completed: number;
  in_progress: number;
  needs_attention: number;
}

interface TaskSummary {
  avg_duration_seconds: number | null;
  avg_wait_time_seconds: number | null;
  failure_count: number;
  /** @format date-time */
  last_failure: string | null;
  /** @format date-time */
  last_run: string | null;
  /** @format date-time */
  last_success: string | null;
  pending_count: number;
  success_count: number;
  task_type: string;
  total_count: number;
}

/**
 * * `consume_file` - Consume File
 * * `train_classifier` - Train Classifier
 * * `sanity_check` - Sanity Check
 * * `index_optimize` - Index Optimize
 * * `mail_fetch` - Mail Fetch
 * * `llm_index` - LLM Index
 * * `empty_trash` - Empty Trash
 * * `check_workflows` - Check Workflows
 * * `bulk_update` - Bulk Update
 * * `reprocess_document` - Reprocess Document
 * * `build_share_link` - Build Share Link
 * * `bulk_delete` - Bulk Delete
 * * `apply_ai_suggestions` - Apply AI Suggestions
 */
type TaskTypeEnum = "consume_file" | "train_classifier" | "sanity_check" | "index_optimize" | "mail_fetch" | "llm_index" | "empty_trash" | "check_workflows" | "bulk_update" | "reprocess_document" | "build_share_link" | "bulk_delete" | "apply_ai_suggestions";

interface Tasks {
  celery_status: string;
  redis_error: string;
  redis_status: string;
  redis_url: string;
  summary: TasksSummaryOverview;
}

interface TasksSummaryOverview {
  days: number;
  failure_count: number;
  pending_count: number;
  success_count: number;
  total_count: number;
}

interface TotpActivation {
  /** Only returned when the code was valid */
  recovery_codes: string[] | null;
  success: boolean;
}

interface TotpSetup {
  /** QR code as an SVG */
  qr_svg: string;
  secret: string;
  url: string;
}

/**
 * * `none` - None
 * * `strip` - Strip whitespace
 * * `uppercase` - Uppercase
 * * `lowercase` - Lowercase
 * * `numeric` - Numeric only
 * * `strip_punctuation` - Remove leading/trailing punctuation
 * * `date` - Parse date
 * * `qr_code` - Read QR/barcode
 */
type TransformEnum = "none" | "strip" | "uppercase" | "lowercase" | "numeric" | "strip_punctuation" | "date" | "qr_code";

/**
 * * `restore` - restore
 * * `empty` - empty
 */
type TrashActionEnum = "restore" | "empty";

interface TrashActionResult {
  doc_ids: number[];
  result: string;
}

interface TrashRequest {
  action: TrashActionEnum;
  documents?: number[];
}

/**
 * * `scheduled` - Scheduled
 * * `web_ui` - Web UI
 * * `api_upload` - API Upload
 * * `folder_consume` - Folder Consume
 * * `email_consume` - Email Consume
 * * `system` - System
 * * `manual` - Manual
 */
type TriggerSourceEnum = "scheduled" | "web_ui" | "api_upload" | "folder_consume" | "email_consume" | "system" | "manual";

interface UiSettingsView {
  readonly id: number;
  settings?: {
    [key: string]: unknown;
  } | null;
}

interface UiSettingsViewRequest {
  settings?: {
    [key: string]: unknown;
  } | null;
}

/**
 * * `clean` - clean
 * * `clean-final` - clean-final
 * * `none` - none
 */
type UnpaperCleanEnum = "clean" | "clean-final" | "none";

interface UpdateDocumentVersionLabelResult {
  /** @format date-time */
  added: string;
  checksum?: string | null;
  id: number;
  is_root: boolean;
  version_index: number | null;
  version_label?: string | null;
}

interface User {
  /** @format date-time */
  date_joined?: string;
  email?: string;
  /** @maxLength 150 */
  first_name?: string;
  /** The groups this user belongs to. A user will get all permissions granted to each of their groups. */
  groups?: number[];
  readonly id: number;
  readonly inherited_permissions: string[];
  /** Designates whether this user should be treated as active. Unselect this instead of deleting accounts. */
  is_active?: boolean;
  readonly is_mfa_enabled: boolean;
  /** Designates whether the user can log into this admin site. */
  is_staff?: boolean;
  /** Designates that this user has all permissions without explicitly assigning them. */
  is_superuser?: boolean;
  /** @maxLength 150 */
  last_name?: string;
  password?: string;
  user_permissions?: string[];
  /**
   * Required. 150 characters or fewer. Letters, digits and @/./+/-/_ only.
   * @maxLength 150
   * @pattern ^[\w.@+-]+$
   */
  username: string;
}

interface UserRequest {
  /** @format date-time */
  date_joined?: string;
  email?: string;
  /** @maxLength 150 */
  first_name?: string;
  /** The groups this user belongs to. A user will get all permissions granted to each of their groups. */
  groups?: number[];
  /** Designates whether this user should be treated as active. Unselect this instead of deleting accounts. */
  is_active?: boolean;
  /** Designates whether the user can log into this admin site. */
  is_staff?: boolean;
  /** Designates that this user has all permissions without explicitly assigning them. */
  is_superuser?: boolean;
  /** @maxLength 150 */
  last_name?: string;
  /** @minLength 1 */
  password?: string;
  user_permissions?: string[];
  /**
   * Required. 150 characters or fewer. Letters, digits and @/./+/-/_ only.
   * @minLength 1
   * @maxLength 150
   * @pattern ^[\w.@+-]+$
   */
  username: string;
}

interface Workflow {
  actions: WorkflowAction[];
  enabled?: boolean;
  readonly id: number;
  /** @maxLength 256 */
  name: string;
  order?: number;
  triggers: WorkflowTrigger[];
}

interface WorkflowAction {
  /** Create suggested tags, correspondents, document types and storage paths that do not already exist instead of skipping them. */
  ai_create_missing?: boolean;
  /** Apply suggestions even if the document already has a value for that field. Tags are always added to, never replaced. */
  ai_overwrite_existing?: boolean;
  /** Which of the AI-suggested fields to apply to the document. */
  ai_suggestion_fields?: unknown;
  assign_change_groups?: number[];
  assign_change_users?: number[];
  assign_correspondent?: number | null;
  assign_custom_fields?: number[];
  /** Optional values to assign to the custom fields. */
  assign_custom_fields_values?: unknown;
  assign_document_type?: number | null;
  assign_owner?: number | null;
  assign_storage_path?: number | null;
  assign_tags?: (number | null)[];
  /** Assign a document title, must  be a Jinja2 template, see documentation. */
  assign_title?: string | null;
  assign_view_groups?: number[];
  assign_view_users?: number[];
  email?: WorkflowActionEmail | null;
  id?: number | null;
  /** Passwords to try when removing PDF protection. Separate with commas or new lines. */
  passwords?: unknown;
  remove_all_correspondents?: boolean;
  remove_all_custom_fields?: boolean;
  remove_all_document_types?: boolean;
  remove_all_owners?: boolean;
  remove_all_permissions?: boolean;
  remove_all_storage_paths?: boolean;
  remove_all_tags?: boolean;
  remove_change_groups?: number[];
  remove_change_users?: number[];
  remove_correspondents?: number[];
  remove_custom_fields?: number[];
  remove_document_types?: number[];
  remove_owners?: number[];
  remove_storage_paths?: number[];
  remove_tags?: number[];
  remove_view_groups?: number[];
  remove_view_users?: number[];
  /** @minimum 0 */
  type?: WorkflowActionTypeEnum;
  webhook?: WorkflowActionWebhook | null;
}

interface WorkflowActionEmail {
  /** The body (message) of the email, can include some placeholders, see documentation. */
  body: string;
  id?: number | null;
  include_document?: boolean;
  /**
   * The subject of the email, can include some placeholders, see documentation.
   * @maxLength 256
   */
  subject: string;
  /** The destination email addresses, comma separated. */
  to: string;
}

interface WorkflowActionEmailRequest {
  /**
   * The body (message) of the email, can include some placeholders, see documentation.
   * @minLength 1
   */
  body: string;
  id?: number | null;
  include_document?: boolean;
  /**
   * The subject of the email, can include some placeholders, see documentation.
   * @minLength 1
   * @maxLength 256
   */
  subject: string;
  /**
   * The destination email addresses, comma separated.
   * @minLength 1
   */
  to: string;
}

interface WorkflowActionRequest {
  /** Create suggested tags, correspondents, document types and storage paths that do not already exist instead of skipping them. */
  ai_create_missing?: boolean;
  /** Apply suggestions even if the document already has a value for that field. Tags are always added to, never replaced. */
  ai_overwrite_existing?: boolean;
  /** Which of the AI-suggested fields to apply to the document. */
  ai_suggestion_fields?: unknown;
  assign_change_groups?: number[];
  assign_change_users?: number[];
  assign_correspondent?: number | null;
  assign_custom_fields?: number[];
  /** Optional values to assign to the custom fields. */
  assign_custom_fields_values?: unknown;
  assign_document_type?: number | null;
  assign_owner?: number | null;
  assign_storage_path?: number | null;
  assign_tags?: (number | null)[];
  /** Assign a document title, must  be a Jinja2 template, see documentation. */
  assign_title?: string | null;
  assign_view_groups?: number[];
  assign_view_users?: number[];
  email?: WorkflowActionEmailRequest | null;
  id?: number | null;
  /** Passwords to try when removing PDF protection. Separate with commas or new lines. */
  passwords?: unknown;
  remove_all_correspondents?: boolean;
  remove_all_custom_fields?: boolean;
  remove_all_document_types?: boolean;
  remove_all_owners?: boolean;
  remove_all_permissions?: boolean;
  remove_all_storage_paths?: boolean;
  remove_all_tags?: boolean;
  remove_change_groups?: number[];
  remove_change_users?: number[];
  remove_correspondents?: number[];
  remove_custom_fields?: number[];
  remove_document_types?: number[];
  remove_owners?: number[];
  remove_storage_paths?: number[];
  remove_tags?: number[];
  remove_view_groups?: number[];
  remove_view_users?: number[];
  /** @minimum 0 */
  type?: WorkflowActionTypeEnum;
  webhook?: WorkflowActionWebhookRequest | null;
}

/**
 * * `1` - Assignment
 * * `2` - Removal
 * * `3` - Email
 * * `4` - Webhook
 * * `5` - Password removal
 * * `6` - Move to trash
 * * `7` - Remote OCR
 * * `8` - Apply AI suggestions
 */
type WorkflowActionTypeEnum = 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8;

interface WorkflowActionWebhook {
  as_json?: boolean;
  /** The body to send with the webhook URL if parameters not used. */
  body?: string | null;
  /** The headers to send with the webhook URL. */
  headers?: unknown;
  id?: number | null;
  include_document?: boolean;
  /** The parameters to send with the webhook URL if body not used. */
  params?: unknown;
  /**
   * The destination URL for the notification.
   * @maxLength 256
   */
  url: string;
  use_params?: boolean;
}

interface WorkflowActionWebhookRequest {
  as_json?: boolean;
  /** The body to send with the webhook URL if parameters not used. */
  body?: string | null;
  /** The headers to send with the webhook URL. */
  headers?: unknown;
  id?: number | null;
  include_document?: boolean;
  /** The parameters to send with the webhook URL if body not used. */
  params?: unknown;
  /**
   * The destination URL for the notification.
   * @minLength 1
   * @maxLength 256
   */
  url: string;
  use_params?: boolean;
}

interface WorkflowRequest {
  actions: WorkflowActionRequest[];
  enabled?: boolean;
  /**
   * @minLength 1
   * @maxLength 256
   */
  name: string;
  order?: number;
  triggers: WorkflowTriggerRequest[];
}

interface WorkflowTrigger {
  /** JSON-encoded custom field query expression. */
  filter_custom_field_query?: string | null;
  /**
   * Only consume documents which entirely match this filename if specified. Wildcards such as *.pdf or *invoice* are allowed. Case insensitive.
   * @maxLength 256
   */
  filter_filename?: string | null;
  filter_has_all_tags?: number[];
  filter_has_any_correspondents?: number[];
  filter_has_any_document_types?: number[];
  filter_has_any_storage_paths?: number[];
  filter_has_correspondent?: number | null;
  filter_has_document_type?: number | null;
  filter_has_not_correspondents?: number[];
  filter_has_not_document_types?: number[];
  filter_has_not_storage_paths?: number[];
  filter_has_not_tags?: number[];
  filter_has_storage_path?: number | null;
  filter_has_tags?: number[];
  filter_mailrule?: number | null;
  /**
   * Only consume documents with a path that matches this if specified. Wildcards specified as * are allowed. Case insensitive.
   * @maxLength 256
   */
  filter_path?: string | null;
  id?: number | null;
  is_insensitive?: boolean;
  /** @maxLength 256 */
  match?: string;
  /** @minimum 0 */
  matching_algorithm?: WorkflowTriggerMatchingAlgorithmEnum;
  schedule_date_custom_field?: number | null;
  /**
   * The field to check for a schedule trigger.
   *
   * * `added` - Added
   * * `created` - Created
   * * `modified` - Modified
   * * `custom_field` - Custom Field
   */
  schedule_date_field?: ScheduleDateFieldEnum;
  /** If the schedule should be recurring. */
  schedule_is_recurring?: boolean;
  /**
   * The number of days to offset the schedule trigger by.
   * @format int64
   */
  schedule_offset_days?: number;
  /**
   * The number of days between recurring schedule triggers.
   * @format int64
   * @minimum 1
   */
  schedule_recurring_interval_days?: number;
  /** @default [1,2,3] */
  sources?: SourcesEnum[];
  type: WorkflowTriggerTypeEnum;
}

/**
 * * `0` - None
 * * `1` - Any word
 * * `2` - All words
 * * `3` - Exact match
 * * `4` - Regular expression
 * * `5` - Fuzzy word
 */
type WorkflowTriggerMatchingAlgorithmEnum = 0 | 1 | 2 | 3 | 4 | 5;

interface WorkflowTriggerRequest {
  /** JSON-encoded custom field query expression. */
  filter_custom_field_query?: string | null;
  /**
   * Only consume documents which entirely match this filename if specified. Wildcards such as *.pdf or *invoice* are allowed. Case insensitive.
   * @maxLength 256
   */
  filter_filename?: string | null;
  filter_has_all_tags?: number[];
  filter_has_any_correspondents?: number[];
  filter_has_any_document_types?: number[];
  filter_has_any_storage_paths?: number[];
  filter_has_correspondent?: number | null;
  filter_has_document_type?: number | null;
  filter_has_not_correspondents?: number[];
  filter_has_not_document_types?: number[];
  filter_has_not_storage_paths?: number[];
  filter_has_not_tags?: number[];
  filter_has_storage_path?: number | null;
  filter_has_tags?: number[];
  filter_mailrule?: number | null;
  /**
   * Only consume documents with a path that matches this if specified. Wildcards specified as * are allowed. Case insensitive.
   * @maxLength 256
   */
  filter_path?: string | null;
  id?: number | null;
  is_insensitive?: boolean;
  /** @maxLength 256 */
  match?: string;
  /** @minimum 0 */
  matching_algorithm?: WorkflowTriggerMatchingAlgorithmEnum;
  schedule_date_custom_field?: number | null;
  /**
   * The field to check for a schedule trigger.
   *
   * * `added` - Added
   * * `created` - Created
   * * `modified` - Modified
   * * `custom_field` - Custom Field
   */
  schedule_date_field?: ScheduleDateFieldEnum;
  /** If the schedule should be recurring. */
  schedule_is_recurring?: boolean;
  /**
   * The number of days to offset the schedule trigger by.
   * @format int64
   */
  schedule_offset_days?: number;
  /**
   * The number of days between recurring schedule triggers.
   * @format int64
   * @minimum 1
   */
  schedule_recurring_interval_days?: number;
  /** @default [1,2,3] */
  sources?: SourcesEnum[];
  type: WorkflowTriggerTypeEnum;
}

/**
 * * `1` - Consumption Started
 * * `2` - Document Added
 * * `3` - Document Updated
 * * `4` - Scheduled
 * * `5` - Manual
 */
type WorkflowTriggerTypeEnum = 1 | 2 | 3 | 4 | 5;

interface Api {
  /**
   * Acknowledge a list of tasks, or all visible unacknowledged tasks
   *
   * POST /api/tasks/acknowledge/
   */
  acknowledge_tasks(params?: {}, body?: AcknowledgeTasksViewRequest): Promise<AcknowledgeTasks>;

  /**
   * Download multiple documents as a ZIP archive.
   *
   * POST /api/documents/bulk_download/
   */
  bulk_download(params?: {}, body?: BulkDownloadRequest): Promise<DownloadedFile>;

  /**
   * Perform a bulk edit operation on a list of documents
   *
   * POST /api/documents/bulk_edit/
   */
  bulk_edit(params: {}, body: BulkEditRequest): Promise<BulkEditDocumentsResult>;

  /**
   * Perform a bulk edit operation on a list of objects
   *
   * POST /api/bulk_edit_objects/
   */
  bulk_edit_objects(params: {}, body: BulkEditObjectsRequest): Promise<BulkEditResult>;

  /** DELETE /api/config/{id}/ */
  config_destroy(params: {
    /** A unique integer value identifying this paperless application settings. */
    id: number;
  }): Promise<void>;

  /**
   * Get the application configuration
   *
   * GET /api/config/
   */
  config_list(params?: {}): Promise<ApplicationConfiguration[]>;

  /** PATCH /api/config/{id}/ */
  config_partial_update(params: {
    /** A unique integer value identifying this paperless application settings. */
    id: number;
  }, body?: PatchedApplicationConfigurationRequest): Promise<ApplicationConfiguration>;

  /** GET /api/config/{id}/ */
  config_retrieve(params: {
    /** A unique integer value identifying this paperless application settings. */
    id: number;
  }): Promise<ApplicationConfiguration>;

  /** PUT /api/config/{id}/ */
  config_update(params: {
    /** A unique integer value identifying this paperless application settings. */
    id: number;
  }, body: ApplicationConfigurationRequest): Promise<ApplicationConfiguration>;

  /** POST /api/correspondents/ */
  correspondents_create(params: {}, body: CorrespondentRequest): Promise<Correspondent>;

  /** DELETE /api/correspondents/{id}/ */
  correspondents_destroy(params: {
    /** A unique integer value identifying this correspondent. */
    id: number;
  }): Promise<void>;

  /** GET /api/correspondents/ */
  correspondents_list(params?: {
    full_perms?: boolean;
    id?: number;
    /** Multiple values may be separated by commas. */
    id__in?: number[];
    name__icontains?: string;
    name__iendswith?: string;
    name__iexact?: string;
    name__istartswith?: string;
    /** Which field to use when ordering the results. */
    ordering?: string;
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
  }): Promise<PaginatedCorrespondentList>;

  /** PATCH /api/correspondents/{id}/ */
  correspondents_partial_update(params: {
    /** A unique integer value identifying this correspondent. */
    id: number;
  }, body?: PatchedCorrespondentRequest): Promise<Correspondent>;

  /** GET /api/correspondents/{id}/ */
  correspondents_retrieve(params: {
    full_perms?: boolean;
    /** A unique integer value identifying this correspondent. */
    id: number;
  }): Promise<Correspondent>;

  /** PUT /api/correspondents/{id}/ */
  correspondents_update(params: {
    /** A unique integer value identifying this correspondent. */
    id: number;
  }, body: CorrespondentRequest): Promise<Correspondent>;

  /** POST /api/custom_fields/ */
  custom_fields_create(params: {}, body: CustomFieldRequest): Promise<CustomField>;

  /** DELETE /api/custom_fields/{id}/ */
  custom_fields_destroy(params: {
    /** A unique integer value identifying this custom field. */
    id: number;
  }): Promise<void>;

  /** GET /api/custom_fields/ */
  custom_fields_list(params?: {
    id?: number;
    /** Multiple values may be separated by commas. */
    id__in?: number[];
    name__icontains?: string;
    name__iendswith?: string;
    name__iexact?: string;
    name__istartswith?: string;
    /** Which field to use when ordering the results. */
    ordering?: string;
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
  }): Promise<PaginatedCustomFieldList>;

  /** PATCH /api/custom_fields/{id}/ */
  custom_fields_partial_update(params: {
    /** A unique integer value identifying this custom field. */
    id: number;
  }, body?: PatchedCustomFieldRequest): Promise<CustomField>;

  /** GET /api/custom_fields/{id}/ */
  custom_fields_retrieve(params: {
    /** A unique integer value identifying this custom field. */
    id: number;
  }): Promise<CustomField>;

  /** PUT /api/custom_fields/{id}/ */
  custom_fields_update(params: {
    /** A unique integer value identifying this custom field. */
    id: number;
  }, body: CustomFieldRequest): Promise<CustomField>;

  /**
   * View share links for the document
   *
   * GET /api/documents/{id}/share_links/
   */
  document_share_links(params: {
    id: number;
  }): Promise<{
    /** @format date-time */
    created?: string;
    /** @format date-time */
    expiration?: string;
    id?: number;
    slug?: string;
  }[]>;

  /** POST /api/document_types/ */
  document_types_create(params: {}, body: DocumentTypeRequest): Promise<DocumentType>;

  /** DELETE /api/document_types/{id}/ */
  document_types_destroy(params: {
    /** A unique integer value identifying this document type. */
    id: number;
  }): Promise<void>;

  /** GET /api/document_types/ */
  document_types_list(params?: {
    full_perms?: boolean;
    id?: number;
    /** Multiple values may be separated by commas. */
    id__in?: number[];
    name__icontains?: string;
    name__iendswith?: string;
    name__iexact?: string;
    name__istartswith?: string;
    /** Which field to use when ordering the results. */
    ordering?: string;
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
  }): Promise<PaginatedDocumentTypeList>;

  /** PATCH /api/document_types/{id}/ */
  document_types_partial_update(params: {
    /** A unique integer value identifying this document type. */
    id: number;
  }, body?: PatchedDocumentTypeRequest): Promise<DocumentType>;

  /** GET /api/document_types/{id}/ */
  document_types_retrieve(params: {
    full_perms?: boolean;
    /** A unique integer value identifying this document type. */
    id: number;
  }): Promise<DocumentType>;

  /** PUT /api/document_types/{id}/ */
  document_types_update(params: {
    /** A unique integer value identifying this document type. */
    id: number;
  }, body: DocumentTypeRequest): Promise<DocumentType>;

  /**
   * View AI suggestions for the document
   *
   * GET /api/documents/{id}/ai_suggestions/
   */
  documents_ai_suggestions_retrieve(params: {
    /** A unique integer value identifying this document. */
    id: number;
  }): Promise<AISuggestions>;

  /** POST /api/documents/chat/ */
  documents_chat_create(params: {}, body: ChatStreamingRequest): Promise<ChatStreaming>;

  /**
   * Move selected documents to trash
   *
   * POST /api/documents/delete/
   */
  documents_delete(params?: {}, body?: DeleteDocumentsRequest): Promise<DeleteDocumentsResult>;

  /** DELETE /api/documents/{id}/versions/{version_id}/ */
  documents_delete_version(params: {
    /** A unique integer value identifying this document. */
    id: number;
    version_id: number;
  }): Promise<void>;

  /** DELETE /api/documents/{id}/ */
  documents_destroy(params: {
    /** A unique integer value identifying this document. */
    id: number;
  }): Promise<void>;

  /**
   * Download the document
   *
   * GET /api/documents/{id}/download/
   */
  documents_download_retrieve(params: {
    /** Whether or not to use the filename on disk */
    follow_formatting?: boolean;
    /** A unique integer value identifying this document. */
    id: number;
    original?: boolean;
  }): Promise<DownloadedFile>;

  /**
   * Perform PDF edit operations on a selected document
   *
   * POST /api/documents/edit_pdf/
   */
  documents_edit_pdf(params: {}, body: EditPdfDocumentsRequest): Promise<EditPdfDocumentsResult>;

  /**
   * Email the document to one or more recipients as an attachment.
   *
   * POST /api/documents/{id}/email/
   * @deprecated
   */
  documents_email_document(params: {
    /** A unique integer value identifying this document. */
    id: number;
  }, body: EmailDocumentRequestRequest): Promise<EmailDocumentResponse>;

  /**
   * View the document history
   *
   * GET /api/documents/{id}/history/
   */
  documents_history_list(params: {
    /** A unique integer value identifying this document. */
    id: number;
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
  }): Promise<PaginatedLogEntryList>;

  /**
   * Document views including search
   *
   * GET /api/documents/
   */
  documents_list(params?: {
    /** @format date */
    added__date__gt?: string;
    /** @format date */
    added__date__gte?: string;
    /** @format date */
    added__date__lt?: string;
    /** @format date */
    added__date__lte?: string;
    added__day?: number;
    /** @format date-time */
    added__gt?: string;
    /** @format date-time */
    added__gte?: string;
    /** @format date-time */
    added__lt?: string;
    /** @format date-time */
    added__lte?: string;
    added__month?: number;
    added__year?: number;
    archive_serial_number?: number;
    archive_serial_number__gt?: number;
    archive_serial_number__gte?: number;
    archive_serial_number__isnull?: boolean;
    archive_serial_number__lt?: number;
    archive_serial_number__lte?: number;
    checksum__icontains?: string;
    checksum__iendswith?: string;
    checksum__iexact?: string;
    checksum__istartswith?: string;
    /** @minLength 1 */
    content__icontains?: string;
    /** @minLength 1 */
    content__iendswith?: string;
    /** @minLength 1 */
    content__iexact?: string;
    /** @minLength 1 */
    content__istartswith?: string;
    correspondent__id?: number;
    /** Multiple values may be separated by commas. */
    correspondent__id__in?: number[];
    correspondent__id__none?: number[];
    correspondent__isnull?: boolean;
    correspondent__name__icontains?: string;
    correspondent__name__iendswith?: string;
    correspondent__name__iexact?: string;
    correspondent__name__istartswith?: string;
    /** @format date */
    created__date__gt?: string;
    /** @format date */
    created__date__gte?: string;
    /** @format date */
    created__date__lt?: string;
    /** @format date */
    created__date__lte?: string;
    created__day?: number;
    /** @format date */
    created__gt?: string;
    /** @format date */
    created__gte?: string;
    /** @format date */
    created__lt?: string;
    /** @format date */
    created__lte?: string;
    created__month?: number;
    created__year?: number;
    /** @minLength 1 */
    custom_field_query?: string;
    /** @minLength 1 */
    custom_fields__icontains?: string;
    custom_fields__id__all?: number[];
    custom_fields__id__in?: number[];
    custom_fields__id__none?: number[];
    document_type__id?: number;
    /** Multiple values may be separated by commas. */
    document_type__id__in?: number[];
    document_type__id__none?: number[];
    document_type__isnull?: boolean;
    document_type__name__icontains?: string;
    document_type__name__iendswith?: string;
    document_type__name__iexact?: string;
    document_type__name__istartswith?: string;
    fields?: string[];
    full_perms?: boolean;
    /** Has custom field */
    has_custom_fields?: boolean;
    has_duplicates?: boolean;
    id?: number;
    /** Multiple values may be separated by commas. */
    id__in?: number[];
    is_in_inbox?: boolean;
    /** Is tagged */
    is_tagged?: boolean;
    mime_type?: string;
    /** @format date */
    modified__date__gt?: string;
    /** @format date */
    modified__date__gte?: string;
    /** @format date */
    modified__date__lt?: string;
    /** @format date */
    modified__date__lte?: string;
    modified__day?: number;
    /** @format date-time */
    modified__gt?: string;
    /** @format date-time */
    modified__gte?: string;
    /** @format date-time */
    modified__lt?: string;
    /** @format date-time */
    modified__lte?: string;
    modified__month?: number;
    modified__year?: number;
    /** Which field to use when ordering the results. */
    ordering?: string;
    original_filename__icontains?: string;
    original_filename__iendswith?: string;
    original_filename__iexact?: string;
    original_filename__istartswith?: string;
    owner__id?: number;
    /** Multiple values may be separated by commas. */
    owner__id__in?: number[];
    owner__id__none?: number[];
    owner__isnull?: boolean;
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
    /** Advanced Tantivy search query string */
    query?: string;
    /** A search term. */
    search?: string;
    shared_by__id?: boolean;
    storage_path__id?: number;
    /** Multiple values may be separated by commas. */
    storage_path__id__in?: number[];
    storage_path__id__none?: number[];
    storage_path__isnull?: boolean;
    storage_path__name__icontains?: string;
    storage_path__name__iendswith?: string;
    storage_path__name__iexact?: string;
    storage_path__name__istartswith?: string;
    tags__id?: number;
    tags__id__all?: number[];
    tags__id__in?: number[];
    tags__id__none?: number[];
    tags__name__icontains?: string;
    tags__name__iendswith?: string;
    tags__name__iexact?: string;
    tags__name__istartswith?: string;
    /** Simple Tantivy-backed text search query string */
    text?: string;
    title__icontains?: string;
    title__iendswith?: string;
    title__iexact?: string;
    title__istartswith?: string;
    /** @minLength 1 */
    title_content?: string;
    /** Simple Tantivy-backed title-only search query string */
    title_search?: string;
  }): Promise<PaginatedDocumentList>;

  /**
   * Merge selected documents into a new document
   *
   * POST /api/documents/merge/
   */
  documents_merge(params: {}, body: MergeDocumentsRequest): Promise<MergeDocumentsResult>;

  /**
   * Merge selected documents as versions of a chosen root document
   *
   * POST /api/documents/merge_as_versions/
   */
  documents_merge_as_versions(params: {}, body: MergeDocumentsAsVersionsRequest): Promise<MergeDocumentsAsVersionsResult>;

  /**
   * View the document metadata
   *
   * GET /api/documents/{id}/metadata/
   */
  documents_metadata_retrieve(params: {
    /** A unique integer value identifying this document. */
    id: number;
  }): Promise<Metadata>;

  /**
   * Get the next available Archive Serial Number (ASN) for a new document
   *
   * GET /api/documents/next_asn/
   */
  documents_next_asn_retrieve(params?: {}): Promise<number>;

  /**
   * View, add, or delete notes for the document
   *
   * POST /api/documents/{id}/notes/
   */
  documents_notes_create(params: {
    /** A unique integer value identifying this document. */
    id: number;
  }, body: NoteCreateRequest): Promise<Notes[]>;

  /**
   * View, add, or delete notes for the document
   *
   * DELETE /api/documents/{id}/notes/
   */
  documents_notes_destroy(params: {
    /** A unique integer value identifying this document. */
    id: number;
  }): Promise<Notes[]>;

  /**
   * View, add, or delete notes for the document
   *
   * GET /api/documents/{id}/notes/
   */
  documents_notes_list(params: {
    /** A unique integer value identifying this document. */
    id: number;
  }): Promise<Notes[]>;

  /** PATCH /api/documents/{id}/ */
  documents_partial_update(params: {
    /** A unique integer value identifying this document. */
    id: number;
  }, body?: PatchedDocumentRequest): Promise<Document>;

  /**
   * Upload a document via the API
   *
   * POST /api/documents/post_document/
   */
  documents_post_document_create(params: {}, body: PostDocumentRequest): Promise<string>;

  /**
   * View the document preview
   *
   * GET /api/documents/{id}/preview/
   */
  documents_preview_retrieve(params: {
    /** A unique integer value identifying this document. */
    id: number;
  }): Promise<DownloadedFile>;

  /**
   * Remove password protection from selected PDFs
   *
   * POST /api/documents/remove_password/
   */
  documents_remove_password(params: {}, body: RemovePasswordDocumentsRequest): Promise<RemovePasswordDocumentsResult>;

  /**
   * Reprocess selected documents
   *
   * POST /api/documents/reprocess/
   */
  documents_reprocess(params?: {}, body?: ReprocessDocumentsRequest): Promise<ReprocessDocumentsResult>;

  /**
   * Retrieve a single document
   *
   * GET /api/documents/{id}/
   */
  documents_retrieve(params: {
    fields?: string[];
    full_perms?: boolean;
    /** A unique integer value identifying this document. */
    id: number;
  }): Promise<Document>;

  /** GET /api/documents/{id}/root/ */
  documents_root(params: {
    /** A unique integer value identifying this document. */
    id: number;
  }): Promise<DocumentRootResponse>;

  /**
   * Rotate one or more documents
   *
   * POST /api/documents/rotate/
   */
  documents_rotate(params: {}, body: RotateDocumentsRequest): Promise<RotateDocumentsResult>;

  /**
   * Queue zone-based OCR extraction on this document, with the given
   * template or with every template that matches it. The file version
   * given by the version parameter is run when it is not the root
   * document. Responds with the task id, or skipped when no template
   * applies.
   *
   * POST /api/documents/{id}/run-zone-ocr/
   */
  documents_run_zone_ocr(params: {
    /** A unique integer value identifying this document. */
    id: number;
    /** File version ID. Defaults to the latest version. */
    version?: number;
  }, body?: RunZoneOcrRequest): Promise<RunZoneOcrResponse>;

  /**
   * Run OCR template zone extraction on selected documents
   *
   * POST /api/documents/run_zone_ocr/
   */
  documents_run_zone_ocr_bulk(params?: {}, body?: RunZoneOcrDocumentsRequest): Promise<RunZoneOcrDocumentsResult>;

  /**
   * Get selection data for the selected documents
   *
   * POST /api/documents/selection_data/
   */
  documents_selection_data_create(params?: {}, body?: DocumentSelectionRequest): Promise<SelectionData>;

  /**
   * View suggestions for the document
   *
   * GET /api/documents/{id}/suggestions/
   */
  documents_suggestions_retrieve(params: {
    /** A unique integer value identifying this document. */
    id: number;
  }): Promise<Suggestions>;

  /**
   * View the document thumbnail
   *
   * GET /api/documents/{id}/thumb/
   */
  documents_thumb_retrieve(params: {
    /** A unique integer value identifying this document. */
    id: number;
  }): Promise<DownloadedFile>;

  /** PUT /api/documents/{id}/ */
  documents_update(params: {
    /** A unique integer value identifying this document. */
    id: number;
  }, body: DocumentRequest): Promise<Document>;

  /** POST /api/documents/{id}/update_version/ */
  documents_update_version(params: {
    /** A unique integer value identifying this document. */
    id: number;
  }, body: DocumentVersionRequest): Promise<string>;

  /** PATCH /api/documents/{id}/versions/{version_id}/ */
  documents_update_version_label(params: {
    /** A unique integer value identifying this document. */
    id: number;
    version_id: number;
  }, body?: PatchedDocumentVersionLabelRequest): Promise<UpdateDocumentVersionLabelResult>;

  /**
   * Email one or more documents as attachments to one or more recipients.
   *
   * POST /api/documents/email/
   */
  email_documents(params: {}, body: EmailRequest): Promise<EmailDocumentsResponse>;

  /** POST /api/groups/ */
  groups_create(params: {}, body: GroupRequest): Promise<Group>;

  /** DELETE /api/groups/{id}/ */
  groups_destroy(params: {
    /** A unique integer value identifying this group. */
    id: number;
  }): Promise<void>;

  /** GET /api/groups/ */
  groups_list(params?: {
    name__icontains?: string;
    name__iendswith?: string;
    name__iexact?: string;
    name__istartswith?: string;
    /** Which field to use when ordering the results. */
    ordering?: string;
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
  }): Promise<PaginatedGroupList>;

  /** PATCH /api/groups/{id}/ */
  groups_partial_update(params: {
    /** A unique integer value identifying this group. */
    id: number;
  }, body?: PatchedGroupRequest): Promise<Group>;

  /** GET /api/groups/{id}/ */
  groups_retrieve(params: {
    /** A unique integer value identifying this group. */
    id: number;
  }): Promise<Group>;

  /** PUT /api/groups/{id}/ */
  groups_update(params: {
    /** A unique integer value identifying this group. */
    id: number;
  }, body: GroupRequest): Promise<Group>;

  /**
   * Logs view
   *
   * GET /api/logs/
   */
  logs_list(params?: {}): Promise<string[]>;

  /**
   * Manually process the selected mail account for new messages.
   *
   * POST /api/mail_accounts/{id}/process/
   */
  mail_account_process(params: {
    /** A unique integer value identifying this mail account. */
    id: number;
  }, body: MailAccountRequest): Promise<MailAccountProcessResponse>;

  /**
   * Test a mail account
   *
   * POST /api/mail_accounts/test/
   */
  mail_account_test(params: {}, body: MailAccountRequest): Promise<MailAccountTestResponse>;

  /** POST /api/mail_accounts/ */
  mail_accounts_create(params: {}, body: MailAccountRequest): Promise<MailAccount>;

  /** DELETE /api/mail_accounts/{id}/ */
  mail_accounts_destroy(params: {
    /** A unique integer value identifying this mail account. */
    id: number;
  }): Promise<void>;

  /** GET /api/mail_accounts/ */
  mail_accounts_list(params?: {
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
  }): Promise<PaginatedMailAccountList>;

  /** PATCH /api/mail_accounts/{id}/ */
  mail_accounts_partial_update(params: {
    /** A unique integer value identifying this mail account. */
    id: number;
  }, body?: PatchedMailAccountRequest): Promise<MailAccount>;

  /** GET /api/mail_accounts/{id}/ */
  mail_accounts_retrieve(params: {
    /** A unique integer value identifying this mail account. */
    id: number;
  }): Promise<MailAccount>;

  /** PUT /api/mail_accounts/{id}/ */
  mail_accounts_update(params: {
    /** A unique integer value identifying this mail account. */
    id: number;
  }, body: MailAccountRequest): Promise<MailAccount>;

  /** POST /api/mail_rules/ */
  mail_rules_create(params: {}, body: MailRuleRequest): Promise<MailRule>;

  /** DELETE /api/mail_rules/{id}/ */
  mail_rules_destroy(params: {
    /** A unique integer value identifying this mail rule. */
    id: number;
  }): Promise<void>;

  /** GET /api/mail_rules/ */
  mail_rules_list(params?: {
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
  }): Promise<PaginatedMailRuleList>;

  /** PATCH /api/mail_rules/{id}/ */
  mail_rules_partial_update(params: {
    /** A unique integer value identifying this mail rule. */
    id: number;
  }, body?: PatchedMailRuleRequest): Promise<MailRule>;

  /** GET /api/mail_rules/{id}/ */
  mail_rules_retrieve(params: {
    /** A unique integer value identifying this mail rule. */
    id: number;
  }): Promise<MailRule>;

  /** PUT /api/mail_rules/{id}/ */
  mail_rules_update(params: {
    /** A unique integer value identifying this mail rule. */
    id: number;
  }, body: MailRuleRequest): Promise<MailRule>;

  /**
   * Callback view for OAuth2 authentication. Redirects back to the frontend, with the outcome in the query string
   *
   * GET /api/oauth/callback/
   */
  oauth_callback_retrieve(params: {
    /**
     * Authorization code returned by the OAuth provider
     * @minLength 1
     */
    code: string;
    /** Granted scopes, sent by Gmail but not by Outlook */
    scope?: string;
    /**
     * State value, must match the one stored in the session
     * @minLength 1
     */
    state: string;
  }): Promise<void>;

  /**
   * CRUD for OCR templates with zone definitions.
   *
   * POST /api/ocr_templates/
   */
  ocr_templates_create(params: {}, body: OcrTemplateRequest): Promise<OcrTemplate>;

  /**
   * CRUD for OCR templates with zone definitions.
   *
   * DELETE /api/ocr_templates/{id}/
   */
  ocr_templates_destroy(params: {
    /** A unique integer value identifying this OCR template. */
    id: number;
  }): Promise<void>;

  /**
   * Render a page for the template editor's zone overlay. The page in the URL is
   * 1-based, like a zone's page.
   *
   * GET /api/ocr_templates/document-page-image/{doc_id}/{page}/
   */
  ocr_templates_document_page_image_retrieve(params: {
    doc_id: number;
    /**
     * 1-based page number
     * @minimum 1
     */
    page: number;
  }): Promise<DownloadedFile>;

  /**
   * CRUD for OCR templates with zone definitions.
   *
   * GET /api/ocr_templates/
   */
  ocr_templates_list(params?: {
    /** Which field to use when ordering the results. */
    ordering?: string;
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
  }): Promise<PaginatedOcrTemplateList>;

  /**
   * CRUD for OCR templates with zone definitions.
   *
   * PATCH /api/ocr_templates/{id}/
   */
  ocr_templates_partial_update(params: {
    /** A unique integer value identifying this OCR template. */
    id: number;
  }, body?: PatchedOcrTemplateRequest): Promise<OcrTemplate>;

  /**
   * CRUD for OCR templates with zone definitions.
   *
   * GET /api/ocr_templates/{id}/
   */
  ocr_templates_retrieve(params: {
    /** A unique integer value identifying this OCR template. */
    id: number;
  }): Promise<OcrTemplate>;

  /**
   * Extract an ad-hoc zone without changing the document.
   *
   * POST /api/ocr_templates/test-zone/
   */
  ocr_templates_test_zone_create(params: {}, body: OcrTemplateTestRequest): Promise<OcrTemplateTestResult>;

  /**
   * CRUD for OCR templates with zone definitions.
   *
   * PUT /api/ocr_templates/{id}/
   */
  ocr_templates_update(params: {
    /** A unique integer value identifying this OCR template. */
    id: number;
  }, body: OcrTemplateRequest): Promise<OcrTemplate>;

  /**
   * Delete multiple processed mail records by ID.
   *
   * POST /api/processed_mail/bulk_delete/
   */
  processed_mail_bulk_delete(params: {}, body: BulkDeleteMailRequestRequest): Promise<BulkDeleteMailResponse>;

  /** GET /api/processed_mail/ */
  processed_mail_list(params?: {
    /** Which field to use when ordering the results. */
    ordering?: string;
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
    rule?: number;
    status?: string;
  }): Promise<PaginatedProcessedMailList>;

  /** GET /api/processed_mail/{id}/ */
  processed_mail_retrieve(params: {
    /** A unique integer value identifying this processed mail. */
    id: number;
  }): Promise<ProcessedMail>;

  /**
   * Disconnects a social account provider from the user account
   *
   * POST /api/profile/disconnect_social_account/
   */
  profile_disconnect_social_account_create(params?: {}, body?: {
    id: number;
  }): Promise<number>;

  /**
   * Generates (or re-generates) an auth token, requires a logged in user
   * unlike the default DRF endpoint
   *
   * POST /api/profile/generate_auth_token/
   */
  profile_generate_auth_token_create(params?: {}): Promise<string>;

  /**
   * User profile view, only available when logged in
   *
   * PATCH /api/profile/
   */
  profile_partial_update(params?: {}, body?: PatchedProfileRequest): Promise<Profile>;

  /**
   * User profile view, only available when logged in
   *
   * GET /api/profile/
   */
  profile_retrieve(params?: {}): Promise<Profile>;

  /**
   * List of social account providers
   *
   * GET /api/profile/social_account_providers/
   */
  profile_social_account_providers_list(params?: {}): Promise<SocialAccountProvider[]>;

  /**
   * Validates a TOTP code and activates the TOTP authenticator
   *
   * POST /api/profile/totp/
   */
  profile_totp_create(params?: {}, body?: {
    code: string;
    secret: string;
  }): Promise<TotpActivation>;

  /**
   * Deactivates the TOTP authenticator
   *
   * DELETE /api/profile/totp/
   */
  profile_totp_destroy(params?: {}): Promise<boolean>;

  /**
   * Generate a new TOTP secret, its otpauth URL and a QR code
   *
   * GET /api/profile/totp/
   */
  profile_totp_retrieve(params?: {}): Promise<TotpSetup>;

  /**
   * Get release notes from GitHub for releases newer than `since`, up to and including `until` (default: the running version). Without `since`, only the `until` version's notes are returned.
   *
   * GET /api/release_notes/
   */
  release_notes_retrieve(params?: {
    since?: string;
    until?: string;
  }): Promise<ReleaseNotes>;

  /**
   * Get the current version of the Paperless-NGX server
   *
   * GET /api/remote_version/
   */
  remote_version_retrieve(params?: {}): Promise<RemoteVersion>;

  /**
   * Single log view
   *
   * GET /api/logs/{id}/
   */
  retrieve_log(params: {
    id: "celery" | "mail" | "paperless";
    /** Return only the last N entries from the log file */
    limit?: number;
  }): Promise<string[]>;

  /**
   * Manually dispatch a background task. Superuser only.
   *
   * POST /api/tasks/run/
   */
  run_task(params: {}, body: RunTaskRequest): Promise<RunTask>;

  /** POST /api/saved_views/ */
  saved_views_create(params: {}, body: SavedViewRequest): Promise<SavedView>;

  /** DELETE /api/saved_views/{id}/ */
  saved_views_destroy(params: {
    /** A unique integer value identifying this saved view. */
    id: number;
  }): Promise<void>;

  /** GET /api/saved_views/ */
  saved_views_list(params?: {
    full_perms?: boolean;
    /** Which field to use when ordering the results. */
    ordering?: string;
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
  }): Promise<PaginatedSavedViewList>;

  /** PATCH /api/saved_views/{id}/ */
  saved_views_partial_update(params: {
    /** A unique integer value identifying this saved view. */
    id: number;
  }, body?: PatchedSavedViewRequest): Promise<SavedView>;

  /** GET /api/saved_views/{id}/ */
  saved_views_retrieve(params: {
    full_perms?: boolean;
    /** A unique integer value identifying this saved view. */
    id: number;
  }): Promise<SavedView>;

  /** PUT /api/saved_views/{id}/ */
  saved_views_update(params: {
    /** A unique integer value identifying this saved view. */
    id: number;
  }, body: SavedViewRequest): Promise<SavedView>;

  /**
   * Get a list of all available tags
   *
   * GET /api/search/autocomplete/
   */
  search_autocomplete_list(params?: {
    /** Number of completions to return */
    limit?: number;
    /** Term to search for */
    term?: string;
  }): Promise<string[]>;

  /**
   * Global search
   *
   * GET /api/search/
   */
  search_retrieve(params: {
    /** Search only the database */
    db_only?: boolean;
    /** Query to search for */
    query: string;
  }): Promise<SearchResult>;

  /** POST /api/share_link_bundles/ */
  share_link_bundles_create(params: {}, body: ShareLinkBundleRequest): Promise<ShareLinkBundle>;

  /** DELETE /api/share_link_bundles/{id}/ */
  share_link_bundles_destroy(params: {
    /** A unique integer value identifying this share link bundle. */
    id: number;
  }): Promise<void>;

  /** GET /api/share_link_bundles/ */
  share_link_bundles_list(params?: {
    /** @format date */
    created__date__gt?: string;
    /** @format date */
    created__date__gte?: string;
    /** @format date */
    created__date__lt?: string;
    /** @format date */
    created__date__lte?: string;
    created__day?: number;
    /** @format date-time */
    created__gt?: string;
    /** @format date-time */
    created__gte?: string;
    /** @format date-time */
    created__lt?: string;
    /** @format date-time */
    created__lte?: string;
    created__month?: number;
    created__year?: number;
    documents?: number;
    /** @format date */
    expiration__date__gt?: string;
    /** @format date */
    expiration__date__gte?: string;
    /** @format date */
    expiration__date__lt?: string;
    /** @format date */
    expiration__date__lte?: string;
    expiration__day?: number;
    /** @format date-time */
    expiration__gt?: string;
    /** @format date-time */
    expiration__gte?: string;
    /** @format date-time */
    expiration__lt?: string;
    /** @format date-time */
    expiration__lte?: string;
    expiration__month?: number;
    expiration__year?: number;
    /** Which field to use when ordering the results. */
    ordering?: string;
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
    /**
     * * `pending` - Pending
     * * `processing` - Processing
     * * `ready` - Ready
     * * `failed` - Failed
     */
    status?: "failed" | "pending" | "processing" | "ready";
  }): Promise<PaginatedShareLinkBundleList>;

  /**
   * Reset and re-queue a share link bundle for processing.
   *
   * POST /api/share_link_bundles/{id}/rebuild/
   */
  share_link_bundles_rebuild(params: {
    /** A unique integer value identifying this share link bundle. */
    id: number;
  }, body: ShareLinkBundleRequest): Promise<ShareLinkBundle>;

  /** GET /api/share_link_bundles/{id}/ */
  share_link_bundles_retrieve(params: {
    /** A unique integer value identifying this share link bundle. */
    id: number;
  }): Promise<ShareLinkBundle>;

  /** POST /api/share_links/ */
  share_links_create(params?: {}, body?: ShareLinkRequest): Promise<ShareLink>;

  /** DELETE /api/share_links/{id}/ */
  share_links_destroy(params: {
    /** A unique integer value identifying this share link. */
    id: number;
  }): Promise<void>;

  /** GET /api/share_links/ */
  share_links_list(params?: {
    /** @format date */
    created__date__gt?: string;
    /** @format date */
    created__date__gte?: string;
    /** @format date */
    created__date__lt?: string;
    /** @format date */
    created__date__lte?: string;
    created__day?: number;
    /** @format date-time */
    created__gt?: string;
    /** @format date-time */
    created__gte?: string;
    /** @format date-time */
    created__lt?: string;
    /** @format date-time */
    created__lte?: string;
    created__month?: number;
    created__year?: number;
    /** @format date */
    expiration__date__gt?: string;
    /** @format date */
    expiration__date__gte?: string;
    /** @format date */
    expiration__date__lt?: string;
    /** @format date */
    expiration__date__lte?: string;
    expiration__day?: number;
    /** @format date-time */
    expiration__gt?: string;
    /** @format date-time */
    expiration__gte?: string;
    /** @format date-time */
    expiration__lt?: string;
    /** @format date-time */
    expiration__lte?: string;
    expiration__month?: number;
    expiration__year?: number;
    /** Which field to use when ordering the results. */
    ordering?: string;
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
  }): Promise<PaginatedShareLinkList>;

  /** GET /api/share_links/{id}/ */
  share_links_retrieve(params: {
    /** A unique integer value identifying this share link. */
    id: number;
  }): Promise<ShareLink>;

  /**
   * Get statistics for the current user
   *
   * GET /api/statistics/
   */
  statistics_retrieve(params?: {}): Promise<Statistics>;

  /**
   * Get the current system status of the Paperless-NGX server
   *
   * GET /api/status/
   */
  status_retrieve(params?: {}): Promise<SystemStatus>;

  /** POST /api/storage_paths/ */
  storage_paths_create(params: {}, body: StoragePathRequest): Promise<StoragePath>;

  /**
   * When a storage path is deleted, see if documents
   * using it require a rename/move
   *
   * DELETE /api/storage_paths/{id}/
   */
  storage_paths_destroy(params: {
    /** A unique integer value identifying this storage path. */
    id: number;
  }): Promise<void>;

  /** GET /api/storage_paths/ */
  storage_paths_list(params?: {
    full_perms?: boolean;
    id?: number;
    /** Multiple values may be separated by commas. */
    id__in?: number[];
    name__icontains?: string;
    name__iendswith?: string;
    name__iexact?: string;
    name__istartswith?: string;
    /** Which field to use when ordering the results. */
    ordering?: string;
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
    path__icontains?: string;
    path__iendswith?: string;
    path__iexact?: string;
    path__istartswith?: string;
  }): Promise<PaginatedStoragePathList>;

  /** PATCH /api/storage_paths/{id}/ */
  storage_paths_partial_update(params: {
    /** A unique integer value identifying this storage path. */
    id: number;
  }, body?: PatchedStoragePathRequest): Promise<StoragePath>;

  /** GET /api/storage_paths/{id}/ */
  storage_paths_retrieve(params: {
    full_perms?: boolean;
    /** A unique integer value identifying this storage path. */
    id: number;
  }): Promise<StoragePath>;

  /**
   * Test a storage path template against a document.
   *
   * POST /api/storage_paths/test/
   */
  storage_paths_test(params: {}, body: StoragePathTestRequest): Promise<string>;

  /** PUT /api/storage_paths/{id}/ */
  storage_paths_update(params: {
    /** A unique integer value identifying this storage path. */
    id: number;
  }, body: StoragePathRequest): Promise<StoragePath>;

  /** POST /api/tags/ */
  tags_create(params: {}, body: TagRequest): Promise<Tag>;

  /** DELETE /api/tags/{id}/ */
  tags_destroy(params: {
    /** A unique integer value identifying this tag. */
    id: number;
  }): Promise<void>;

  /** GET /api/tags/ */
  tags_list(params?: {
    full_perms?: boolean;
    id?: number;
    /** Multiple values may be separated by commas. */
    id__in?: number[];
    /** Is root tag */
    is_root?: boolean;
    name__icontains?: string;
    name__iendswith?: string;
    name__iexact?: string;
    name__istartswith?: string;
    /** Which field to use when ordering the results. */
    ordering?: string;
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
  }): Promise<PaginatedTagList>;

  /** PATCH /api/tags/{id}/ */
  tags_partial_update(params: {
    /** A unique integer value identifying this tag. */
    id: number;
  }, body?: PatchedTagRequest): Promise<Tag>;

  /** GET /api/tags/{id}/ */
  tags_retrieve(params: {
    full_perms?: boolean;
    /** A unique integer value identifying this tag. */
    id: number;
  }): Promise<Tag>;

  /** PUT /api/tags/{id}/ */
  tags_update(params: {
    /** A unique integer value identifying this tag. */
    id: number;
  }, body: TagRequest): Promise<Tag>;

  /**
   * Currently pending and running tasks (capped at 50).
   *
   * GET /api/tasks/active/
   */
  tasks_active_list(params?: {
    /** Acknowledged */
    acknowledged?: boolean;
    /**
     * Created After
     * @format date-time
     */
    date_created_after?: string;
    /**
     * Created Before
     * @format date-time
     */
    date_created_before?: string;
    /** Is Complete */
    is_complete?: boolean;
    /** Name */
    name?: string;
    /** Which field to use when ordering the results. */
    ordering?: string;
    owner?: number;
    /** Result */
    result?: string;
    /**
     * Status
     *
     * * `pending` - Pending
     * * `started` - Started
     * * `success` - Success
     * * `failure` - Failure
     * * `revoked` - Revoked
     */
    status?: ("failure" | "pending" | "revoked" | "started" | "success")[];
    /**
     * Task Type
     *
     * * `consume_file` - Consume File
     * * `train_classifier` - Train Classifier
     * * `sanity_check` - Sanity Check
     * * `index_optimize` - Index Optimize
     * * `mail_fetch` - Mail Fetch
     * * `llm_index` - LLM Index
     * * `empty_trash` - Empty Trash
     * * `check_workflows` - Check Workflows
     * * `bulk_update` - Bulk Update
     * * `reprocess_document` - Reprocess Document
     * * `build_share_link` - Build Share Link
     * * `bulk_delete` - Bulk Delete
     * * `apply_ai_suggestions` - Apply AI Suggestions
     */
    task_type?: ("apply_ai_suggestions" | "build_share_link" | "bulk_delete" | "bulk_update" | "check_workflows" | "consume_file" | "empty_trash" | "index_optimize" | "llm_index" | "mail_fetch" | "reprocess_document" | "sanity_check" | "train_classifier")[];
    /**
     * Trigger Source
     *
     * * `scheduled` - Scheduled
     * * `web_ui` - Web UI
     * * `api_upload` - API Upload
     * * `folder_consume` - Folder Consume
     * * `email_consume` - Email Consume
     * * `system` - System
     * * `manual` - Manual
     */
    trigger_source?: ("api_upload" | "email_consume" | "folder_consume" | "manual" | "scheduled" | "system" | "web_ui")[];
  }): Promise<TaskSerializerV10[]>;

  /** GET /api/tasks/ */
  tasks_list(params?: {
    /** Acknowledged */
    acknowledged?: boolean;
    /**
     * Created After
     * @format date-time
     */
    date_created_after?: string;
    /**
     * Created Before
     * @format date-time
     */
    date_created_before?: string;
    /** Is Complete */
    is_complete?: boolean;
    /** Name */
    name?: string;
    /** Which field to use when ordering the results. */
    ordering?: string;
    owner?: number;
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
    /** Result */
    result?: string;
    /**
     * Status
     *
     * * `pending` - Pending
     * * `started` - Started
     * * `success` - Success
     * * `failure` - Failure
     * * `revoked` - Revoked
     */
    status?: ("failure" | "pending" | "revoked" | "started" | "success")[];
    /** Filter tasks by Celery UUID */
    task_id?: string;
    /**
     * Task Type
     *
     * * `consume_file` - Consume File
     * * `train_classifier` - Train Classifier
     * * `sanity_check` - Sanity Check
     * * `index_optimize` - Index Optimize
     * * `mail_fetch` - Mail Fetch
     * * `llm_index` - LLM Index
     * * `empty_trash` - Empty Trash
     * * `check_workflows` - Check Workflows
     * * `bulk_update` - Bulk Update
     * * `reprocess_document` - Reprocess Document
     * * `build_share_link` - Build Share Link
     * * `bulk_delete` - Bulk Delete
     * * `apply_ai_suggestions` - Apply AI Suggestions
     */
    task_type?: ("apply_ai_suggestions" | "build_share_link" | "bulk_delete" | "bulk_update" | "check_workflows" | "consume_file" | "empty_trash" | "index_optimize" | "llm_index" | "mail_fetch" | "reprocess_document" | "sanity_check" | "train_classifier")[];
    /**
     * Trigger Source
     *
     * * `scheduled` - Scheduled
     * * `web_ui` - Web UI
     * * `api_upload` - API Upload
     * * `folder_consume` - Folder Consume
     * * `email_consume` - Email Consume
     * * `system` - System
     * * `manual` - Manual
     */
    trigger_source?: ("api_upload" | "email_consume" | "folder_consume" | "manual" | "scheduled" | "system" | "web_ui")[];
  }): Promise<PaginatedTaskSerializerV10List>;

  /** GET /api/tasks/{id}/ */
  tasks_retrieve(params: {
    /** A unique integer value identifying this Task. */
    id: number;
  }): Promise<TaskSerializerV10>;

  /**
   * Aggregated task counts for task UI sections.
   *
   * GET /api/tasks/status_counts/
   */
  tasks_status_counts_retrieve(params?: {}): Promise<TaskStatusCounts>;

  /**
   * Aggregated task statistics per task_type over the last N days (default 30).
   *
   * GET /api/tasks/summary/
   */
  tasks_summary_list(params?: {
    /** Acknowledged */
    acknowledged?: boolean;
    /**
     * Created After
     * @format date-time
     */
    date_created_after?: string;
    /**
     * Created Before
     * @format date-time
     */
    date_created_before?: string;
    /**
     * Number of days to include in aggregation (default 30, min 1, max 365)
     * @minimum 1
     * @maximum 365
     * @default 30
     */
    days?: number;
    /** Is Complete */
    is_complete?: boolean;
    /** Name */
    name?: string;
    /** Which field to use when ordering the results. */
    ordering?: string;
    owner?: number;
    /** Result */
    result?: string;
    /**
     * Status
     *
     * * `pending` - Pending
     * * `started` - Started
     * * `success` - Success
     * * `failure` - Failure
     * * `revoked` - Revoked
     */
    status?: ("failure" | "pending" | "revoked" | "started" | "success")[];
    /**
     * Task Type
     *
     * * `consume_file` - Consume File
     * * `train_classifier` - Train Classifier
     * * `sanity_check` - Sanity Check
     * * `index_optimize` - Index Optimize
     * * `mail_fetch` - Mail Fetch
     * * `llm_index` - LLM Index
     * * `empty_trash` - Empty Trash
     * * `check_workflows` - Check Workflows
     * * `bulk_update` - Bulk Update
     * * `reprocess_document` - Reprocess Document
     * * `build_share_link` - Build Share Link
     * * `bulk_delete` - Bulk Delete
     * * `apply_ai_suggestions` - Apply AI Suggestions
     */
    task_type?: ("apply_ai_suggestions" | "build_share_link" | "bulk_delete" | "bulk_update" | "check_workflows" | "consume_file" | "empty_trash" | "index_optimize" | "llm_index" | "mail_fetch" | "reprocess_document" | "sanity_check" | "train_classifier")[];
    /**
     * Trigger Source
     *
     * * `scheduled` - Scheduled
     * * `web_ui` - Web UI
     * * `api_upload` - API Upload
     * * `folder_consume` - Folder Consume
     * * `email_consume` - Email Consume
     * * `system` - System
     * * `manual` - Manual
     */
    trigger_source?: ("api_upload" | "email_consume" | "folder_consume" | "manual" | "scheduled" | "system" | "web_ui")[];
  }): Promise<TaskSummary[]>;

  /** POST /api/token/ */
  token_create(params: {}, body: PaperlessAuthTokenRequest): Promise<PaperlessAuthToken>;

  /**
   * Restore documents from the trash, or delete them permanently
   *
   * POST /api/trash/
   */
  trash_create(params: {}, body: TrashRequest): Promise<TrashActionResult>;

  /**
   * List the documents in the trash
   *
   * GET /api/trash/
   */
  trash_list(params?: {
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
  }): Promise<PaginatedDocumentList>;

  /** POST /api/ui_settings/ */
  ui_settings_create(params?: {}, body?: UiSettingsViewRequest): Promise<UiSettingsView>;

  /** GET /api/ui_settings/ */
  ui_settings_retrieve(params?: {}): Promise<UiSettingsView>;

  /** POST /api/users/ */
  users_create(params: {}, body: UserRequest): Promise<User>;

  /** POST /api/users/{id}/deactivate_totp/ */
  users_deactivate_totp_create(params: {
    /** A unique integer value identifying this user. */
    id: number;
  }): Promise<boolean>;

  /** DELETE /api/users/{id}/ */
  users_destroy(params: {
    /** A unique integer value identifying this user. */
    id: number;
  }): Promise<void>;

  /** GET /api/users/ */
  users_list(params?: {
    /** Which field to use when ordering the results. */
    ordering?: string;
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
    username__icontains?: string;
    username__iendswith?: string;
    username__iexact?: string;
    username__istartswith?: string;
  }): Promise<PaginatedUserList>;

  /** PATCH /api/users/{id}/ */
  users_partial_update(params: {
    /** A unique integer value identifying this user. */
    id: number;
  }, body?: PatchedUserRequest): Promise<User>;

  /** GET /api/users/{id}/ */
  users_retrieve(params: {
    /** A unique integer value identifying this user. */
    id: number;
  }): Promise<User>;

  /** PUT /api/users/{id}/ */
  users_update(params: {
    /** A unique integer value identifying this user. */
    id: number;
  }, body: UserRequest): Promise<User>;

  /** POST /api/workflow_actions/ */
  workflow_actions_create(params?: {}, body?: WorkflowActionRequest): Promise<WorkflowAction>;

  /** DELETE /api/workflow_actions/{id}/ */
  workflow_actions_destroy(params: {
    /** A unique integer value identifying this workflow action. */
    id: number;
  }): Promise<void>;

  /** GET /api/workflow_actions/ */
  workflow_actions_list(params?: {
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
  }): Promise<PaginatedWorkflowActionList>;

  /** PATCH /api/workflow_actions/{id}/ */
  workflow_actions_partial_update(params: {
    /** A unique integer value identifying this workflow action. */
    id: number;
  }, body?: PatchedWorkflowActionRequest): Promise<WorkflowAction>;

  /** GET /api/workflow_actions/{id}/ */
  workflow_actions_retrieve(params: {
    /** A unique integer value identifying this workflow action. */
    id: number;
  }): Promise<WorkflowAction>;

  /** PUT /api/workflow_actions/{id}/ */
  workflow_actions_update(params: {
    /** A unique integer value identifying this workflow action. */
    id: number;
  }, body?: WorkflowActionRequest): Promise<WorkflowAction>;

  /** POST /api/workflow_triggers/ */
  workflow_triggers_create(params: {}, body: WorkflowTriggerRequest): Promise<WorkflowTrigger>;

  /** DELETE /api/workflow_triggers/{id}/ */
  workflow_triggers_destroy(params: {
    /** A unique integer value identifying this workflow trigger. */
    id: number;
  }): Promise<void>;

  /** GET /api/workflow_triggers/ */
  workflow_triggers_list(params?: {
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
  }): Promise<PaginatedWorkflowTriggerList>;

  /** PATCH /api/workflow_triggers/{id}/ */
  workflow_triggers_partial_update(params: {
    /** A unique integer value identifying this workflow trigger. */
    id: number;
  }, body?: PatchedWorkflowTriggerRequest): Promise<WorkflowTrigger>;

  /** GET /api/workflow_triggers/{id}/ */
  workflow_triggers_retrieve(params: {
    /** A unique integer value identifying this workflow trigger. */
    id: number;
  }): Promise<WorkflowTrigger>;

  /** PUT /api/workflow_triggers/{id}/ */
  workflow_triggers_update(params: {
    /** A unique integer value identifying this workflow trigger. */
    id: number;
  }, body: WorkflowTriggerRequest): Promise<WorkflowTrigger>;

  /** POST /api/workflows/ */
  workflows_create(params: {}, body: WorkflowRequest): Promise<Workflow>;

  /** DELETE /api/workflows/{id}/ */
  workflows_destroy(params: {
    /** A unique integer value identifying this workflow. */
    id: number;
  }): Promise<void>;

  /** GET /api/workflows/ */
  workflows_list(params?: {
    enabled?: boolean;
    id?: number;
    /** Multiple values may be separated by commas. */
    id__in?: number[];
    /** A page number within the paginated result set. */
    page?: number;
    /** Number of results to return per page. */
    page_size?: number;
    trigger_type?: number;
  }): Promise<PaginatedWorkflowList>;

  /** PATCH /api/workflows/{id}/ */
  workflows_partial_update(params: {
    /** A unique integer value identifying this workflow. */
    id: number;
  }, body?: PatchedWorkflowRequest): Promise<Workflow>;

  /** GET /api/workflows/{id}/ */
  workflows_retrieve(params: {
    /** A unique integer value identifying this workflow. */
    id: number;
  }): Promise<Workflow>;

  /** PUT /api/workflows/{id}/ */
  workflows_update(params: {
    /** A unique integer value identifying this workflow. */
    id: number;
  }, body: WorkflowRequest): Promise<Workflow>;

  /**
   * Yields every item of a paginated operation's results, fetching pages
   * until next is null. page_size defaults to 100; each page is one API call.
   * max stops after that many items.
   */
  paginate<K extends PaginatedOperation>(operationId: K, ...args: PaginateArgs<K>): AsyncIterable<PageItem<K>>;
}

/** The operations api.paginate takes. */
type PaginatedOperation =
  | "correspondents_list"
  | "custom_fields_list"
  | "document_types_list"
  | "documents_history_list"
  | "documents_list"
  | "groups_list"
  | "mail_accounts_list"
  | "mail_rules_list"
  | "ocr_templates_list"
  | "processed_mail_list"
  | "saved_views_list"
  | "share_link_bundles_list"
  | "share_links_list"
  | "storage_paths_list"
  | "tags_list"
  | "tasks_list"
  | "trash_list"
  | "users_list"
  | "workflow_actions_list"
  | "workflow_triggers_list"
  | "workflows_list";

/** api.paginate's arguments after the operationId. */
type PaginateArgs<K extends PaginatedOperation> = undefined extends Parameters<Api[K]>[0]
  ? [params?: Parameters<Api[K]>[0], opts?: { max?: number }]
  : [params: Parameters<Api[K]>[0], opts?: { max?: number }];

/** The type of one item of a paginated operation's results. */
type PageItem<K extends PaginatedOperation> = Awaited<ReturnType<Api[K]>> extends { results: (infer T)[] } ? T : never;

declare const api: Api;
