package docker

import (
	"encoding/json"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

// DockerInfo represents Docker Engine information.
type DockerInfo struct {
	Version       string `json:"version"`
	APIVersion    string `json:"api_version"`
	StorageDriver string `json:"storage_driver"`
	TotalImages   int    `json:"total_images"`
	TotalVolumes  int    `json:"total_volumes"`
	Running       int    `json:"running_containers"`
	Stopped       int    `json:"stopped_containers"`
	Paused        int    `json:"paused_containers"`
	Available     bool   `json:"available"`
}

// Container represents a Docker container.
type Container struct {
	ID          string   `json:"id"`
	Names       []string `json:"names"`
	Image       string   `json:"image"`
	Status      string   `json:"status"`
	State       string   `json:"state"`
	Ports       string   `json:"ports"`
	Created     string   `json:"created"`
	Uptime      string   `json:"uptime"`
	CPUPercent  float64  `json:"cpu_percent"`
	MemoryUsage string   `json:"memory_usage"`
	MemoryLimit string   `json:"memory_limit"`
	Networks    []string `json:"networks"`
}

// ContainerAction represents a container action result.
type ContainerAction struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

// validContainerID validates Docker container IDs or names.
var validContainerID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

// Manager handles Docker operations.
type Manager struct {
	host   string
	enable bool
}

// NewManager creates a new Docker manager.
func NewManager(host string, enabled bool) *Manager {
	return &Manager{
		host:   host,
		enable: enabled,
	}
}

// validateContainerID checks that a container ID is safe to pass to docker CLI.
func validateContainerID(id string) bool {
	return validContainerID.MatchString(id)
}

// Available returns true if Docker is available.
func (m *Manager) Available() bool {
	if !m.enable {
		return false
	}
	_, err := exec.LookPath("docker")
	return err == nil
}

// Info returns Docker Engine information.
func (m *Manager) Info() (*DockerInfo, error) {
	info := &DockerInfo{Available: m.Available()}
	if !info.Available {
		return info, nil
	}

	versionOutput, err := exec.Command("docker", "version", "--format", "json").Output()
	if err == nil {
		var version struct {
			Server struct {
				Version       string `json:"Version"`
				APIVersion    string `json:"ApiVersion"`
				StorageDriver string `json:"StorageDriver"`
			} `json:"Server"`
		}
		json.Unmarshal(versionOutput, &version)
		info.Version = version.Server.Version
		info.APIVersion = version.Server.APIVersion
		info.StorageDriver = version.Server.StorageDriver
	}

	containers, err := m.ListContainers(true)
	if err == nil {
		for _, c := range containers {
			switch c.State {
			case "running":
				info.Running++
			case "paused":
				info.Paused++
			default:
				info.Stopped++
			}
		}
	}

	imgOutput, err := exec.Command("docker", "images", "-q").Output()
	if err == nil {
		imgs := strings.TrimSpace(string(imgOutput))
		if imgs != "" {
			info.TotalImages = len(strings.Split(imgs, "\n"))
		}
	}

	volOutput, err := exec.Command("docker", "volume", "ls", "-q").Output()
	if err == nil {
		vols := strings.TrimSpace(string(volOutput))
		if vols != "" {
			info.TotalVolumes = len(strings.Split(vols, "\n"))
		}
	}

	return info, nil
}

// ListContainers returns all containers (or just running if all=false).
func (m *Manager) ListContainers(all bool) ([]Container, error) {
	if !m.Available() {
		return nil, fmt.Errorf("docker not available")
	}

	args := []string{"ps", "--format", "json"}
	if all {
		args = append(args, "-a")
	}

	output, err := exec.Command("docker", args...).Output()
	if err != nil {
		return nil, err
	}

	var containers []Container
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}

		var raw struct {
			ID        string `json:"ID"`
			Names     string `json:"Names"`
			Image     string `json:"Image"`
			Status    string `json:"Status"`
			State     string `json:"State"`
			Ports     string `json:"Ports"`
			CreatedAt string `json:"CreatedAt"`
		}
		if err := json.Unmarshal([]byte(line), &raw); err != nil {
			continue
		}

		names := []string{}
		if raw.Names != "" {
			names = strings.Split(raw.Names, ",")
		}

		containers = append(containers, Container{
			ID:       raw.ID,
			Names:    names,
			Image:    raw.Image,
			Status:   raw.Status,
			State:    raw.State,
			Ports:    raw.Ports,
			Created:  raw.CreatedAt,
			Uptime:   calculateUptime(raw.Status),
		})
	}

	return containers, nil
}

// StartContainer starts a container.
func (m *Manager) StartContainer(id string) *ContainerAction {
	if !validateContainerID(id) {
		return &ContainerAction{Success: false, Message: "invalid container ID"}
	}
	err := exec.Command("docker", "start", id).Run()
	if err != nil {
		return &ContainerAction{Success: false, Message: err.Error()}
	}
	return &ContainerAction{Success: true, Message: "Container started"}
}

// StopContainer stops a container.
func (m *Manager) StopContainer(id string) *ContainerAction {
	if !validateContainerID(id) {
		return &ContainerAction{Success: false, Message: "invalid container ID"}
	}
	err := exec.Command("docker", "stop", id).Run()
	if err != nil {
		return &ContainerAction{Success: false, Message: err.Error()}
	}
	return &ContainerAction{Success: true, Message: "Container stopped"}
}

// RestartContainer restarts a container.
func (m *Manager) RestartContainer(id string) *ContainerAction {
	if !validateContainerID(id) {
		return &ContainerAction{Success: false, Message: "invalid container ID"}
	}
	err := exec.Command("docker", "restart", id).Run()
	if err != nil {
		return &ContainerAction{Success: false, Message: err.Error()}
	}
	return &ContainerAction{Success: true, Message: "Container restarted"}
}

// GetContainerLogs returns container logs.
func (m *Manager) GetContainerLogs(id string, tail int, since string) (string, error) {
	if !validateContainerID(id) {
		return "", fmt.Errorf("invalid container ID")
	}

	args := []string{"logs"}
	if tail > 0 {
		args = append(args, "--tail", fmt.Sprintf("%d", tail))
	}
	if since != "" {
		args = append(args, "--since", since)
	}
	args = append(args, id)

	output, err := exec.Command("docker", args...).CombinedOutput()
	return string(output), err
}

// calculateUptime parses Docker status to estimate uptime.
func calculateUptime(status string) string {
	if strings.HasPrefix(status, "Up") {
		parts := strings.SplitN(status, " ", 3)
		if len(parts) >= 3 {
			return parts[1] + " " + parts[2]
		}
		return strings.TrimPrefix(status, "Up ")
	}
	if strings.Contains(status, "ago") {
		parts := strings.Split(status, "ago")
		if len(parts) >= 2 {
			return strings.TrimSpace(parts[0]) + " ago"
		}
	}
	return status
}