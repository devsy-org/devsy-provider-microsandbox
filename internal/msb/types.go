package msb

import (
	"io"
	"time"
)

// Spec describes a detached MicroSandbox VM.
type Spec struct {
	AllowRecreate bool
	Image         string
	User          string
	Entrypoint    string
	Cmd           []string
	Memory        uint32
	CPUs          uint8
	Env           map[string]string
	Labels        map[string]string
	// GeneratedLabels contains public operational metadata set by the provider,
	// never request labels or values derived from guest environment variables.
	GeneratedLabels map[string]string
	Ephemeral       bool
	IdleTimeout     time.Duration
	Mounts          []Mount
	MaxMemory       uint32
	MaxCPUs         uint8
	BlockEgress     bool
	RootDiskGB      uint32
}

// Mount describes a MicroSandbox bind, named-volume, or tmpfs mount.
type Mount struct {
	Target   string
	Source   string
	Volume   string
	Tmpfs    bool
	ReadOnly bool
	Policy   MountPolicy
	// File marks a bind mount whose host source is a regular file. Client.Create
	// sets it after resolving the source; mountArgs then uses --mount-file.
	File bool
}

// Info is the inspect result needed by runtime lifecycle operations.
type Info struct {
	Name      string
	Running   bool
	CreatedAt time.Time
	Labels    map[string]string
	Mounts    []Mount
}

// ExecRequest carries a non-PTY command and its byte streams.
// Exec and Execute own Stdin and close it on return. Close must unblock a pending Read.
type ExecRequest struct {
	Command string
	Argv    []string
	User    string
	Stdin   io.ReadCloser
	Stdout  io.Writer
	Stderr  io.Writer
}
