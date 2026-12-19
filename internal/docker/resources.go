package docker

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// --- disk usage ---

// DiskUsage is one row of "docker system df".
type DiskUsage struct {
	Type        string `json:"type"`
	Total       int    `json:"total"`
	Active      int    `json:"active"`
	Size        int64  `json:"size"`
	Reclaimable int64  `json:"reclaimable"`
}

type dfRow struct {
	Type, TotalCount, Active, Size, Reclaimable string
}

// Disk returns the space used by images, containers, volumes and the build
// cache.
func (c *Client) Disk(ctx context.Context) ([]DiskUsage, error) {
	rows, err := JSONLines[dfRow](ctx, c, "system", "df", "--format", "{{json .}}")
	if err != nil {
		return nil, err
	}
	out := make([]DiskUsage, 0, len(rows))
	for _, r := range rows {
		d := DiskUsage{Type: r.Type}
		d.Total, _ = strconv.Atoi(r.TotalCount)
		d.Active, _ = strconv.Atoi(r.Active)
		var err error
		if d.Size, err = ParseSize(r.Size); err != nil {
			return nil, err
		}
		if d.Reclaimable, err = ParseSize(r.Reclaimable); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// --- containers ---

// Container is one row of "docker ps".
type Container struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Image   string    `json:"image"`
	State   string    `json:"state"`
	Status  string    `json:"status"`
	Created time.Time `json:"created"`
}

type psRow struct {
	ID, Names, Image, State, Status, CreatedAt string
}

// dockerTime is the layout of CreatedAt in docker's JSON output.
const dockerTime = "2006-01-02 15:04:05.999999999 -0700 MST"

// ParseTime reads a CreatedAt value; it returns the zero time when it
// cannot.
func ParseTime(s string) time.Time {
	t, err := time.Parse(dockerTime, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// Containers lists containers, running only unless all is set.
func (c *Client) Containers(ctx context.Context, all bool) ([]Container, error) {
	args := []string{"container", "ls", "--no-trunc", "--format", "{{json .}}"}
	if all {
		args = append(args, "--all")
	}
	rows, err := JSONLines[psRow](ctx, c, args...)
	if err != nil {
		return nil, err
	}
	out := make([]Container, 0, len(rows))
	for _, r := range rows {
		out = append(out, Container{
			ID: r.ID, Name: strings.Split(r.Names, ",")[0], Image: r.Image,
			State: r.State, Status: r.Status, Created: ParseTime(r.CreatedAt),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// AmbiguousError means a container query matched several containers.
type AmbiguousError struct {
	Query   string
	Matches []Container
}

func (e *AmbiguousError) Error() string {
	names := make([]string, len(e.Matches))
	for i, m := range e.Matches {
		names[i] = m.Name
	}
	return fmt.Sprintf("%q matches %d containers: %s", e.Query, len(e.Matches), strings.Join(names, ", "))
}

// NotFoundError means no container matched a query.
type NotFoundError struct{ Query string }

func (e *NotFoundError) Error() string { return fmt.Sprintf("no container matches %q", e.Query) }

// Resolve finds the container a user means by query among list: an exact
// name, an ID prefix, or else a unique name containing query (so "web"
// finds "myapp-web-1", the name Docker Compose gives).
func Resolve(list []Container, query string) (Container, error) {
	for _, c := range list {
		if c.Name == query {
			return c, nil
		}
	}
	var byID, bySub []Container
	for _, c := range list {
		if len(query) >= 3 && strings.HasPrefix(c.ID, strings.ToLower(query)) {
			byID = append(byID, c)
		}
		if strings.Contains(c.Name, query) {
			bySub = append(bySub, c)
		}
	}
	for _, matches := range [][]Container{byID, bySub} {
		switch len(matches) {
		case 0:
			continue
		case 1:
			return matches[0], nil
		default:
			return Container{}, &AmbiguousError{Query: query, Matches: matches}
		}
	}
	return Container{}, &NotFoundError{Query: query}
}

// --- stats ---

// Stats is one container's resource usage.
type Stats struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	CPUPercent float64 `json:"cpu_percent"`
	MemUsage   int64   `json:"mem_usage"`
	MemLimit   int64   `json:"mem_limit"`
	MemPercent float64 `json:"mem_percent"`
	NetRx      int64   `json:"net_rx"`
	NetTx      int64   `json:"net_tx"`
	BlockRead  int64   `json:"block_read"`
	BlockWrite int64   `json:"block_write"`
	PIDs       int     `json:"pids"`
}

type statsRow struct {
	ID, Name, CPUPerc, MemUsage, MemPerc, NetIO, BlockIO, PIDs string
}

// Stats samples resource usage once for the given containers, or for all
// running ones when none are given.
func (c *Client) Stats(ctx context.Context, containers []string) ([]Stats, error) {
	args := append([]string{"container", "stats", "--no-stream", "--no-trunc", "--format", "{{json .}}"}, containers...)
	rows, err := JSONLines[statsRow](ctx, c, args...)
	if err != nil {
		return nil, err
	}
	out := make([]Stats, 0, len(rows))
	for _, r := range rows {
		s := Stats{ID: r.ID, Name: r.Name, CPUPercent: ParsePercent(r.CPUPerc), MemPercent: ParsePercent(r.MemPerc)}
		s.MemUsage, s.MemLimit = pair(r.MemUsage)
		s.NetRx, s.NetTx = pair(r.NetIO)
		s.BlockRead, s.BlockWrite = pair(r.BlockIO)
		s.PIDs, _ = strconv.Atoi(strings.TrimSpace(r.PIDs))
		out = append(out, s)
	}
	return out, nil
}

// pair reads "620KiB / 15.71GiB".
func pair(s string) (int64, int64) {
	a, b, _ := strings.Cut(s, "/")
	x, _ := ParseSize(a)
	y, _ := ParseSize(b)
	return x, y
}
