mock_provider "google" {}
mock_provider "random" {}

variables {
  project_id       = "blog-test"
  cloud_run_image  = "example.invalid/blog-api:test"
  admin_api_key    = "test-only"
  media_storage    = "gcs"
  gcs_media_bucket = "test-media"
}

run "api_uses_a_restricted_database_user" {
  command = plan

  assert {
    condition     = google_sql_user.blog_api.name != google_sql_user.migrate.name && one(google_sql_user.blog_api.database_roles) == "blog_api_dml"
    error_message = "The API requires its own database user and role."
  }

  assert {
    condition     = google_secret_manager_secret_version.blog_api_dsn.deletion_policy == "ABANDON"
    error_message = "A previous revision must retain access to its database DSN."
  }

  assert {
    condition     = one(google_cloud_run_v2_service.blog_api.template[0].containers[0].ports).name == "h2c" && one(google_cloud_run_v2_service.blog_api.template[0].containers[0].startup_probe[0].http_get).path == "/ready"
    error_message = "Cloud Run must probe API readiness and forward HTTP/2."
  }
}

run "gcs_requires_a_bucket" {
  command = plan
  variables {
    gcs_media_bucket = null
  }
  expect_failures = [google_cloud_run_v2_service.blog_api]
}

run "cloud_run_requires_persistent_storage" {
  command = plan
  variables {
    media_storage = ""
  }
  expect_failures = [var.media_storage]
}

run "r2_requires_a_public_url" {
  command = plan
  variables {
    media_storage        = "r2"
    r2_account_id        = "account"
    r2_access_key_id     = "test-id"
    r2_secret_access_key = "test-secret"
    r2_bucket            = "media"
  }
  expect_failures = [google_cloud_run_v2_service.blog_api]
}

run "r2_credentials_use_secret_references" {
  command = plan
  variables {
    media_storage        = "r2"
    r2_account_id        = "account"
    r2_access_key_id     = "test-id"
    r2_secret_access_key = "test-secret"
    r2_bucket            = "media"
    r2_public_base_url   = "https://example.invalid/media"
  }

  assert {
    condition = toset([
      for env in google_cloud_run_v2_service.blog_api.template[0].containers[0].env :
      env.name if startswith(env.name, "R2_") && length(env.value_source) > 0
    ]) == toset(["R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY"])
    error_message = "R2 credentials must be referenced through Secret Manager."
  }

  assert {
    condition = alltrue([
      for name in ["R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY"] :
      google_secret_manager_secret.r2[name].deletion_policy == "ABANDON" && google_secret_manager_secret_version.r2[name].deletion_policy == "ABANDON"
    ])
    error_message = "Previous R2 secret versions must remain available throughout the rollback window."
  }
}

run "cloudflare_access_is_off_by_default" {
  command = plan

  assert {
    condition = length([
      for env in google_cloud_run_v2_service.blog_api.template[0].containers[0].env :
      env.name if startswith(env.name, "ACCESS_")
    ]) == 0
    error_message = "Admin login must not require Cloudflare Access until both values are set."
  }
}

run "cloudflare_access_values_reach_the_api" {
  command = plan
  variables {
    access_team_domain = "https://team.example.invalid"
    access_aud         = "blog-admin-aud"
  }

  assert {
    condition = {
      for env in google_cloud_run_v2_service.blog_api.template[0].containers[0].env :
      env.name => env.value if startswith(env.name, "ACCESS_")
      } == {
      ACCESS_TEAM_DOMAIN = "https://team.example.invalid"
      ACCESS_AUD         = "blog-admin-aud"
    }
    error_message = "The API must receive both Cloudflare Access values as plain environment variables."
  }
}

run "cloudflare_access_requires_both_values" {
  command = plan
  variables {
    access_team_domain = "https://team.example.invalid"
  }
  expect_failures = [google_cloud_run_v2_service.blog_api]
}

run "cloudflare_access_team_domain_must_be_an_https_origin" {
  command = plan
  variables {
    access_team_domain = "team.example.invalid"
    access_aud         = "blog-admin-aud"
  }
  expect_failures = [var.access_team_domain]
}
