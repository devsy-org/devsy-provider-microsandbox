package msb

import (
	"fmt"
	"strconv"
)

const (
	flagRuntime   = "--runtime-conf"
	msbCmdRun     = "run"
	msbFlagDetach = "--detach"
	flagRootDisk  = "--root-disk"
)

// runArgs builds a detached `msb run` invocation, matching microsandbox's own
// ENTRYPOINT/CMD split: --entrypoint sets the executable, and a trailing "--"
// plus argv overrides the image CMD. Environment and label values never
// appear in argv: runtimeConf names a file that references them by host variable
// (see writeEnvConf).
func runArgs(sandbox string, spec Spec, runtimeConf string) []string {
	args := []string{msbCmdRun, msbFlagDetach, "--name", sandbox}
	if spec.AllowRecreate {
		args = append(args, "--replace")
	}
	if spec.Entrypoint != "" {
		args = append(args, "--entrypoint", spec.Entrypoint)
	}
	if runtimeConf != "" {
		args = append(args, flagRuntime, runtimeConf)
	}
	args = append(args, runtimeArgs(spec)...)
	args = append(args, resourceArgs(spec)...)
	args = append(args, mountArgs(spec.Mounts)...)
	args = append(args, spec.Image)
	if len(spec.Cmd) > 0 {
		args = append(args, "--")
		args = append(args, spec.Cmd...)
	}
	return args
}

func runtimeArgs(spec Spec) []string {
	var args []string
	if spec.User != "" {
		args = append(args, "--user", spec.User)
	}
	if spec.IdleTimeout > 0 {
		args = append(args, "--idle-timeout", spec.IdleTimeout.String())
	}
	if spec.BlockEgress {
		args = append(args, "--net-default-egress", "deny")
	}
	return args
}

func resourceArgs(spec Spec) []string {
	var args []string
	if spec.Memory > 0 {
		args = append(args, "--memory", fmt.Sprintf("%dM", spec.Memory))
	}
	if spec.MaxMemory > 0 {
		args = append(args, "--max-memory", fmt.Sprintf("%dM", spec.MaxMemory))
	}
	if spec.CPUs > 0 {
		args = append(args, "--cpus", strconv.Itoa(int(spec.CPUs)))
	}
	if spec.MaxCPUs > 0 {
		args = append(args, "--max-cpus", strconv.Itoa(int(spec.MaxCPUs)))
	}
	if spec.Ephemeral {
		disk := "tmpfs"
		if spec.RootDiskGB > 0 {
			disk = fmt.Sprintf("tmpfs:%dG", spec.RootDiskGB)
		}
		args = append(args, flagRootDisk, disk)
	} else if spec.RootDiskGB > 0 {
		args = append(args, flagRootDisk, fmt.Sprintf("%dG", spec.RootDiskGB))
	}
	return args
}

func mountArgs(mounts []Mount) []string {
	var args []string
	for _, m := range mounts {
		switch {
		case m.Tmpfs:
			args = append(args, "--tmpfs", m.Target)
		case m.Volume != "":
			args = append(args, "--mount-named", m.Volume+":"+m.Target)
		case m.Source != "" && m.File:
			args = append(args, "--mount-file", bindMountSpec(m))
		case m.Source != "":
			args = append(args, "--mount-dir", bindMountSpec(m))
		}
	}
	return args
}

func namedVolumes(mounts []Mount) []string {
	var vols []string
	for _, m := range mounts {
		if !m.Tmpfs && m.Volume != "" {
			vols = append(vols, m.Volume)
		}
	}
	return vols
}
