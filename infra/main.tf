# Conn on Cloud Run with an external PostgreSQL database (Neon).
#
# Secret values never pass through Terraform, so they never land in state:
# Terraform creates the empty secrets and grants access, and infra/deploy.sh
# adds their versions with gcloud.

data "google_project" "this" {
  project_id = var.project_id
}

locals {
  deploy = var.image != ""

  # Cloud Run's deterministic URL, known before the service exists, so the
  # service can be told its own origin without referring to itself.
  public_url = var.public_url != "" ? var.public_url : "https://${var.service_name}-${data.google_project.this.number}.${var.region}.run.app"

  apis = concat(
    [
      "artifactregistry.googleapis.com",
      "iam.googleapis.com",
      "run.googleapis.com",
      "secretmanager.googleapis.com",
    ],
    var.billing_account_id != "" ? ["billingbudgets.googleapis.com"] : [],
  )

  secrets = {
    database_url         = "${var.service_name}-database-url"
    github_client_secret = "${var.service_name}-github-client-secret"
    secret_key           = "${var.service_name}-secret-key"
  }
}

resource "google_project_service" "apis" {
  for_each = toset(local.apis)

  service            = each.value
  disable_on_destroy = false
}

# --- Container registry -----------------------------------------------------

resource "google_artifact_registry_repository" "conn" {
  location      = var.region
  repository_id = var.service_name
  format        = "DOCKER"
  description   = "Conn server images"

  # Keep the free 0.5 GB of storage: the three newest images stay, older
  # ones are deleted after a day.
  cleanup_policy_dry_run = false
  cleanup_policies {
    id     = "keep-recent"
    action = "KEEP"
    most_recent_versions {
      keep_count = 3
    }
  }
  cleanup_policies {
    id     = "delete-old"
    action = "DELETE"
    condition {
      tag_state  = "ANY"
      older_than = "86400s"
    }
  }

  depends_on = [google_project_service.apis]
}

# --- Runtime identity and secrets ------------------------------------------

resource "google_service_account" "server" {
  account_id   = "${var.service_name}-server"
  display_name = "Conn server (Cloud Run)"

  depends_on = [google_project_service.apis]
}

resource "google_secret_manager_secret" "conn" {
  for_each = local.secrets

  secret_id = each.value
  replication {
    auto {}
  }

  depends_on = [google_project_service.apis]
}

resource "google_secret_manager_secret_iam_member" "server" {
  for_each = local.secrets

  secret_id = google_secret_manager_secret.conn[each.key].id
  role      = "roles/secretmanager.secretAccessor"
  member    = google_service_account.server.member
}

# --- Budget alert (optional) -----------------------------------------------

resource "google_billing_budget" "conn" {
  count = var.billing_account_id != "" ? 1 : 0

  billing_account = var.billing_account_id
  display_name    = "${var.service_name} demo"

  budget_filter {
    projects = ["projects/${data.google_project.this.number}"]
  }

  amount {
    specified_amount {
      units = tostring(var.budget_amount)
    }
  }

  threshold_rules {
    threshold_percent = 0.5
  }
  threshold_rules {
    threshold_percent = 0.9
  }
  threshold_rules {
    threshold_percent = 1.0
  }

  depends_on = [google_project_service.apis]
}
