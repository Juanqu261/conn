variable "project_id" {
  description = "Google Cloud project that hosts Conn."
  type        = string
}

variable "region" {
  description = "Region for Cloud Run and Artifact Registry. Keep it close to the Neon database region (us-east1 pairs with Neon's AWS us-east-1)."
  type        = string
  default     = "us-east1"
}

variable "service_name" {
  description = "Cloud Run service name. It is part of the public URL."
  type        = string
  default     = "conn"
}

variable "image" {
  description = "Container image to run, for example us-east1-docker.pkg.dev/PROJECT/conn/conn:TAG. Empty creates only the registry, service account, and secrets, so a first image can be pushed. infra/deploy.sh sets it."
  type        = string
  default     = ""
}

variable "secret_versions" {
  description = "Secret Manager version to mount per secret (keys database_url, github_client_secret, secret_key). Missing keys use \"latest\". infra/deploy.sh pins the newest enabled versions, so a changed secret rolls out a new revision."
  type        = map(string)
  default     = {}
}

variable "github_client_id" {
  description = "Client ID of the GitHub OAuth app for this deployment (public, not a secret). Its callback URL must be the oauth_callback_url output."
  type        = string
}

variable "public_url" {
  description = "Origin people open Conn Lab at. Empty uses the service's deterministic run.app URL. Set it only for a custom domain."
  type        = string
  default     = ""
}

variable "demo" {
  description = "Offer \"Try the demo\" on the Conn Lab sign-in page (CONN_DEMO): anyone who can open the Lab can start a seeded demo visitor without GitHub, up to 30 every 10 minutes per instance. Turn it on for judging or a pitch, off afterwards."
  type        = bool
  default     = false
}

variable "max_instances" {
  description = "Upper bound on Cloud Run instances. Instances share events through PostgreSQL LISTEN, so more than one is safe; a low bound caps cost."
  type        = number
  default     = 2
}

variable "billing_account_id" {
  description = "Billing account ID (XXXXXX-XXXXXX-XXXXXX) for a budget alert on this project. Empty skips the budget."
  type        = string
  default     = ""
}

variable "budget_amount" {
  description = "Monthly budget alert amount, in the billing account's currency."
  type        = number
  default     = 5
}
