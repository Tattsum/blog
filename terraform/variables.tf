variable "project_id" {
  type        = string
  description = "GCP プロジェクト ID"
}

variable "region" {
  type        = string
  default     = "asia-northeast1"
  description = "リージョン（Cloud SQL・Cloud Run などで使用）"
}

variable "db_tier" {
  type        = string
  default     = "db-f1-micro"
  description = "Cloud SQL のマシンタイプ（開発: db-f1-micro, 本番: db-custom-* など）"
}

variable "db_name" {
  type        = string
  default     = "blog"
  description = "作成するデータベース名"
}

variable "db_root_password" {
  type        = string
  sensitive   = true
  description = "マイグレーション用 migrate ユーザーのパスワード。既存の tfvars と互換の変数名。未設定時はランダム生成"
  default     = null
}

variable "admin_api_key" {
  type        = string
  sensitive   = true
  description = "管理 API 用キー（ADMIN_API_KEY シークレットの値）"
}

variable "cloud_run_image" {
  type        = string
  description = "Cloud Run にデプロイするコンテナイメージ（例: asia-northeast1-docker.pkg.dev/PROJECT_ID/blog-repo/blog-api:latest）"
}

variable "cloud_run_service_name" {
  type        = string
  default     = "blog-backend"
  description = "Cloud Run サービス名（本番は blog-backend を推奨。既存 blog-api から移行する場合は tfvars で明示）"
}

variable "access_team_domain" {
  type        = string
  default     = ""
  description = "Cloudflare Access のチームドメイン（https://<team>.cloudflareaccess.com の形）。access_aud と両方指定すると、管理画面のログインに Access の JWT を求め、ADMIN_API_KEY を無効にする"

  validation {
    condition     = trimspace(var.access_team_domain) == "" || can(regex("^https://[^/?#@]+/?$", trimspace(var.access_team_domain)))
    error_message = "access_team_domain は https://<team>.cloudflareaccess.com の形で指定してください（パスやクエリは付けない）。"
  }
}

variable "access_aud" {
  type        = string
  default     = ""
  description = "管理画面用の Cloudflare Access アプリケーションの AUD タグ。access_team_domain と両方指定するか、両方空にする"
}

variable "cors_allowed_origins" {
  type        = string
  default     = "https://tattsum.com,http://localhost:3000"
  description = "CORS で許可するオリジン（カンマ区切り。フロントのオリジン）"
}

variable "media_storage" {
  type        = string
  description = "Cloud Run の永続メディアストレージ。gcs には gcs_media_bucket を、r2 には r2_* 変数を指定する"

  validation {
    condition     = contains(["gcs", "r2"], var.media_storage)
    error_message = "Cloud Run の media_storage には gcs または r2 を指定してください。"
  }
}

variable "gcs_media_bucket" {
  type        = string
  default     = null
  description = "GCS メディア用バケット名（media_storage=gcs のとき必須）。バケットは手動または別リソースで作成すること"
}

variable "gcs_public_base_url" {
  type        = string
  default     = null
  description = "GCS メディアの公開 URL ベース（省略時は storage.googleapis.com/bucket 形式）。Load Balancer + カスタムドメイン（例: https://asset.example.com）で配信するときに指定。末尾スラッシュなし"
}

variable "r2_account_id" {
  type        = string
  default     = null
  description = "Cloudflare R2: アカウント ID（media_storage=r2 のとき必須）"
}

variable "r2_access_key_id" {
  type        = string
  default     = null
  sensitive   = true
  description = "Cloudflare R2: API トークン Access Key ID（media_storage=r2 のとき必須）"
}

variable "r2_secret_access_key" {
  type        = string
  default     = null
  sensitive   = true
  description = "Cloudflare R2: API トークン Secret Access Key（media_storage=r2 のとき必須）"
}

variable "r2_bucket" {
  type        = string
  default     = null
  description = "Cloudflare R2: バケット名（media_storage=r2 のとき必須）"
}

variable "r2_public_base_url" {
  type        = string
  default     = null
  description = "Cloudflare R2: 公開 URL ベース（例: https://pub-xxxx.r2.dev）。末尾スラッシュなし（media_storage=r2 のとき必須）"
}

variable "ai_provider" {
  type        = string
  default     = ""
  description = "AI プロバイダ。空=Gemini（Vertex）優先。claude / vertex-claude を指定すると Vertex Claude を優先して利用する"
}

variable "vertex_gemini_model" {
  type        = string
  default     = ""
  description = "Vertex Gemini のモデル ID。空ならアプリ側の既定値を使う"
}

variable "vertex_claude_model" {
  type        = string
  default     = ""
  description = "Vertex Claude 用のモデル ID（例: claude-sonnet-4-6）。Model Garden の一覧（publishers/anthropic/models）にある ID を指定する。空ならアプリ側デフォルト"
}

variable "vertex_claude_location" {
  type        = string
  default     = "us-east5"
  description = "Claude 用の GOOGLE_CLOUD_LOCATION。利用するモデルの対応リージョンを指定する"
}

variable "vertex_gemini_location" {
  type        = string
  default     = ""
  description = "Vertex Gemini 専用のロケーション。空ならアプリ側の既定値を使う"
}
