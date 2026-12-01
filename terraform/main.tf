provider "google" {
  project = var.project_id
  region  = var.region
}

data "google_project" "project" {
  project_id = var.project_id
}

resource "random_password" "db_root" {
  count   = var.db_root_password == null ? 1 : 0
  length  = 24
  special = true
}

resource "random_password" "blog_api" {
  length  = 32
  special = false
}

locals {
  db_root_password = var.db_root_password != null ? var.db_root_password : random_password.db_root[0].result
  connection_name  = google_sql_database_instance.main.connection_name
  database_dsn     = "${google_sql_user.blog_api.name}:${random_password.blog_api.result}@unix(/cloudsql/${local.connection_name})/${google_sql_database.blog.name}?parseTime=true"
  use_r2           = var.media_storage == "r2"
  r2_credentials = {
    R2_ACCESS_KEY_ID     = var.r2_access_key_id
    R2_SECRET_ACCESS_KEY = var.r2_secret_access_key
  }
  r2_secret_names = local.use_r2 ? toset(["R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY"]) : toset([])
  cloudflare_access = {
    ACCESS_TEAM_DOMAIN = trimspace(var.access_team_domain)
    ACCESS_AUD         = trimspace(var.access_aud)
  }
  cloudflare_access_enabled = alltrue([for value in values(local.cloudflare_access) : value != ""])
}
