// Package provision owns the instance lifecycle: placement onto a node,
// container + volume creation, start/stop/suspend/resume, tier resize, and
// teardown. It is the only package that talks to Docker daemons.
//
// Routing and TLS are delegated to Traefik via container labels: every
// instance container is labelled with a Host(`<slug>.<base-domain>`) rule and
// a forward-auth middleware pointing back at the control plane, so a new
// instance is reachable over HTTPS seconds after creation with zero
// per-instance proxy configuration.
package provision

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"math"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/acenasir/tepsijash/control-plane/internal/backup"
	"github.com/acenasir/tepsijash/control-plane/internal/config"
	"github.com/acenasir/tepsijash/control-plane/internal/dockerx"
	"github.com/acenasir/tepsijash/control-plane/internal/store"
)

// TraefikNetwork is the docker network shared by Traefik and all instances.
const TraefikNetwork = "tepsijash"

// VolumeMountPath is where the product image expects its persistent state.
// Configurable later if the product needs more than one data directory.
const VolumeMountPath = "/data"

type Provisioner struct {
	cfg     *config.Config
	store   *store.Store
	backups *backup.Engine // nil-safe: Enabled() gates every use
	log     *slog.Logger

	mu      sync.Mutex
	clients map[string]*dockerx.Client // node ID -> connected client
}

func New(cfg *config.Config, st *store.Store, backups *backup.Engine, log *slog.Logger) *Provisioner {
	return &Provisioner{cfg: cfg, store: st, backups: backups, log: log, clients: map[string]*dockerx.Client{}}
}

// ClientForNode returns a (cached) Docker client for a node; used by the
// reaper for health checks and scheduled backups.
func (p *Provisioner) ClientForNode(n *store.Node) (*dockerx.Client, error) {
	return p.client(n)
}

// client returns (and caches) a Docker client for a node.
func (p *Provisioner) client(n *store.Node) (*dockerx.Client, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if c, ok := p.clients[n.ID]; ok {
		return c, nil
	}
	var tlsFiles *dockerx.TLSFiles
	if strings.HasPrefix(n.DockerHost, "tcp://") {
		dir := os.Getenv("TEPSI_DOCKER_CERT_DIR")
		if dir == "" {
			return nil, fmt.Errorf("node %s uses tcp://; set TEPSI_DOCKER_CERT_DIR to the directory holding ca.pem, cert.pem, key.pem", n.Name)
		}
		tlsFiles = &dockerx.TLSFiles{CA: dir + "/ca.pem", Cert: dir + "/cert.pem", Key: dir + "/key.pem"}
	}
	c, err := dockerx.New(n.DockerHost, tlsFiles)
	if err != nil {
		return nil, err
	}
	p.clients[n.ID] = c
	return c, nil
}

// Place picks the healthy node with the most free capacity that can fit the
// tier. Capacity accounting is by reservation (sum of tier sizes of the
// instances already placed there), not live usage — predictable and simple.
func (p *Provisioner) Place(ctx context.Context, tier *config.Tier) (*store.Node, error) {
	nodes, err := p.store.Nodes(ctx)
	if err != nil {
		return nil, err
	}
	var best *store.Node
	bestFree := -math.MaxFloat64
	for i := range nodes {
		n := &nodes[i]
		if !n.Healthy {
			continue
		}
		usedCPU, usedMem, err := p.reserved(ctx, n.ID)
		if err != nil {
			return nil, err
		}
		freeCPU := n.CPUs - usedCPU
		freeMem := n.MemoryGB - usedMem
		if freeCPU < tier.CPUs || freeMem < tier.MemoryGB {
			continue
		}
		// Rank by free memory: it is the binding constraint on small VMs.
		if freeMem > bestFree {
			best, bestFree = n, freeMem
		}
	}
	if best == nil {
		return nil, fmt.Errorf("no node has capacity for tier %s (%.1f cpu / %.1f GB); add a node", tier.ID, tier.CPUs, tier.MemoryGB)
	}
	return best, nil
}

func (p *Provisioner) reserved(ctx context.Context, nodeID string) (cpu, memGB float64, err error) {
	instances, err := p.store.InstancesOnNode(ctx, nodeID)
	if err != nil {
		return 0, 0, err
	}
	for _, inst := range instances {
		if t := p.cfg.TierByID(inst.TierID); t != nil {
			cpu += t.CPUs
			memGB += t.MemoryGB
		}
	}
	return cpu, memGB, nil
}

// NewSlug generates the user-visible subdomain. Random rather than
// email-derived so slugs leak nothing and never collide with reserved names.
func NewSlug() string {
	b := make([]byte, 5)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("crypto/rand failed: %v", err))
	}
	return "t-" + hex.EncodeToString(b)
}

