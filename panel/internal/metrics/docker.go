package metrics

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"time"
)

type DockerContainer struct {
	Name   string `json:"name"`
	Image  string `json:"image"`
	State  string `json:"state"`
	Status string `json:"status"`
}

type dockerRaw struct {
	Names  []string `json:"Names"`
	Image  string   `json:"Image"`
	State  string   `json:"State"`
	Status string   `json:"Status"`
}

var dockerClient = &http.Client{
	Timeout: 2 * time.Second,
	Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", "/var/run/docker.sock")
		},
	},
}

// FetchDockerContainers queries /var/run/docker.sock directly without forking docker CLI.
func FetchDockerContainers() ([]DockerContainer, bool) {
	resp, err := dockerClient.Get("http://unix/containers/json?all=true")
	if err != nil {
		return nil, false
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, false
	}
	var raw []dockerRaw
	if err := json.NewDecoder(resp.Body).Decode(&raw); err != nil {
		return nil, false
	}
	out := make([]DockerContainer, 0, len(raw))
	for _, r := range raw {
		name := ""
		if len(r.Names) > 0 {
			name = strings.TrimPrefix(r.Names[0], "/")
		}
		out = append(out, DockerContainer{
			Name:   name,
			Image:  r.Image,
			State:  r.State,
			Status: r.Status,
		})
	}
	return out, true
}
