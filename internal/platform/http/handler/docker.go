package handler

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/kodahq-cloud/api-server/internal/platform/domain"
	"github.com/kodahq-cloud/api-server/pkg/utils"
)

var validContainerIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)

type DockerContainerInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Image   string `json:"image"`
	State   string `json:"state"`
	Status  string `json:"status"`
	Created int64  `json:"created"`
}

type DockerLogsResponse struct {
	ContainerID string `json:"container_id"`
	Tail        int    `json:"tail"`
	Logs        string `json:"logs"`
}

func dockerSocketPath() string {
	if p := strings.TrimSpace(os.Getenv("DOCKER_SOCKET_PATH")); p != "" {
		return p
	}
	return "/var/run/docker.sock"
}

func dockerBaseURLAndClient() (string, *http.Client) {
	if host := strings.TrimSpace(os.Getenv("DOCKER_HOST")); host != "" {
		if strings.HasPrefix(host, "tcp://") || strings.HasPrefix(host, "http://") {
			base := strings.TrimRight(strings.Replace(host, "tcp://", "http://", 1), "/")
			return base, &http.Client{Timeout: 15 * time.Second}
		}
		if strings.HasPrefix(host, "unix://") {
			sock := strings.TrimPrefix(host, "unix://")
			return "http://docker", newUnixClient(sock)
		}
	}
	return "http://docker", newUnixClient(dockerSocketPath())
}

func newUnixClient(sock string) *http.Client {
	return &http.Client{
		Timeout: 15 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", sock)
			},
		},
	}
}

func (h *AdminHandler) ListDockerContainers(w http.ResponseWriter, r *http.Request) {
	baseURL, client := dockerBaseURLAndClient()
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, baseURL+"/containers/json?all=true", nil)
	if err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusInternalServerError, "failed to create docker request", err))
		return
	}

	resp, err := client.Do(req)
	if err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadGateway, fmt.Sprintf("failed to connect to docker socket: %v", err), err))
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		ResponseError(w, r, utils.NewAppError(http.StatusBadGateway, fmt.Sprintf("docker api error (%d): %s", resp.StatusCode, strings.TrimSpace(string(body)))))
		return
	}

	var raw []struct {
		ID      string   `json:"Id"`
		Names   []string `json:"Names"`
		Image   string   `json:"Image"`
		State   string   `json:"State"`
		Status  string   `json:"Status"`
		Created int64    `json:"Created"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusInternalServerError, "failed to decode docker containers", err))
		return
	}

	items := make([]DockerContainerInfo, 0, len(raw))
	for _, c := range raw {
		name := c.ID
		if len(name) > 12 {
			name = name[:12]
		}
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		items = append(items, DockerContainerInfo{
			ID:      c.ID,
			Name:    name,
			Image:   c.Image,
			State:   c.State,
			Status:  c.Status,
			Created: c.Created,
		})
	}

	ResponseOK(w, r, "Docker containers retrieved successfully", items)
}

func (h *AdminHandler) GetDockerContainerLogs(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(chi.URLParam(r, "id"))
	if !validContainerIDPattern.MatchString(id) || strings.Contains(id, "..") {
		ResponseError(w, r, utils.NewAppError(http.StatusBadRequest, "invalid container id", domain.ErrInvalidInput))
		return
	}

	tail := 200
	if rawTail := strings.TrimSpace(r.URL.Query().Get("tail")); rawTail != "" {
		if parsed, err := strconv.Atoi(rawTail); err == nil {
			if parsed < 1 {
				parsed = 1
			} else if parsed > 2000 {
				parsed = 2000
			}
			tail = parsed
		}
	}

	timestamps := r.URL.Query().Get("timestamps") != "false"
	baseURL, client := dockerBaseURLAndClient()
	url := fmt.Sprintf("%s/containers/%s/logs?stdout=true&stderr=true&tail=%d&timestamps=%t", baseURL, id, tail, timestamps)

	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, url, nil)
	if err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusInternalServerError, "failed to create docker log request", err))
		return
	}

	resp, err := client.Do(req)
	if err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadGateway, fmt.Sprintf("failed to connect to docker socket: %v", err), err))
		return
	}
	defer resp.Body.Close()

	rawBytes, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		ResponseError(w, r, utils.NewAppError(http.StatusBadGateway, "failed to read docker logs", err))
		return
	}

	if resp.StatusCode == http.StatusNotFound {
		ResponseError(w, r, utils.NewAppError(http.StatusNotFound, "container not found", domain.ErrNotFound))
		return
	}
	if resp.StatusCode >= 400 {
		ResponseError(w, r, utils.NewAppError(http.StatusBadGateway, fmt.Sprintf("docker api error (%d): %s", resp.StatusCode, strings.TrimSpace(string(rawBytes)))))
		return
	}

	decoded := decodeDockerLogStream(rawBytes)
	ResponseOK(w, r, "Docker container logs retrieved successfully", DockerLogsResponse{
		ContainerID: id,
		Tail:        tail,
		Logs:        decoded,
	})
}

// decodeDockerLogStream strips Docker's 8-byte multiplexed stream headers when present.
func decodeDockerLogStream(data []byte) string {
	if len(data) < 8 {
		return string(data)
	}

	var out strings.Builder
	pos := 0
	frames := 0
	for pos+8 <= len(data) {
		streamType := data[pos]
		if (streamType == 0 || streamType == 1 || streamType == 2) && data[pos+1] == 0 && data[pos+2] == 0 && data[pos+3] == 0 {
			frameLen := int(binary.BigEndian.Uint32(data[pos+4 : pos+8]))
			if frameLen >= 0 && pos+8+frameLen <= len(data) {
				out.Write(data[pos+8 : pos+8+frameLen])
				pos += 8 + frameLen
				frames++
				continue
			}
		}
		// Fallback to raw text if stream is TTY / unframed
		if frames == 0 {
			return string(data)
		}
		out.Write(data[pos:])
		break
	}

	if frames == 0 {
		return string(data)
	}
	return out.String()
}
