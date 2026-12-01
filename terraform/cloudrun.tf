resource "google_cloud_run_v2_service" "blog_api" {
  name     = var.cloud_run_service_name
  project  = var.project_id
  location = var.region

  depends_on = [
    google_project_iam_member.blog_api_cloudsql_client,
    google_secret_manager_secret_iam_member.database_dsn,
    google_secret_manager_secret_iam_member.admin_api_key,
    google_secret_manager_secret_version.admin_api_key,
    google_secret_manager_secret_iam_member.r2,
  ]

  lifecycle {
    ignore_changes = [template[0].containers[0].image]

    precondition {
      condition     = var.media_storage != "gcs" || try(trimspace(var.gcs_media_bucket) != "", false)
      error_message = "GCS を使うには gcs_media_bucket を指定してください。"
    }

    precondition {
      condition = !local.use_r2 || alltrue([
        for value in [var.r2_account_id, var.r2_access_key_id, var.r2_secret_access_key, var.r2_bucket, var.r2_public_base_url] :
        try(trimspace(value) != "", false)
      ])
      error_message = "R2 を使うにはアカウント ID、アクセスキー ID、秘密鍵、バケット、公開 URL をすべて指定してください。"
    }

    precondition {
      condition     = local.cloudflare_access_enabled || alltrue([for value in values(local.cloudflare_access) : value == ""])
      error_message = "Cloudflare Access の access_team_domain と access_aud は、両方指定するか両方空にしてください。"
    }
  }

  template {
    scaling {
      min_instance_count = 0
      max_instance_count = 10
    }

    volumes {
      name = "cloudsql"
      cloud_sql_instance {
        instances = [local.connection_name]
      }
    }

    containers {
      image = var.cloud_run_image

      ports {
        name           = "h2c"
        container_port = 8080
      }

      startup_probe {
        http_get {
          path = "/ready"
        }
        timeout_seconds   = 2
        period_seconds    = 10
        failure_threshold = 24
      }

      volume_mounts {
        name       = "cloudsql"
        mount_path = "/cloudsql"
      }

      env {
        name = "DATABASE_DSN"
        value_source {
          secret_key_ref {
            secret  = google_secret_manager_secret.database_dsn.id
            version = google_secret_manager_secret_version.blog_api_dsn.version
          }
        }
      }

      env {
        name = "ADMIN_API_KEY"
        value_source {
          secret_key_ref {
            secret  = google_secret_manager_secret.admin_api_key.id
            version = "latest"
          }
        }
      }

      env {
        name  = "GOOGLE_CLOUD_PROJECT"
        value = var.project_id
      }
      env {
        name  = "GOOGLE_CLOUD_LOCATION"
        value = var.vertex_claude_location
      }
      env {
        name  = "AI_PROVIDER"
        value = var.ai_provider
      }
      dynamic "env" {
        for_each = var.vertex_gemini_model != "" ? [1] : []
        content {
          name  = "VERTEX_GEMINI_MODEL"
          value = var.vertex_gemini_model
        }
      }
      dynamic "env" {
        for_each = var.vertex_gemini_location != "" ? [1] : []
        content {
          name  = "VERTEX_GEMINI_LOCATION"
          value = var.vertex_gemini_location
        }
      }
      dynamic "env" {
        for_each = var.vertex_claude_model != "" ? [1] : []
        content {
          name  = "VERTEX_CLAUDE_MODEL"
          value = var.vertex_claude_model
        }
      }

      env {
        name  = "CORS_ALLOWED_ORIGINS"
        value = var.cors_allowed_origins
      }
      dynamic "env" {
        for_each = local.cloudflare_access_enabled ? local.cloudflare_access : {}
        content {
          name  = env.key
          value = env.value
        }
      }

      env {
        name  = "MEDIA_STORAGE"
        value = var.media_storage
      }
      dynamic "env" {
        for_each = var.media_storage == "gcs" && var.gcs_media_bucket != null && var.gcs_media_bucket != "" ? [1] : []
        content {
          name  = "GCS_MEDIA_BUCKET"
          value = var.gcs_media_bucket
        }
      }
      dynamic "env" {
        for_each = var.media_storage == "gcs" && var.gcs_media_bucket != null && var.gcs_media_bucket != "" && var.gcs_public_base_url != null && var.gcs_public_base_url != "" ? [1] : []
        content {
          name  = "GCS_PUBLIC_BASE_URL"
          value = var.gcs_public_base_url
        }
      }

      dynamic "env" {
        for_each = local.use_r2 ? [1] : []
        content {
          name  = "R2_ACCOUNT_ID"
          value = var.r2_account_id
        }
      }
      dynamic "env" {
        for_each = google_secret_manager_secret_version.r2
        content {
          name = env.key
          value_source {
            secret_key_ref {
              secret  = google_secret_manager_secret.r2[env.key].id
              version = env.value.version
            }
          }
        }
      }
      dynamic "env" {
        for_each = local.use_r2 ? [1] : []
        content {
          name  = "R2_BUCKET"
          value = var.r2_bucket
        }
      }
      dynamic "env" {
        for_each = local.use_r2 ? [1] : []
        content {
          name  = "R2_PUBLIC_BASE_URL"
          value = var.r2_public_base_url
        }
      }

      resources {
        limits = {
          cpu    = "1"
          memory = "512Mi"
        }
      }
    }
  }

  traffic {
    type    = "TRAFFIC_TARGET_ALLOCATION_TYPE_LATEST"
    percent = 100
  }
}

resource "google_cloud_run_v2_service_iam_member" "public" {
  project  = google_cloud_run_v2_service.blog_api.project
  location = google_cloud_run_v2_service.blog_api.location
  name     = google_cloud_run_v2_service.blog_api.name

  role   = "roles/run.invoker"
  member = "allUsers"
}
