output "url" {
  description = "Conn Lab and API origin. Use it as CONN_SERVER_URL for conn login and conn mcp."
  value       = local.public_url
}

output "oauth_callback_url" {
  description = "Authorization callback URL to register on the GitHub OAuth app."
  value       = "${local.public_url}/v1/auth/github/web/callback"
}

output "image_repository" {
  description = "Artifact Registry path that images are pushed to."
  value       = "${var.region}-docker.pkg.dev/${var.project_id}/${google_artifact_registry_repository.conn.repository_id}"
}

output "image" {
  description = "Image the service runs; empty before the first deploy."
  value       = var.image
}

output "secrets" {
  description = "Secret Manager secret IDs that infra/deploy.sh fills."
  value       = local.secrets
}
