package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/lightsail"
	"github.com/aws/aws-sdk-go-v2/service/lightsail/types"

	"paycall/services/chain"
)

// per stack (infra/env.sh) so two stacks sharing an AWS account never reconcile away each other's sandboxes
var servicePrefix = chain.Env("SANDBOX_PREFIX", "paycall-s")

func ownService(name string) bool {
	id, ok := strings.CutPrefix(name, servicePrefix)
	_, err := strconv.ParseUint(id, 10, 64)
	return ok && err == nil
}

const (
	containerName = "app"
	containerPort = 8080
	cardPath      = "/.well-known/agent-card.json"
)

// Sandbox is the container host; tests swap in a fake.
type Sandbox interface {
	Create(ctx context.Context, name string) error
	// state is "" when the service does not exist, "FAILED" when the latest deployment failed
	Get(ctx context.Context, name string) (state, url string, err error)
	Deploy(ctx context.Context, name, image string, env map[string]string) error
	Delete(ctx context.Context, name string) error
	// own-prefix services tagged app=paycall
	List(ctx context.Context) ([]string, error)
	// image ref Lightsail can deploy (pushes local-only images)
	Image(ctx context.Context, service, image string) (string, error)
}

type Lightsail struct {
	c       *lightsail.Client
	region  string
	profile string
	power   types.ContainerServicePowerName
}

func newLightsail(ctx context.Context) (*Lightsail, error) {
	region := chain.Env("AWS_REGION", "us-east-1")
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(region))
	if err != nil {
		return nil, err
	}
	return &Lightsail{lightsail.NewFromConfig(cfg), region, chain.Env("AWS_PROFILE", ""), types.ContainerServicePowerName(chain.Env("LIGHTSAIL_POWER", "nano"))}, nil
}

func (l *Lightsail) Create(ctx context.Context, name string) error {
	_, err := l.c.CreateContainerService(ctx, &lightsail.CreateContainerServiceInput{
		ServiceName: &name, Power: l.power, Scale: aws.Int32(1),
		Tags: []types.Tag{{Key: aws.String("app"), Value: aws.String("paycall")}},
	})
	return err
}

func (l *Lightsail) Get(ctx context.Context, name string) (string, string, error) {
	out, err := l.c.GetContainerServices(ctx, &lightsail.GetContainerServicesInput{ServiceName: &name})
	if _, ok := errors.AsType[*types.NotFoundException](err); ok {
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	if len(out.ContainerServices) == 0 {
		return "", "", nil
	}
	s := out.ContainerServices[0]
	if d := s.NextDeployment; d != nil && d.State == types.ContainerServiceDeploymentStateFailed {
		return "FAILED", "", nil
	}
	if d := s.CurrentDeployment; s.NextDeployment == nil && d != nil && d.State == types.ContainerServiceDeploymentStateFailed {
		return "FAILED", "", nil
	}
	return string(s.State), strings.TrimSuffix(aws.ToString(s.Url), "/"), nil
}

func (l *Lightsail) Deploy(ctx context.Context, name, image string, env map[string]string) error {
	_, err := l.c.CreateContainerServiceDeployment(ctx, &lightsail.CreateContainerServiceDeploymentInput{
		ServiceName: &name,
		Containers: map[string]types.Container{containerName: {
			Image: &image, Environment: env,
			Ports: map[string]types.ContainerServiceProtocol{fmt.Sprint(containerPort): types.ContainerServiceProtocolHttp},
		}},
		PublicEndpoint: &types.EndpointRequest{
			ContainerName: aws.String(containerName), ContainerPort: aws.Int32(containerPort),
			HealthCheck: &types.ContainerServiceHealthCheckConfig{Path: aws.String(cardPath), SuccessCodes: aws.String("200")},
		},
	})
	return err
}

func (l *Lightsail) Delete(ctx context.Context, name string) error {
	_, err := l.c.DeleteContainerService(ctx, &lightsail.DeleteContainerServiceInput{ServiceName: &name})
	if _, ok := errors.AsType[*types.NotFoundException](err); ok {
		return nil
	}
	return err
}

func (l *Lightsail) List(ctx context.Context) ([]string, error) {
	out, err := l.c.GetContainerServices(ctx, &lightsail.GetContainerServicesInput{})
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, s := range out.ContainerServices {
		name := aws.ToString(s.ContainerServiceName)
		for _, t := range s.Tags {
			if ownService(name) && aws.ToString(t.Key) == "app" && aws.ToString(t.Value) == "paycall" {
				names = append(names, name)
			}
		}
	}
	return names, nil
}

func run(ctx context.Context, stdin []byte, name string, args ...string) ([]byte, error) {
	return runEnv(ctx, stdin, nil, name, args...)
}

func runEnv(ctx context.Context, stdin []byte, env map[string]string, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = bytes.NewReader(stdin)
	if env != nil {
		cmd.Env = os.Environ()
		for k, v := range env {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return out, fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, out)
	}
	return out, nil
}

var pushedRef = regexp.MustCompile(`":([^"]+)"`)

// Remote refs are pulled by Lightsail itself. Local-only images are pushed first:
// IMAGE_PUSH=lightsailctl (Lightsail private registry) or a public registry prefix (e.g. ttl.sh)
// for accounts whose SCP denies CreateContainerServiceRegistryLogin.
func (l *Lightsail) Image(ctx context.Context, service, image string) (string, error) {
	if _, err := run(ctx, nil, "docker", "image", "inspect", image); err != nil {
		return image, nil
	}
	mode := chain.Env("IMAGE_PUSH", "lightsailctl")
	if mode != "lightsailctl" {
		ref := fmt.Sprintf("%s/%s-%s:%s", mode, service, randHex(4), chain.Env("IMAGE_PUSH_TAG", "24h"))
		if _, err := run(ctx, nil, "docker", "tag", image, ref); err != nil {
			return "", err
		}
		_, err := run(ctx, nil, "docker", "push", ref)
		return ref, err
	}
	in, _ := json.Marshal(map[string]any{
		"inputVersion": "1", "operation": "PushContainerImage",
		"payload":       map[string]string{"service": service, "label": containerName, "image": image},
		"configuration": map[string]string{"region": l.region, "profile": l.profile},
	})
	out, err := run(ctx, in, chain.Env("LIGHTSAILCTL", "bin/lightsailctl"), "--plugin", "--input-stdin")
	if err != nil {
		return "", err
	}
	m := pushedRef.FindSubmatch(out)
	if m == nil {
		return "", fmt.Errorf("lightsailctl: no image ref in output: %s", out)
	}
	return ":" + string(m[1]), nil
}
