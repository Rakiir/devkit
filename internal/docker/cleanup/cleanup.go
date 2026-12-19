// Package cleanup finds Docker resources that nothing uses (stopped
// containers, dangling or unused images, unused networks and anonymous
// volumes, build cache) and removes exactly those, by ID.
package cleanup

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Rakiir/devkit/internal/docker"
)

// Kinds of resource.
const (
	KindContainers = "containers"
	KindImages     = "images"
	KindNetworks   = "networks"
	KindVolumes    = "volumes"
	KindBuildCache = "build-cache"
)

// Kinds lists every kind in removal order. Containers go first so that
// the images and volumes they held are free when their turn comes.
var Kinds = []string{KindContainers, KindImages, KindNetworks, KindVolumes, KindBuildCache}

// Statuses of an item.
const (
	StatusPlanned = "planned"
	StatusRemoved = "removed"
	StatusFailed  = "failed"
)

// Options choose what to look for.
type Options struct {
	Only      []string      // kinds to consider; empty means all enabled kinds
	AllImages bool          // every image no container uses, not only dangling ones
	Volumes   bool          // unused anonymous volumes, and those of removed containers (named volumes are never removed)
	OlderThan time.Duration // only items created at least this long ago (not volumes)
	Now       time.Time
}

// Item is one resource to remove.
type Item struct {
	Kind    string    `json:"kind"`
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Size    int64     `json:"size,omitempty"`
	Created time.Time `json:"created,omitzero"`
	Status  string    `json:"status"`
	Note    string    `json:"note,omitempty"`
	ref     string    // what to pass to docker rm
}

// Plan is the outcome of Find.
type Plan struct {
	Items []Item `json:"items"`
	// NamedVolumes counts unused named volumes, which are kept: they
	// usually hold data such as a database.
	NamedVolumes int `json:"named_volumes_kept"`
}

// ValidateKinds checks names given to Options.Only.
func ValidateKinds(kinds []string) error {
	for _, k := range kinds {
		if !slices.Contains(Kinds, k) {
			return fmt.Errorf("unknown kind %q (use %s)", k, strings.Join(Kinds, ", "))
		}
	}
	return nil
}

func (o Options) wants(kind string) bool {
	if len(o.Only) > 0 && !slices.Contains(o.Only, kind) {
		return false
	}
	return kind != KindVolumes || o.Volumes
}

func (o Options) oldEnough(t time.Time) bool {
	return o.OlderThan <= 0 || t.IsZero() || o.Now.Sub(t) >= o.OlderThan
}

// Find lists what would be removed. It changes nothing.
func Find(ctx context.Context, c *docker.Client, opts Options) (Plan, error) {
	if err := ValidateKinds(opts.Only); err != nil {
		return Plan{}, err
	}
	var plan Plan
	removing := map[string]bool{} // container IDs planned for removal
	if opts.wants(KindContainers) || opts.wants(KindImages) && opts.AllImages {
		stopped, err := stoppedContainers(ctx, c)
		if err != nil {
			return Plan{}, err
		}
		for _, ct := range stopped {
			if !opts.wants(KindContainers) || !opts.oldEnough(ct.Created) {
				continue
			}
			removing[ct.ID] = true
			plan.Items = append(plan.Items, Item{Kind: KindContainers, ID: short(ct.ID), Name: ct.Name, Created: ct.Created,
				Status: StatusPlanned, Note: ct.Status, ref: ct.ID})
		}
	}
	if opts.wants(KindImages) {
		images, err := unusedImages(ctx, c, opts, removing)
		if err != nil {
			return Plan{}, err
		}
		plan.Items = append(plan.Items, images...)
	}
	if opts.wants(KindNetworks) {
		nets, err := docker.JSONLines[struct{ ID, Name, CreatedAt string }](ctx, c, "network", "ls", "--no-trunc", "--filter", "dangling=true", "--format", "{{json .}}")
		if err != nil {
			return Plan{}, err
		}
		for _, n := range nets {
			created := docker.ParseTime(n.CreatedAt)
			if opts.oldEnough(created) {
				plan.Items = append(plan.Items, Item{Kind: KindNetworks, ID: short(n.ID), Name: n.Name, Created: created, Status: StatusPlanned, ref: n.ID})
			}
		}
	}
	if opts.wants(KindVolumes) {
		vols, err := docker.JSONLines[struct{ Name, Labels string }](ctx, c, "volume", "ls", "--filter", "dangling=true", "--format", "{{json .}}")
		if err != nil {
			return Plan{}, err
		}
		for _, v := range vols {
			if !anonymous(v.Name, v.Labels) {
				plan.NamedVolumes++
				continue
			}
			plan.Items = append(plan.Items, Item{Kind: KindVolumes, ID: short(v.Name), Name: "(anonymous)", Status: StatusPlanned, ref: v.Name})
		}
	}
	if opts.wants(KindBuildCache) {
		item, ok, err := buildCache(ctx, c, opts)
		if err != nil {
			return Plan{}, err
		}
		if ok {
			plan.Items = append(plan.Items, item)
		}
	}
	if plan.Items == nil {
		plan.Items = []Item{}
	}
	return plan, nil
}

