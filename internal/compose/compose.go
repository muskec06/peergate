// Package compose runs docker commands on the Compose project of a deployment.
package compose

import (
	"context"
	"fmt"
	"io"
	"os/exec"
	"path/filepath"
	"strings"
)

// Docker runs a docker command with stdin, which may be nil, and writes its
// output to stdout.
type Docker func(ctx context.Context, stdin io.Reader, stdout io.Writer, args ...string) error

// Command is Docker with the docker program of this host.
func Command(ctx context.Context, stdin io.Reader, stdout io.Writer, args ...string) error {
	cmd := exec.CommandContext(ctx, "docker", args...)
	var stderr strings.Builder
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("docker %s: %w: %s", args[0], err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// Project is a deployment directory and the Compose project it runs as.
type Project struct {
	Name   string
	Dir    string
	Docker Docker
}

// Output runs a docker command and returns what it prints, without the space
// around it.
func (p Project) Output(ctx context.Context, args ...string) (string, error) {
	var out strings.Builder
	err := p.Docker(ctx, nil, &out, args...)
	return strings.TrimSpace(out.String()), err
}

// Compose runs a Compose command on the project, with NetBird included on a
// standby as well.
func (p Project) Compose(ctx context.Context, args ...string) (string, error) {
	// On a primary the profile is unknown and has no effect.
	base := []string{"compose", "--project-name", p.Name, "--project-directory", p.Dir,
		"--file", filepath.Join(p.Dir, "docker-compose.yml"), "--profile", "active", "--progress", "quiet"}
	return p.Output(ctx, append(base, args...)...)
}

// Container is one container of a service.
type Container struct{ ID, Image string }

// Containers lists the containers of a service, stopped ones only if all is set.
func (p Project) Containers(ctx context.Context, service string, all bool) ([]Container, error) {
	args := []string{"ps", "--format", "{{.ID}} {{.Image}}",
		"--filter", "label=com.docker.compose.project=" + p.Name,
		"--filter", "label=com.docker.compose.service=" + service,
		"--filter", "label=com.docker.compose.oneoff=False"}
	if all {
		args = append(args, "--all")
	}
	out, err := p.Output(ctx, args...)
	if err != nil || out == "" {
		return nil, err
	}
	var list []Container
	for line := range strings.Lines(out) {
		id, image, _ := strings.Cut(strings.TrimSpace(line), " ")
		list = append(list, Container{id, image})
	}
	return list, nil
}

// One returns the only container of a service.
func (p Project) One(ctx context.Context, service string, all bool) (Container, error) {
	list, err := p.Containers(ctx, service, all)
	if err != nil {
		return Container{}, err
	}
	if len(list) != 1 {
		kind := "running container"
		if all {
			kind = "container"
		}
		return Container{}, fmt.Errorf("expected one %s of service %s in project %s, found %d", kind, service, p.Name, len(list))
	}
	return list[0], nil
}
