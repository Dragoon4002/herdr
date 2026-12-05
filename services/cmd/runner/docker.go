package main

import (
	"context"
	"fmt"
	"strings"
)

// SANDBOX=docker: sandboxes as local containers (dev without AWS); same lifecycle as Lightsail.
type Docker struct{}

func (Docker) Create(context.Context, string) error { return nil }

func (Docker) Get(ctx context.Context, name string) (string, string, error) {
	out, err := run(ctx, nil, "docker", "inspect", "-f", `{{.State.Status}} {{(index (index .NetworkSettings.Ports "8080/tcp") 0).HostPort}}`, name)
	if err != nil {
		if strings.Contains(string(out), "No such object") {
			return "READY", "", nil
		}
		return "", "", err
	}
	st, port, _ := strings.Cut(strings.TrimSpace(string(out)), " ")
	switch st {
	case "running":
		return "RUNNING", "http://127.0.0.1:" + port, nil
	case "exited", "dead":
		return "FAILED", "", nil
	}
	return "DEPLOYING", "", nil
}

func (Docker) Deploy(ctx context.Context, name, image string, env map[string]string) error {
	args := []string{"run", "-d", "--name", name, "--label", "app=paycall", "-p", fmt.Sprintf("127.0.0.1:0:%d", containerPort)}
	for k := range env {
		args = append(args, "-e", k) // value via the process env, not argv (ps would show it)
	}
	_, err := runEnv(ctx, nil, env, "docker", append(args, image)...)
	return err
}

func (Docker) Delete(ctx context.Context, name string) error {
	_, err := run(ctx, nil, "docker", "rm", "-f", name)
	if err != nil && strings.Contains(err.Error(), "No such container") {
		return nil
	}
	return err
}

func (Docker) List(ctx context.Context) ([]string, error) {
	out, err := run(ctx, nil, "docker", "ps", "-a", "--filter", "label=app=paycall", "--format", "{{.Names}}")
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, n := range strings.Fields(string(out)) {
		if ownService(n) {
			names = append(names, n)
		}
	}
	return names, nil
}

func (Docker) Image(_ context.Context, _, image string) (string, error) { return image, nil }
