// Package backup snapshots instance volumes to an S3-compatible repository
// using restic. Backups run as short-lived restic containers *on the node
// that owns the volume*, so user data flows node → object storage directly
// and never transits the control plane. Restic gives us encryption at rest,
// deduplication, and retention policies for free, against any S3-compatible
// backend (Backblaze B2, Wasabi, Hetzner Object Storage, MinIO, AWS) — which
// keeps the persistence story provider-neutral.
//
// Every snapshot is tagged "instance-<id>" so restore targets exactly one
// instance's history regardless of which node produced it.
package backup

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/acenasir/tepsijash/control-plane/internal/dockerx"
)

// ResticImage is pinned so node behaviour doesn't drift under us.
const ResticImage = "restic/restic:0.17.3"

// DataPath is where the instance volume is mounted inside helper containers.
const DataPath = "/data"

// passthroughEnv are the credential variables restic consumes; the control
// plane forwards its own values into helper containers.
var passthroughEnv = []string{
	"RESTIC_REPOSITORY", "RESTIC_PASSWORD",
	"AWS_ACCESS_KEY_ID", "AWS_SECRET_ACCESS_KEY", "AWS_DEFAULT_REGION",
	"B2_ACCOUNT_ID", "B2_ACCOUNT_KEY",
}

type Engine struct {
	Repository string
}

// Enabled reports whether backups are configured at all.
func (e *Engine) Enabled() bool { return e != nil && e.Repository != "" }

func (e *Engine) env() []string {
	var env []string
	for _, k := range passthroughEnv {
		if v := os.Getenv(k); v != "" {
			env = append(env, k+"="+v)
		}
	}
	return env
}

// run executes a shell script in a one-shot restic container with the volume
// bind-mounted, waits for completion, and returns combined output on failure.
func (e *Engine) run(ctx context.Context, cli *dockerx.Client, name, volumeBind, script string) error {
	if err := cli.PullImage(ctx, ResticImage); err != nil {
		return fmt.Errorf("pull restic image: %w", err)
	}
	id, err := cli.CreateContainer(ctx, dockerx.ContainerSpec{
		Name:       name,
		Image:      ResticImage,
		Entrypoint: []string{"/bin/sh", "-c"},
		Cmd:        []string{script},
		Env:        e.env(),
		Binds:      []string{volumeBind},
		Tty:        true,
		Labels:     map[string]string{"tepsijash.helper": "restic"},
	})
	if err != nil {
		return fmt.Errorf("create restic container: %w", err)
	}
	defer func() {
		// Best-effort cleanup; a leaked helper container is harmless and
		// visible in `docker ps -a`, unlike silently skipped teardown.
		_ = cli.RemoveContainer(context.WithoutCancel(ctx), id, true)
	}()
	if err := cli.StartContainer(ctx, id); err != nil {
		return fmt.Errorf("start restic container: %w", err)
	}
	code, err := cli.WaitContainer(ctx, id)
	if err != nil {
		return fmt.Errorf("wait for restic: %w", err)
	}
	if code != 0 {
		logs, _ := cli.ContainerLogs(ctx, id, 50)
		return fmt.Errorf("restic exited %d: %s", code, strings.TrimSpace(logs))
	}
	return nil
}

// Backup snapshots the volume. The repository is lazily initialised on first
// use ("restic snapshots" probes it; "restic init" creates it).
func (e *Engine) Backup(ctx context.Context, cli *dockerx.Client, volumeName, instanceID string) error {
	script := fmt.Sprintf(
		`restic cat config >/dev/null 2>&1 || restic init; restic backup %s --tag instance-%s --host tepsijash`,
		DataPath, instanceID)
	name := fmt.Sprintf("tepsi-backup-%s-%d", instanceID, time.Now().Unix())
	return e.run(ctx, cli, name, volumeName+":"+DataPath+":ro", script)
}

// Restore writes the newest snapshot for the instance into the (fresh)
// volume. Used for disaster recovery onto a replacement node.
func (e *Engine) Restore(ctx context.Context, cli *dockerx.Client, volumeName, instanceID string) error {
	script := fmt.Sprintf(
		`restic restore latest --tag instance-%s --target / --include %s`,
		instanceID, DataPath)
	name := fmt.Sprintf("tepsi-restore-%s-%d", instanceID, time.Now().Unix())
	return e.run(ctx, cli, name, volumeName+":"+DataPath, script)
}

// Forget applies the retention policy for one instance and prunes unused
// data. Called periodically by the reaper.
func (e *Engine) Forget(ctx context.Context, cli *dockerx.Client, instanceID string) error {
	script := fmt.Sprintf(
		`restic forget --tag instance-%s --keep-daily 7 --keep-weekly 4 --prune`,
		instanceID)
	name := fmt.Sprintf("tepsi-forget-%s-%d", instanceID, time.Now().Unix())
	// No volume needed, but the bind list must be valid; reuse a scratch
	// anonymous mount is unnecessary — pass no binds via empty slice.
	if err := cli.PullImage(ctx, ResticImage); err != nil {
		return fmt.Errorf("pull restic image: %w", err)
	}
	id, err := cli.CreateContainer(ctx, dockerx.ContainerSpec{
		Name:       name,
		Image:      ResticImage,
		Entrypoint: []string{"/bin/sh", "-c"},
		Cmd:        []string{script},
		Env:        e.env(),
		Tty:        true,
		Labels:     map[string]string{"tepsijash.helper": "restic"},
	})
	if err != nil {
		return err
	}
	defer func() { _ = cli.RemoveContainer(context.WithoutCancel(ctx), id, true) }()
	if err := cli.StartContainer(ctx, id); err != nil {
		return err
	}
	code, err := cli.WaitContainer(ctx, id)
	if err != nil {
		return err
	}
	if code != 0 {
		logs, _ := cli.ContainerLogs(ctx, id, 50)
		return fmt.Errorf("restic forget exited %d: %s", code, strings.TrimSpace(logs))
	}
	return nil
}
