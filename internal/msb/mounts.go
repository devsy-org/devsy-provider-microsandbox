package msb

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// StatVirtualization selects MicroSandbox guest stat behavior.
type StatVirtualization string

// Supported MicroSandbox mount policy values.
const (
	StatStrict  StatVirtualization = "strict"
	StatRelaxed StatVirtualization = "relaxed"
	StatOff     StatVirtualization = "off"
)

// HostPermissions selects permissions for files created through a bind mount.
type HostPermissions string

// Supported MicroSandbox mount policy values.
const (
	HostPrivate HostPermissions = "private"
	HostMirror  HostPermissions = "mirror"
)

// MountOwner sets the UID and GID presented by a bind mount.
type MountOwner struct {
	UID uint32
	GID uint32
}

// MountPolicy encodes bind-mount virtualization and ownership options.
type MountPolicy struct {
	StatVirtualization StatVirtualization
	HostPermissions    HostPermissions
	Owner              *MountOwner
}

func mountOptions(m Mount) []string {
	var options []string
	if m.ReadOnly {
		options = append(options, "ro")
	}
	if m.Policy.StatVirtualization != "" {
		options = append(options, "stat-virt="+string(m.Policy.StatVirtualization))
	}
	if m.Policy.HostPermissions != "" {
		options = append(options, "host-perms="+string(m.Policy.HostPermissions))
	}
	if m.Policy.Owner != nil {
		options = append(
			options,
			fmt.Sprintf("uid=%d", m.Policy.Owner.UID),
			fmt.Sprintf("gid=%d", m.Policy.Owner.GID),
		)
	}
	return options
}

// resolveHostMounts returns mounts whose bind sources have symlinks resolved,
// because msb rejects a host path that goes through one (for example /tmp on
// macOS). A resolved source that is a regular file is marked File, because
// msb accepts only directories for --mount-dir. A source that does not exist
// is kept as a directory mount so msb reports it. Guest paths are never
// touched. The input slice is not modified.
func resolveHostMounts(mounts []Mount) ([]Mount, error) {
	resolved := slices.Clone(mounts)
	for i, m := range resolved {
		if m.Source == "" || m.Tmpfs || m.Volume != "" {
			continue
		}
		source, file, err := resolveBindSource(m.Source)
		if err != nil {
			return nil, err
		}
		resolved[i].Source = source
		resolved[i].File = file
	}
	return resolved, nil
}

// resolveBindSource returns the symlink-resolved source and whether it is a
// regular file. A source that does not exist is returned unchanged.
func resolveBindSource(source string) (string, bool, error) {
	path, err := filepath.EvalSymlinks(source)
	if errors.Is(err, fs.ErrNotExist) {
		return source, false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("resolve bind mount host path %q: %w", source, err)
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return source, false, nil
	}
	if err != nil {
		// The *fs.PathError names the resolved path, which the caller's
		// redaction set does not hold yet. Keep only the cause.
		if pathErr, ok := errors.AsType[*fs.PathError](err); ok {
			err = pathErr.Err
		}
		return "", false, fmt.Errorf("stat bind mount host path %q: %w", source, err)
	}
	return path, info.Mode().IsRegular(), nil
}

func bindMountSpec(m Mount) string {
	spec := m.Source + ":" + m.Target
	if options := mountOptions(m); len(options) > 0 {
		spec += ":" + strings.Join(options, ",")
	}
	return spec
}

func bindSourceValues(mounts []Mount) []string {
	var values []string
	for _, mount := range mounts {
		if mount.Source == "" || mount.Tmpfs || mount.Volume != "" {
			continue
		}
		values = append(values, mount.Source)
		if absolute, err := filepath.Abs(mount.Source); err == nil && absolute != mount.Source {
			values = append(values, absolute)
		}
	}
	return values
}
