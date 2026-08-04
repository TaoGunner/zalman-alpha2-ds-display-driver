package sensor

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
)

// DiskSensor reads disk information for a mount point.
type DiskSensor interface {
	// Name returns the disk model from sysfs (e.g. "Samsung SSD 980 1TB").
	// Works for NVMe and SATA. Returns an error for LVM/mapper/UUID links.
	Name() (string, error)

	// Total returns the file system size in bytes.
	Total() (uint64, error)

	// Used returns the used size in bytes (Total − Free). One statfs call.
	Used() (uint64, error)

	// Free returns the size available to unprivileged users in bytes (f_bavail × f_frsize).
	Free() (uint64, error)
}

type diskSensor struct {
	path string // mount point (e.g. "/")
}

// NewDiskSensor creates a DiskSensor for the given mount point.
func NewDiskSensor(path string) DiskSensor {
	return &diskSensor{path: path}
}

// Name finds the block device in /proc/mounts for the mount point, strips the
// partition suffix (nvme0n1p2 → nvme0n1, sda2 → sda) and reads the model from
// /sys/class/block/<dev>/device/model.
func (s *diskSensor) Name() (string, error) {
	dev, err := deviceForMount(s.path)
	if err != nil {
		return "", err
	}
	base := strings.TrimPrefix(stripPartition(dev), "/dev/")
	data, err := os.ReadFile(filepath.Join(sysRoot, "class", "block", base, "device", "model"))
	if err != nil {
		return "", fmt.Errorf("read model for %s: %w", base, err)
	}
	return strings.TrimSpace(string(data)), nil
}

// Total is f_blocks × f_frsize (not f_bsize — f_frsize is the real block size).
func (s *diskSensor) Total() (uint64, error) {
	stat, err := s.statfs()
	if err != nil {
		return 0, err
	}
	return uint64(stat.Blocks) * uint64(stat.Frsize), nil
}

// Free is f_bavail × f_frsize (available to unprivileged users).
func (s *diskSensor) Free() (uint64, error) {
	stat, err := s.statfs()
	if err != nil {
		return 0, err
	}
	return uint64(stat.Bavail) * uint64(stat.Frsize), nil
}

// Used is a single statfs call, Total − Free.
func (s *diskSensor) Used() (uint64, error) {
	stat, err := s.statfs()
	if err != nil {
		return 0, err
	}
	total := uint64(stat.Blocks) * uint64(stat.Frsize)
	free := uint64(stat.Bavail) * uint64(stat.Frsize)
	return total - free, nil
}

// statfs wraps syscall.Statfs_t.
func (s *diskSensor) statfs() (syscall.Statfs_t, error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(s.path, &stat); err != nil {
		return stat, fmt.Errorf("statfs %s: %w", s.path, err)
	}
	return stat, nil
}

// deviceForMount finds the block device for a mount point in /proc/mounts.
func deviceForMount(mount string) (string, error) {
	data, err := os.ReadFile(filepath.Join(procRoot, "mounts"))
	if err != nil {
		return "", fmt.Errorf("read mounts: %w", err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[1] == mount {
			return fields[0], nil
		}
	}
	return "", fmt.Errorf("mount point %s not found in mounts", mount)
}

// stripPartition removes the partition suffix from a block device.
//
// NVMe: nvme0n1p2 → nvme0n1 (cuts "p" + digits after a digit);
// SATA: sda2 → sda (cuts trailing digits).
func stripPartition(dev string) string {
	// NVMe: nvme0n1p2 → nvme0n1
	if i := strings.LastIndex(dev, "p"); i > 0 {
		allDigits := true
		for _, c := range dev[i+1:] {
			if c < '0' || c > '9' {
				allDigits = false
				break
			}
		}
		if allDigits && dev[i-1] >= '0' && dev[i-1] <= '9' {
			return dev[:i]
		}
	}
	// A whole NVMe disk (nvme0n1) already has trailing digits — keep them.
	if matches, _ := regexp.MatchString(`nvme\d+n\d+$`, dev); matches {
		return dev
	}
	// SATA: sda2 → sda
	i := len(dev)
	for i > 0 && dev[i-1] >= '0' && dev[i-1] <= '9' {
		i--
	}
	return dev[:i]
}
