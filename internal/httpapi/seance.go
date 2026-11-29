package httpapi

import (
	"errors"
	"io"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"strconv"

	"uuid"

	"github.com/Juanqu261/conn/internal/application"
	"github.com/Juanqu261/conn/internal/contracts"
	"github.com/Juanqu261/conn/internal/protocol"
)

// browserWrite serves the Séance, Bell tower, and bridge writes (decision
// 0014). Only a Conn Lab browser session may make them, and only after the
// exact Origin and CSRF checks, before any lookup or write. Bearer sessions,
// and so agents through conn mcp, are refused.
func browserWrite(cfg Config, next func(http.ResponseWriter, *http.Request, application.Session)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token, found := browserSessionCookie(r)
		if _, hasBearer := bearer(r); hasBearer || !found {
			writeError(w, cfg.Log, http.StatusForbidden, "browser_only",
				"Comments, notifications, and bridges are changed only in Conn Lab. Agents and the CLI may read threads.")
			return
		}
		if !sameOrigin(r, cfg.Web) || !application.ValidCSRF(token, r.Header.Get(csrfHeader)) {
			csrfRefused(w, cfg.Log)
			return
		}
		session, err := cfg.Auth.AuthenticateBrowser(r.Context(), token)
		if errors.Is(err, application.ErrUnauthenticated) {
			browserUnauthenticated(w, cfg.Log)
			return
		}
		if err != nil {
			internalError(w, cfg.Log, "authenticate", err)
			return
		}
		setActor(r, session.Human.HumanID)
		next(w, r, session)
	}
}

// writeSeanceProblem maps the Séance's own errors before the shared ones.
func writeSeanceProblem(w http.ResponseWriter, log *slog.Logger, err error) {
	var credential *application.CredentialWarningError
	switch {
	case errors.As(err, &credential):
		writeErrorDetail(w, log, http.StatusUnprocessableEntity, protocol.ErrorDetail{
			Code: "possible_credential", Message: credential.Error(), Pointer: "/body_markdown",
		})
	case errors.Is(err, application.ErrBridgesUnavailable):
		writeError(w, log, http.StatusServiceUnavailable, "bridges_unavailable",
			"This Conn server cannot store or deliver bridges until CONN_SECRET_KEY and CONN_PUBLIC_URL are set.")
	default:
		writeProblem(w, log, err)
	}
}

func respondSeance[T protocol.Document](w http.ResponseWriter, log *slog.Logger, status int, result application.Result[T], err error) {
	if err != nil {
		writeSeanceProblem(w, log, err)
		return
	}
	respond(w, log, status, result, nil)
}

// readSecretDocument reads a document that carries a webhook URL. Its
// errors name only the location, never the submitted value.
func readSecretDocument[T protocol.Document](w http.ResponseWriter, r *http.Request, log *slog.Logger) (T, bool) {
	var zero T
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(w, log, http.StatusUnsupportedMediaType, "unsupported_media_type", "Send the request body as application/json.")
		return zero, false
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
	if err != nil {
		writeError(w, log, http.StatusRequestEntityTooLarge, "request_too_large", "The request body is too large.")
		return zero, false
	}
	doc, err := protocol.Decode[T](body)
	var schemaErr *contracts.ValidationError
	switch {
	case err == nil:
		return doc, true
	case errors.As(err, &schemaErr) && len(schemaErr.Violations) > 0:
		pointer := schemaErr.Violations[0].InstancePath
		message := "The request document is invalid."
		if pointer == "/url" {
			message = "Only a Slack incoming-webhook URL on https://hooks.slack.com/services/ or a Discord webhook URL on https://discord.com/api/webhooks/ is accepted."
		} else if pointer != "" {
			message = "The request document is invalid at " + pointer + "."
		}
		writeInvalid(w, log, message, pointer)
	default:
		writeInvalid(w, log, "The request document is invalid.", "")
	}
	return zero, false
}

// queryAnchor reads anchor_kind, anchor_id, and anchor_revision.
func queryAnchor(w http.ResponseWriter, r *http.Request, log *slog.Logger) (protocol.ThreadAnchor, bool) {
	query := r.URL.Query()
	anchor := protocol.ThreadAnchor{Kind: query.Get("anchor_kind")}
	id, err := uuid.Parse(query.Get("anchor_id"))
	if err != nil {
		writeInvalid(w, log, "The anchor_id query parameter must be a UUID.", "")
		return anchor, false
	}
	anchor.ID = id
	if raw := query.Get("anchor_revision"); raw != "" {
		revision, err := strconv.Atoi(raw)
		if err != nil || revision < 1 || revision > math.MaxInt32 {
			writeInvalid(w, log, "The anchor_revision query parameter must be a positive integer.", "")
			return anchor, false
		}
		anchor.Revision = &revision
	}
	return anchor, true
}

