resource "google_secret_manager_secret" "database_dsn" {
  secret_id = "DATABASE_DSN"
  project   = var.project_id

  replication {
    auto {}
  }
}

removed {
  from = google_secret_manager_secret_version.database_dsn
  lifecycle {
    destroy = false
  }
}

resource "google_secret_manager_secret_version" "blog_api_dsn" {
  secret          = google_secret_manager_secret.database_dsn.id
  secret_data     = local.database_dsn
  deletion_policy = "ABANDON"

  lifecycle {
    create_before_destroy = true
  }
}

resource "google_secret_manager_secret" "admin_api_key" {
  secret_id = "ADMIN_API_KEY"
  project   = var.project_id

  replication {
    auto {}
  }
}

resource "google_secret_manager_secret_version" "admin_api_key" {
  secret      = google_secret_manager_secret.admin_api_key.id
  secret_data = var.admin_api_key
}

resource "google_secret_manager_secret_iam_member" "database_dsn" {
  secret_id = google_secret_manager_secret.database_dsn.id
  role      = "roles/secretmanager.secretAccessor"
  member    = "serviceAccount:${data.google_project.project.number}-compute@developer.gserviceaccount.com"
}

resource "google_secret_manager_secret_iam_member" "admin_api_key" {
  secret_id = google_secret_manager_secret.admin_api_key.id
  role      = "roles/secretmanager.secretAccessor"
  member    = "serviceAccount:${data.google_project.project.number}-compute@developer.gserviceaccount.com"
}

resource "google_secret_manager_secret" "r2" {
  for_each        = local.r2_secret_names
  secret_id       = each.key
  project         = var.project_id
  deletion_policy = "ABANDON"

  replication {
    auto {}
  }
}

resource "google_secret_manager_secret_version" "r2" {
  for_each        = google_secret_manager_secret.r2
  secret          = each.value.id
  secret_data     = local.r2_credentials[each.key]
  deletion_policy = "ABANDON"

  lifecycle {
    create_before_destroy = true
  }
}

resource "google_secret_manager_secret_iam_member" "r2" {
  for_each  = google_secret_manager_secret.r2
  secret_id = each.value.id
  role      = "roles/secretmanager.secretAccessor"
  member    = "serviceAccount:${data.google_project.project.number}-compute@developer.gserviceaccount.com"
}