// Create provisions a brand-new instance for a user: place, create volume,
// create + start container, flip state to running. On failure the instance
// row is left in state "error" with the reason logged — the dashboard offers
// a retry, and nothing is half-orphaned because names are deterministic.
func (p *Provisioner) Create(ctx context.Context, userID string, tier *config.Tier) (*store.Instance, error) {
	node, err := p.Place(ctx, tier)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	inst := &store.Instance{
		ID:         store.NewID(),
		UserID:     userID,
		NodeID:     node.ID,
		Slug:       NewSlug(),
		TierID:     tier.ID,
		State:      store.StateProvisioning,
		VolumeName: "", // set below, derived from ID
		LastActive: now,
		CreatedAt:  now,
	}
	inst.VolumeName = "tepsi-data-" + inst.ID
	if err := p.store.CreateInstance(ctx, inst); err != nil {
		return nil, err
	}
	if err := p.materialize(ctx, inst, node, tier, false); err != nil {
		p.fail(ctx, inst, err)
		return inst, err
	}
	if err := p.store.UpdateInstanceState(ctx, inst.ID, store.StateRunning); err != nil {
		return inst, err
	}
	inst.State = store.StateRunning
	return inst, nil
}

// materialize does the Docker-side work of bringing an instance up on its
// node. restore=true additionally restores the newest backup into the fresh
// volume first (used when recovering onto a replacement node).
func (p *Provisioner) materialize(ctx context.Context, inst *store.Instance, node *store.Node, tier *config.Tier, restore bool) error {
	cli, err := p.client(node)
	if err != nil {
		return err
	}
	if err := cli.PullImage(ctx, p.cfg.AppImage); err != nil {
		return fmt.Errorf("pull %s: %w", p.cfg.AppImage, err)
	}
	labels := map[string]string{
		"tepsijash.instance": inst.ID,
		"tepsijash.user":     inst.UserID,
	}
	if err := cli.CreateVolume(ctx, inst.VolumeName, labels); err != nil {
		return fmt.Errorf("create volume: %w", err)
	}
	if restore {
		if !p.backups.Enabled() {
			return fmt.Errorf("cannot restore instance %s: backups are not configured", inst.ID)
		}
		if err := p.backups.Restore(ctx, cli, inst.VolumeName, inst.ID); err != nil {
			return fmt.Errorf("restore backup: %w", err)
		}
	}
	remote := IsRemoteNode(node)
	spec := dockerx.ContainerSpec{
		Name:     "tepsi-" + inst.ID,
		Image:    p.cfg.AppImage,
		Env:      []string{"TEPSI_INSTANCE_ID=" + inst.ID, "DATA_DIR=" + VolumeMountPath},
		Labels:   labels,
		Binds:    []string{inst.VolumeName + ":" + VolumeMountPath},
		NanoCPUs: int64(tier.CPUs * 1e9),
		MemoryB:  int64(tier.MemoryGB * 1024 * 1024 * 1024),
		Restart:  "unless-stopped",
	}
	if remote {
		// Traefik on the head node reaches remote instances via a published
		// host port (firewalled to the head node); local instances are
		// reached by container name on the shared network.
		spec.PublishPort = p.cfg.AppPort
	} else {
		spec.Network = TraefikNetwork
	}
	containerID, err := cli.CreateContainer(ctx, spec)
	if err != nil {
		return fmt.Errorf("create container: %w", err)
	}
	if err := p.store.UpdateInstanceContainer(ctx, inst.ID, containerID); err != nil {
		return err
	}
	inst.ContainerID = containerID
	if err := cli.StartContainer(ctx, containerID); err != nil {
		return fmt.Errorf("start container: %w", err)
	}
	if remote {
		hostPort, err := cli.ContainerHostPort(ctx, containerID, p.cfg.AppPort)
		if err != nil {
			return fmt.Errorf("read published port: %w", err)
		}
		if err := p.store.UpdateInstanceHostPort(ctx, inst.ID, hostPort); err != nil {
			return err
		}
		inst.HostPort = hostPort
	}
	return nil
}

// IsRemoteNode reports whether a node is reached over TCP (a separate
// machine) rather than the local Docker socket.
func IsRemoteNode(n *store.Node) bool {
	return strings.HasPrefix(n.DockerHost, "tcp://")
}

// NodeAddr returns the routable address (host only) of a remote node,
// extracted from its tcp:// Docker host.
func NodeAddr(n *store.Node) (string, error) {
	u, err := url.Parse(n.DockerHost)
	if err != nil {
		return "", err
	}
	return u.Hostname(), nil
}

func (p *Provisioner) fail(ctx context.Context, inst *store.Instance, cause error) {
	p.log.Error("provisioning failed", "instance", inst.ID, "err", cause)
	if err := p.store.UpdateInstanceState(ctx, inst.ID, store.StateError); err != nil {
		p.log.Error("could not mark instance errored", "instance", inst.ID, "err", err)
	}
}