func stoppedContainers(ctx context.Context, c *docker.Client) ([]docker.Container, error) {
	all, err := c.Containers(ctx, true)
	if err != nil {
		return nil, err
	}
	var out []docker.Container
	for _, ct := range all {
		switch ct.State {
		case "exited", "created", "dead":
			out = append(out, ct)
		}
	}
	return out, nil
}

type imageRow struct {
	ID, Repository, Tag, Size, CreatedAt string
}

func unusedImages(ctx context.Context, c *docker.Client, opts Options, removing map[string]bool) ([]Item, error) {
	args := []string{"image", "ls", "--no-trunc", "--format", "{{json .}}"}
	if !opts.AllImages {
		args = append(args, "--filter", "dangling=true")
	}
	rows, err := docker.JSONLines[imageRow](ctx, c, args...)
	if err != nil {
		return nil, err
	}
	inUse := map[string]bool{}
	if opts.AllImages && len(rows) > 0 {
		if inUse, err = imagesInUse(ctx, c, removing); err != nil {
			return nil, err
		}
	}
	var out []Item
	for _, r := range rows {
		if inUse[r.ID] {
			continue
		}
		created := docker.ParseTime(r.CreatedAt)
		if !opts.oldEnough(created) {
			continue
		}
		size, _ := docker.ParseSize(r.Size)
		it := Item{Kind: KindImages, ID: short(r.ID), Name: "<none>", Size: size, Created: created, Status: StatusPlanned, ref: r.ID}
		if r.Repository != "<none>" && r.Repository != "" {
			it.Name = r.Repository
			if r.Tag != "<none>" && r.Tag != "" {
				it.Name += ":" + r.Tag
			}
			it.ref = it.Name // untag by name: an ID shared by several tags is refused
		}
		out = append(out, it)
	}
	return out, nil
}

// imagesInUse returns the IDs of images used by containers that are not
// being removed.
func imagesInUse(ctx context.Context, c *docker.Client, removing map[string]bool) (map[string]bool, error) {
	out, err := c.Run(ctx, "container", "ls", "--all", "--quiet", "--no-trunc")
	if err != nil {
		return nil, err
	}
	var keep []string
	for _, id := range strings.Fields(string(out)) {
		if !removing[id] {
			keep = append(keep, id)
		}
	}
	used := map[string]bool{}
	if len(keep) == 0 {
		return used, nil
	}
	out, err = c.Run(ctx, append([]string{"container", "inspect", "--format", "{{.Image}}"}, keep...)...)
	if err != nil {
		return nil, err
	}
	for _, id := range strings.Fields(string(out)) {
		used[id] = true
	}
	return used, nil
}

var hex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)

func anonymous(name, labels string) bool {
	return strings.Contains(labels, "com.docker.volume.anonymous") || hex64.MatchString(name)
}

func buildCache(ctx context.Context, c *docker.Client, opts Options) (Item, bool, error) {
	usage, err := c.Disk(ctx)
	if err != nil {
		return Item{}, false, err
	}
	for _, u := range usage {
		if u.Type != "Build Cache" || u.Reclaimable == 0 {
			continue
		}
		it := Item{Kind: KindBuildCache, ID: "-", Name: "build cache", Size: u.Reclaimable, Status: StatusPlanned}
		if opts.OlderThan > 0 {
			it.Note = "entries older than " + opts.OlderThan.String() + " (size is the most it can free)"
		}
		return it, true, nil
	}
	return Item{}, false, nil
}

func short(id string) string {
	id = strings.TrimPrefix(id, "sha256:")
	if len(id) > 12 {
		return id[:12]
	}
	return id
}

// totalLine finds the freed space in "docker builder prune" output.
var totalLine = regexp.MustCompile(`(?m)^Total(?: reclaimed space)?:\s*(\S+)`)

// Remove removes one planned item. It never forces: a container that was
// started, or an image a new container uses, is refused by Docker and
// reported as failed.
func Remove(ctx context.Context, c *docker.Client, it *Item, opts Options) error {
	var args []string
	switch it.Kind {
	case KindContainers:
		args = []string{"container", "rm", it.ref}
		if opts.Volumes {
			// Also its anonymous volumes, which would otherwise only become
			// unused after this run. Named volumes are kept by docker.
			args = []string{"container", "rm", "--volumes", it.ref}
		}
	case KindImages:
		args = []string{"image", "rm", it.ref}
	case KindNetworks:
		args = []string{"network", "rm", it.ref}
	case KindVolumes:
		args = []string{"volume", "rm", it.ref}
	case KindBuildCache:
		args = []string{"builder", "prune", "--force"}
		if opts.OlderThan > 0 {
			args = append(args, "--filter", "until="+opts.OlderThan.String())
		}
	default:
		return fmt.Errorf("internal error: unknown kind %q", it.Kind)
	}
	out, err := c.Run(ctx, args...)
	if err != nil {
		return err
	}
	if it.Kind == KindBuildCache {
		it.Size = 0
		if m := totalLine.FindStringSubmatch(string(out)); m != nil {
			it.Size, _ = docker.ParseSize(m[1])
		}
	}
	return nil
}

// Sort orders items by kind (removal order), then name.
func Sort(items []Item) {
	sort.SliceStable(items, func(i, j int) bool {
		ki, kj := slices.Index(Kinds, items[i].Kind), slices.Index(Kinds, items[j].Kind)
		if ki != kj {
			return ki < kj
		}
		return items[i].Name < items[j].Name
	})
}
