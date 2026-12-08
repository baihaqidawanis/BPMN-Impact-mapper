package api

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/baihaqidawan/bpmn-impact-mapper/internal/app"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/domain"
	"github.com/baihaqidawan/bpmn-impact-mapper/internal/repoupload"
)

// errRepositoryNotAllowed is returned when a server deployment accepts only
// uploaded snapshots (and optional configured roots) as repositories.
var errRepositoryNotAllowed = errors.New("repository path is not allowed on this server; upload the repository as a ZIP archive")

// RepositoryPolicy decides which repository directories requests may analyse.
// The zero value allows any local path (single-user local mode).
type RepositoryPolicy struct {
	// LocalPathsDisabled rejects every path outside Roots and the upload store.
	LocalPathsDisabled bool
	Roots              []string
}

func (handler Handler) checkRepository(repo string) error {
	if !handler.RepositoryPolicy.LocalPathsDisabled {
		return nil
	}
	if strings.TrimSpace(repo) == "" {
		return errRepositoryNotAllowed
	}
	if handler.Uploads != nil && handler.Uploads.Contains(repo) {
		return nil
	}
	for _, root := range handler.RepositoryPolicy.Roots {
		if withinRoot(repo, root) {
			return nil
		}
	}
	return errRepositoryNotAllowed
}

func withinRoot(child, root string) bool {
	c, err1 := filepath.Abs(child)
	r, err2 := filepath.Abs(root)
	if err1 != nil || err2 != nil {
		return false
	}
	if ec, err := filepath.EvalSymlinks(c); err == nil {
		c = ec
	}
	if er, err := filepath.EvalSymlinks(r); err == nil {
		r = er
	}
	rel, err := filepath.Rel(r, c)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// analyze applies the repository policy and fills the revision of an uploaded
// snapshot before running the analysis.
func (handler Handler) analyze(ctx context.Context, input app.Request) (domain.Report, error) {
	if err := handler.checkRepository(input.RepositoryPath); err != nil {
		return domain.Report{}, err
	}
	if handler.Uploads != nil {
		if upload, ok := handler.Uploads.Lookup(input.RepositoryPath); ok {
			if strings.TrimSpace(input.Revision) == "" {
				input.Revision = upload.Revision
			}
			if strings.TrimSpace(input.RepositoryName) == "" {
				input.RepositoryName = upload.Name
			}
		}
	}
	return handler.Analyzer.Analyze(ctx, input)
}

// repositories serves POST (upload a ZIP snapshot) and GET (list snapshots and
// whether local paths are accepted) on /api/v1/repositories.
func (handler Handler) repositories(writer http.ResponseWriter, request *http.Request) {
	switch request.Method {
	case http.MethodGet:
		uploads := []repoupload.Upload{}
		if handler.Uploads != nil {
			list, err := handler.Uploads.List()
			if err != nil {
				handler.internalError(writer, err)
				return
			}
			uploads = list
		}
		writeJSON(writer, http.StatusOK, map[string]any{
			"uploads_enabled":     handler.Uploads != nil,
			"local_paths_allowed": !handler.RepositoryPolicy.LocalPathsDisabled,
			"uploads":             uploads,
		})
	case http.MethodPost:
		if handler.Uploads == nil {
			writeAPIError(writer, http.StatusNotFound, "UPLOADS_DISABLED", "Repository uploads are not enabled on this server.")
			return
		}
		limit := handler.Uploads.Limits.ArchiveBytes
		if limit <= 0 {
			limit = 200 << 20
		}
		// Large archives over a lab network outlast the server-wide read
		// timeout; give this request its own deadline.
		_ = http.NewResponseController(writer).SetReadDeadline(time.Now().Add(15 * time.Minute))
		request.Body = http.MaxBytesReader(writer, request.Body, limit+(1<<20))
		defer request.Body.Close()
		reader, err := request.MultipartReader()
		if err != nil {
			writeAPIError(writer, http.StatusBadRequest, "INVALID_REQUEST", "Send the repository as multipart field \"archive\".")
			return
		}
		// One "archive" is one repository at the snapshot root. Separate
		// repositories of one system (frontend and backend, say) are sent as
		// several "archive" fields, each preceded by a "folder" field naming
		// where its tree goes; the snapshot then holds them side by side.
		workspace, err := handler.Uploads.NewWorkspace()
		if err != nil {
			handler.internalError(writer, err)
			return
		}
		defer workspace.Close()
		folder, archives := "", 0
		for {
			part, err := reader.NextPart()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				handler.uploadError(writer, err, "Send the repository as multipart field \"archive\".")
				return
			}
			switch part.FormName() {
			case "folder":
				value, err := io.ReadAll(io.LimitReader(part, 257))
				_ = part.Close()
				if err != nil || len(value) > 256 {
					writeAPIError(writer, http.StatusBadRequest, "INVALID_REQUEST", "Field \"folder\" must be a short relative path.")
					return
				}
				folder = string(value)
			case "archive":
				if !strings.HasSuffix(strings.ToLower(part.FileName()), ".zip") {
					_ = part.Close()
					writeAPIError(writer, http.StatusBadRequest, "INVALID_REQUEST", "Only .zip repository archives are accepted.")
					return
				}
				err := workspace.Add(part, part.FileName(), folder)
				_ = part.Close()
				if err != nil {
					handler.uploadError(writer, err, "")
					return
				}
				folder = ""
				archives++
			default:
				_ = part.Close()
			}
		}
		if archives == 0 {
			writeAPIError(writer, http.StatusBadRequest, "INVALID_REQUEST", "Multipart field \"archive\" with a .zip file is required.")
			return
		}
		upload, err := workspace.Commit(request.Context())
		if err != nil {
			handler.uploadError(writer, err, "")
			return
		}
		writeJSON(writer, http.StatusCreated, upload)
	default:
		writer.Header().Set("Allow", "GET, POST")
		writeAPIError(writer, http.StatusMethodNotAllowed, "METHOD_NOT_ALLOWED", "Use GET or POST.")
	}
}

// uploadError maps a failed upload to its response. malformed, when set, is
// the message for a request that is not a readable multipart form.
func (handler Handler) uploadError(writer http.ResponseWriter, err error, malformed string) {
	var maxErr *http.MaxBytesError
	switch {
	case errors.As(err, &maxErr):
		writeAPIError(writer, http.StatusRequestEntityTooLarge, "ARCHIVE_TOO_LARGE", "Repository archive exceeds the configured limit.")
	case errors.Is(err, repoupload.ErrTooLarge):
		writeAPIError(writer, http.StatusRequestEntityTooLarge, "ARCHIVE_TOO_LARGE", err.Error())
	case errors.Is(err, repoupload.ErrInvalidArchive):
		writeAPIError(writer, http.StatusBadRequest, "INVALID_ARCHIVE", err.Error())
	case malformed != "":
		writeAPIError(writer, http.StatusBadRequest, "INVALID_REQUEST", malformed)
	default:
		handler.internalError(writer, err)
	}
}