func registerSeanceRoutes(mux *http.ServeMux, cfg Config) {
	log, projects := cfg.Log, cfg.Projects
	handle := func(pattern string, h func(http.ResponseWriter, *http.Request, application.Session)) {
		mux.HandleFunc(pattern, authenticated(cfg.Auth, log, h))
	}
	write := func(pattern string, h func(http.ResponseWriter, *http.Request, application.Session)) {
		mux.HandleFunc(pattern, browserWrite(cfg, h))
	}
	projectAndComment := func(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
		projectID, ok := pathID(w, r, log, "project_id")
		if !ok {
			return projectID, uuid.UUID{}, false
		}
		commentID, ok := pathID(w, r, log, "comment_id")
		return projectID, commentID, ok
	}
	projectAndBridge := func(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
		projectID, ok := pathID(w, r, log, "project_id")
		if !ok {
			return projectID, uuid.UUID{}, false
		}
		bridgeID, ok := pathID(w, r, log, "bridge_id")
		return projectID, bridgeID, ok
	}

	// Agents read threads through this route with a CLI session (read_thread).
	handle("GET /v1/projects/{project_id}/threads", func(w http.ResponseWriter, r *http.Request, s application.Session) {
		projectID, ok := pathID(w, r, log, "project_id")
		if !ok || !allowQueryParameters(w, r, log, "anchor_kind", "anchor_id", "anchor_revision", "before", "limit") {
			return
		}
		anchor, ok := queryAnchor(w, r, log)
		if !ok {
			return
		}
		zero, page := int64(0), int64(protocol.MaxThreadPage)
		before, ok := queryInt(w, r, log, "before", 0, 9007199254740991, &zero)
		if !ok {
			return
		}
		limit, ok := queryInt(w, r, log, "limit", 1, protocol.MaxThreadPage, &page)
		if !ok {
			return
		}
		result, err := projects.Thread(r.Context(), s.Human.HumanID, projectID, anchor, before, int(limit))
		respondSeance(w, log, http.StatusOK, result, err)
	})

	write("POST /v1/projects/{project_id}/threads/comments", func(w http.ResponseWriter, r *http.Request, s application.Session) {
		projectID, ok := pathID(w, r, log, "project_id")
		if !ok {
			return
		}
		input, ok := readDocument[protocol.CommentInput](w, r, log)
		if !ok {
			return
		}
		result, err := projects.PostComment(r.Context(), s.Human.HumanID, projectID, input)
		respondSeance(w, log, http.StatusCreated, result, err)
	})

	write("PATCH /v1/projects/{project_id}/comments/{comment_id}", func(w http.ResponseWriter, r *http.Request, s application.Session) {
		projectID, commentID, ok := projectAndComment(w, r)
		if !ok {
			return
		}
		input, ok := readDocument[protocol.CommentEditInput](w, r, log)
		if !ok {
			return
		}
		result, err := projects.EditComment(r.Context(), s.Human.HumanID, projectID, commentID, input)
		respondSeance(w, log, http.StatusOK, result, err)
	})

	write("DELETE /v1/projects/{project_id}/comments/{comment_id}", func(w http.ResponseWriter, r *http.Request, s application.Session) {
		projectID, commentID, ok := projectAndComment(w, r)
		if !ok {
			return
		}
		result, err := projects.DeleteComment(r.Context(), s.Human.HumanID, projectID, commentID)
		respondSeance(w, log, http.StatusOK, result, err)
	})

	write("POST /v1/projects/{project_id}/comments/{comment_id}/hide", func(w http.ResponseWriter, r *http.Request, s application.Session) {
		projectID, commentID, ok := projectAndComment(w, r)
		if !ok {
			return
		}
		input, ok := readDocument[protocol.CommentModerationInput](w, r, log)
		if !ok {
			return
		}
		result, err := projects.HideComment(r.Context(), s.Human.HumanID, projectID, commentID, input.Reason)
		respondSeance(w, log, http.StatusOK, result, err)
	})

	write("POST /v1/projects/{project_id}/comments/{comment_id}/unhide", func(w http.ResponseWriter, r *http.Request, s application.Session) {
		projectID, commentID, ok := projectAndComment(w, r)
		if !ok {
			return
		}
		result, err := projects.UnhideComment(r.Context(), s.Human.HumanID, projectID, commentID)
		respondSeance(w, log, http.StatusOK, result, err)
	})

	handle("GET /v1/projects/{project_id}/comments/{comment_id}/versions", func(w http.ResponseWriter, r *http.Request, s application.Session) {
		projectID, commentID, ok := projectAndComment(w, r)
		if !ok {
			return
		}
		result, err := projects.CommentVersions(r.Context(), s.Human.HumanID, projectID, commentID)
		respondSeance(w, log, http.StatusOK, result, err)
	})

	handle("GET /v1/projects/{project_id}/references/{kind}/{record_id}", func(w http.ResponseWriter, r *http.Request, s application.Session) {
		projectID, ok := pathID(w, r, log, "project_id")
		if !ok {
			return
		}
		recordID, ok := pathID(w, r, log, "record_id")
		if !ok {
			return
		}
		kind := r.PathValue("kind")
		if kind != protocol.AnchorIntent && kind != protocol.AnchorCollision && kind != protocol.AnchorObjective {
			writeNotFound(w, log)
			return
		}
		result, err := projects.MentionedIn(r.Context(), s.Human.HumanID, projectID, protocol.RecordReference{Kind: kind, ID: recordID})
		respondSeance(w, log, http.StatusOK, result, err)
	})

	// The Bell tower: every route reads or changes only the signed-in
	// Human's own notifications.
	handle("GET /v1/notifications", func(w http.ResponseWriter, r *http.Request, s application.Session) {
		if !allowQueryParameters(w, r, log, "project_id", "unread") {
			return
		}
		projectID, ok := queryOptionalID(w, r, log, "project_id")
		if !ok {
			return
		}
		var scope *uuid.UUID
		if projectID != (uuid.UUID{}) {
			scope = &projectID
		}
		unread := r.URL.Query().Get("unread")
		if unread != "" && unread != "true" && unread != "false" {
			writeInvalid(w, log, "The unread query parameter must be true or false.", "")
			return
		}
		list, err := projects.Notifications(r.Context(), s.Human.HumanID, scope, unread == "true")
		if err != nil {
			writeSeanceProblem(w, log, err)
			return
		}
		writeData(w, log, http.StatusOK, list)
	})

	write("PATCH /v1/notifications", func(w http.ResponseWriter, r *http.Request, s application.Session) {
		input, ok := readDocument[protocol.NotificationReadInput](w, r, log)
		if !ok {
			return
		}
		if err := projects.MarkNotifications(r.Context(), s.Human.HumanID, input); err != nil {
			writeSeanceProblem(w, log, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	handle("GET /v1/projects/{project_id}/notification-preferences", func(w http.ResponseWriter, r *http.Request, s application.Session) {
		projectID, ok := pathID(w, r, log, "project_id")
		if !ok {
			return
		}
		result, err := projects.NotificationPreferences(r.Context(), s.Human.HumanID, projectID)
		respondSeance(w, log, http.StatusOK, result, err)
	})

	write("PUT /v1/projects/{project_id}/notification-preferences", func(w http.ResponseWriter, r *http.Request, s application.Session) {
		projectID, ok := pathID(w, r, log, "project_id")
		if !ok {
			return
		}
		input, ok := readDocument[protocol.NotificationPreferences](w, r, log)
		if !ok {
			return
		}
		result, err := projects.PutNotificationPreferences(r.Context(), s.Human.HumanID, projectID, input)
		respondSeance(w, log, http.StatusOK, result, err)
	})

	handle("GET /v1/projects/{project_id}/bridges", func(w http.ResponseWriter, r *http.Request, s application.Session) {
		projectID, ok := pathID(w, r, log, "project_id")
		if !ok {
			return
		}
		result, err := projects.ListBridges(r.Context(), s.Human.HumanID, projectID)
		respondSeance(w, log, http.StatusOK, result, err)
	})

	write("POST /v1/projects/{project_id}/bridges", func(w http.ResponseWriter, r *http.Request, s application.Session) {
		projectID, ok := pathID(w, r, log, "project_id")
		if !ok {
			return
		}
		input, ok := readSecretDocument[protocol.BridgeInput](w, r, log)
		if !ok {
			return
		}
		result, err := projects.AddBridge(r.Context(), s.Human.HumanID, projectID, input)
		respondSeance(w, log, http.StatusCreated, result, err)
	})

	write("PATCH /v1/projects/{project_id}/bridges/{bridge_id}", func(w http.ResponseWriter, r *http.Request, s application.Session) {
		projectID, bridgeID, ok := projectAndBridge(w, r)
		if !ok {
			return
		}
		input, ok := readSecretDocument[protocol.BridgeUpdateInput](w, r, log)
		if !ok {
			return
		}
		result, err := projects.UpdateBridge(r.Context(), s.Human.HumanID, projectID, bridgeID, input)
		respondSeance(w, log, http.StatusOK, result, err)
	})

	write("DELETE /v1/projects/{project_id}/bridges/{bridge_id}", func(w http.ResponseWriter, r *http.Request, s application.Session) {
		projectID, bridgeID, ok := projectAndBridge(w, r)
		if !ok {
			return
		}
		if err := projects.DeleteBridge(r.Context(), s.Human.HumanID, projectID, bridgeID); err != nil {
			writeSeanceProblem(w, log, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})

	write("POST /v1/projects/{project_id}/bridges/{bridge_id}/test", func(w http.ResponseWriter, r *http.Request, s application.Session) {
		projectID, bridgeID, ok := projectAndBridge(w, r)
		if !ok {
			return
		}
		result, err := projects.TestBridge(r.Context(), s.Human.HumanID, projectID, bridgeID)
		if err != nil {
			writeSeanceProblem(w, log, err)
			return
		}
		writeData(w, log, http.StatusOK, result)
	})

	handle("GET /v1/me/comments/export", func(w http.ResponseWriter, r *http.Request, s application.Session) {
		export, err := projects.ExportComments(r.Context(), s.Human.HumanID)
		if err != nil {
			writeSeanceProblem(w, log, err)
			return
		}
		w.Header().Set("Content-Disposition", `attachment; filename="conn-comments.json"`)
		writeData(w, log, http.StatusOK, export)
	})
}
