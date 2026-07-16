//go:build windows

package integrationtest

import "os"

const canonicalWinDockerHost = "npipe:////./pipe/docker_engine"

func init() {
	// Testcontainers-Go on Windows + Docker Desktop (WSL2 backend) fails with
	// "rootless Docker is not supported on Windows" when DOCKER_CONTEXT or
	// DOCKER_HOST point at the Linux engine abstraction. Force the npipe engine
	// for every go test subprocess (see docs/TODO/dev-lessons.md §08 / §21).
	if os.Getenv("DOCKER_HOST") == "" {
		_ = os.Setenv("DOCKER_HOST", canonicalWinDockerHost)
	}
	_ = os.Unsetenv("DOCKER_CONTEXT")
}
