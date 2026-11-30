# conn-migrate job, the migration run, and the conn server service. All three
# exist only once var.image is set.
#
# Order on every image change: the job is updated, terraform_data.migrate
# runs it to completion, and only then does the service get a new revision.
# conn server never changes the schema itself, and its /readyz startup probe
# keeps a revision out of traffic until the schema matches its build.

resource "google_cloud_run_v2_job" "migrate" {
  count = local.deploy ? 1 : 0

  name                = "${var.service_name}-migrate"
  location            = var.region
  deletion_protection = false

  template {
    task_count = 1

    template {
      service_account = google_service_account.server.email
      max_retries     = 0
      timeout         = "300s"

      containers {
        image   = var.image
        command = ["/conn-migrate"]
        args    = ["up"]

        env {
          name = "CONN_DATABASE_URL"
          value_source {
            secret_key_ref {
              secret  = google_secret_manager_secret.conn["database_url"].secret_id
              version = lookup(var.secret_versions, "database_url", "latest")
            }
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
  }

  depends_on = [google_secret_manager_secret_iam_member.server]
}

resource "terraform_data" "migrate" {
  count = local.deploy ? 1 : 0

  triggers_replace = [var.image, google_cloud_run_v2_job.migrate[0].id]

  provisioner "local-exec" {
    command = "gcloud run jobs execute ${google_cloud_run_v2_job.migrate[0].name} --region ${var.region} --project ${var.project_id} --wait --quiet"
  }
}

resource "google_cloud_run_v2_service" "conn" {
  count = local.deploy ? 1 : 0

  name                = var.service_name
  location            = var.region
  ingress             = "INGRESS_TRAFFIC_ALL"
  deletion_protection = false

  # Conn Lab is public; Conn authenticates every API request itself.
  invoker_iam_disabled = true

  template {
    service_account = google_service_account.server.email

    # The Lab's live feed is one long request; browsers reconnect after it.
    timeout                          = "3600s"
    max_instance_request_concurrency = 80

    scaling {
      min_instance_count = 0
      max_instance_count = var.max_instances
    }

    containers {
      image = var.image
      args  = ["server", "--listen", "0.0.0.0:8080"]

      ports {
        container_port = 8080
      }

      resources {
        limits = {
          cpu    = "1"
          memory = "512Mi"
        }
        # Request-based billing: CPU only while requests are in flight, which
        # is what the Cloud Run free tier covers.
        cpu_idle          = true
        startup_cpu_boost = true
      }

      env {
        name  = "CONN_PUBLIC_URL"
        value = local.public_url
      }
      env {
        name  = "CONN_GITHUB_CLIENT_ID"
        value = var.github_client_id
      }
      env {
        name  = "CONN_DEMO"
        value = tostring(var.demo)
      }
      env {
        name = "CONN_DATABASE_URL"
        value_source {
          secret_key_ref {
            secret  = google_secret_manager_secret.conn["database_url"].secret_id
            version = lookup(var.secret_versions, "database_url", "latest")
          }
        }
      }
      env {
        name = "CONN_GITHUB_CLIENT_SECRET"
        value_source {
          secret_key_ref {
            secret  = google_secret_manager_secret.conn["github_client_secret"].secret_id
            version = lookup(var.secret_versions, "github_client_secret", "latest")
          }
        }
      }
      env {
        name = "CONN_SECRET_KEY"
        value_source {
          secret_key_ref {
            secret  = google_secret_manager_secret.conn["secret_key"].secret_id
            version = lookup(var.secret_versions, "secret_key", "latest")
          }
        }
      }

      # Ready only when PostgreSQL answers and the schema matches this build.
      # A scaled-to-zero Neon database can take a few seconds to wake.
      startup_probe {
        http_get {
          path = "/readyz"
        }
        period_seconds    = 3
        timeout_seconds   = 3
        failure_threshold = 20
      }

      liveness_probe {
        http_get {
          path = "/healthz"
        }
        period_seconds    = 30
        timeout_seconds   = 3
        failure_threshold = 3
      }
    }
  }

  depends_on = [
    terraform_data.migrate,
    google_secret_manager_secret_iam_member.server,
  ]
}
