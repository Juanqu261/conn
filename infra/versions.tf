terraform {
  required_version = ">= 1.6"

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 7.0"
    }
  }
}

provider "google" {
  project = var.project_id
  region  = var.region

  # Bill API quota to this project, which the billing budget API needs when
  # Terraform runs with user credentials (gcloud auth application-default).
  user_project_override = true
  billing_project       = var.project_id
}