// Suspend stops the container but keeps volume and DB row; resume is cheap.
func (p *Provisioner) Suspend(ctx context.Context, inst *store.Instance) error {
	node, err := p.store.NodeByID(ctx, inst.NodeID)
	if err != nil {
		return err
	}
	cli, err := p.client(node)
	if err != nil {
		return err
	}
	if inst.ContainerID != "" {
		if err := cli.StopContainer(ctx, inst.ContainerID, 30*time.Second); err != nil {
			return err
		}
	}
	return p.store.UpdateInstanceState(ctx, inst.ID, store.StateSuspended)
}

// Resume restarts a suspended instance's existing container.
func (p *Provisioner) Resume(ctx context.Context, inst *store.Instance) error {
	node, err := p.store.NodeByID(ctx, inst.NodeID)
	if err != nil {
		return err
	}
	cli, err := p.client(node)
	if err != nil {
		return err
	}
	if err := cli.StartContainer(ctx, inst.ContainerID); err != nil {
		return err
	}
	if err := p.store.TouchInstance(ctx, inst.ID); err != nil {
		return err
	}
	return p.store.UpdateInstanceState(ctx, inst.ID, store.StateRunning)
}

// Resize updates CPU/memory limits in place. Downsizing disk is refused by
// the API layer; upsizing is a billing-side change in the MVP since volumes
// are not quota'd yet.
func (p *Provisioner) Resize(ctx context.Context, inst *store.Instance, tier *config.Tier) error {
	node, err := p.store.NodeByID(ctx, inst.NodeID)
	if err != nil {
		return err
	}
	cli, err := p.client(node)
	if err != nil {
		return err
	}
	if inst.ContainerID != "" {
		if err := cli.UpdateContainer(ctx, inst.ContainerID,
			int64(tier.CPUs*1e9), int64(tier.MemoryGB*1024*1024*1024)); err != nil {
			return err
		}
	}
	return p.store.UpdateInstanceTier(ctx, inst.ID, tier.ID)
}

// Backup snapshots an instance's volume to the backup repository. No-op
// (with a warning) when backups are not configured.
func (p *Provisioner) Backup(ctx context.Context, inst *store.Instance) error {
	if !p.backups.Enabled() {
		p.log.Warn("backup requested but RESTIC_REPOSITORY is not configured", "instance", inst.ID)
		return nil
	}
	node, err := p.store.NodeByID(ctx, inst.NodeID)
	if err != nil {
		return err
	}
	cli, err := p.client(node)
	if err != nil {
		return err
	}
	if err := p.backups.Backup(ctx, cli, inst.VolumeName, inst.ID); err != nil {
		return err
	}
	return p.store.MarkInstanceBackedUp(ctx, inst.ID, time.Now().UTC())
}

// Delete stops and removes the container immediately, but keeps the volume
// and a final backup for the grace period. Purge (called by the reaper after
// the grace period) removes the volume.
func (p *Provisioner) Delete(ctx context.Context, inst *store.Instance) error {
	if err := p.store.UpdateInstanceState(ctx, inst.ID, store.StateDeleting); err != nil {
		return err
	}
	node, err := p.store.NodeByID(ctx, inst.NodeID)
	if err != nil {
		return err
	}
	cli, err := p.client(node)
	if err != nil {
		return err
	}
	if err := p.Backup(ctx, inst); err != nil {
		// A failed final backup must not block deletion forever, but it
		// must be loud: the volume is still retained for the grace period.
		p.log.Error("final backup before delete failed", "instance", inst.ID, "err", err)
	}
	if inst.ContainerID != "" {
		if err := cli.RemoveContainer(ctx, inst.ContainerID, true); err != nil {
			return err
		}
	}
	return p.store.MarkInstanceDeleted(ctx, inst.ID)
}

// Purge removes the retained volume of a deleted instance after the grace
// period has elapsed.
func (p *Provisioner) Purge(ctx context.Context, inst *store.Instance) error {
	node, err := p.store.NodeByID(ctx, inst.NodeID)
	if err != nil {
		return err
	}
	cli, err := p.client(node)
	if err != nil {
		return err
	}
	if err := cli.RemoveVolume(ctx, inst.VolumeName); err != nil && !strings.Contains(err.Error(), "no such volume") {
		return err
	}
	return nil
}

// Recover re-materializes an instance onto a new node from its latest
// backup — the path taken when a node dies. The old volume is unreachable
// (the node is gone), so state comes from the backup repository.
func (p *Provisioner) Recover(ctx context.Context, inst *store.Instance, newNode *store.Node) error {
	tier := p.cfg.TierByID(inst.TierID)
	if tier == nil {
		return fmt.Errorf("instance %s has unknown tier %q", inst.ID, inst.TierID)
	}
	if err := p.store.ReassignInstanceNode(ctx, inst.ID, newNode.ID); err != nil {
		return err
	}
	inst.NodeID = newNode.ID
	inst.ContainerID = ""
	if err := p.materialize(ctx, inst, newNode, tier, true); err != nil {
		p.fail(ctx, inst, err)
		return err
	}
	return p.store.UpdateInstanceState(ctx, inst.ID, store.StateRunning)
}
