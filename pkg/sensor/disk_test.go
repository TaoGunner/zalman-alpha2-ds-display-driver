package sensor

import (
	"path/filepath"
	"testing"
)

func TestStripPartitionNVMe(t *testing.T) {
	cases := []struct{ in, want string }{
		{"/dev/nvme0n1p2", "/dev/nvme0n1"},
		{"/dev/nvme0n1", "/dev/nvme0n1"},
		{"/dev/nvme0n1p", "/dev/nvme0n1"},
	}
	for _, c := range cases {
		if got := stripPartition(c.in); got != c.want {
			t.Fatalf("stripPartition(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestStripPartitionSATA(t *testing.T) {
	cases := []struct{ in, want string }{
		{"/dev/sda2", "/dev/sda"},
		{"/dev/sda", "/dev/sda"},
		{"/dev/mmcblk0p1", "/dev/mmcblk0"},
	}
	for _, c := range cases {
		if got := stripPartition(c.in); got != c.want {
			t.Fatalf("stripPartition(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestDeviceForMount(t *testing.T) {
	root := setupProcRoot(t)
	writeSysFile(t, filepath.Join(root, "mounts"),
		"tmpfs /tmp tmpfs rw 0 0\n/dev/nvme0n1p2 / ext4 rw 0 0\n/dev/nvme0n1p1 /boot vfat rw 0 0\n")

	dev, err := deviceForMount("/")
	if err != nil {
		t.Fatal(err)
	}
	if dev != "/dev/nvme0n1p2" {
		t.Fatalf("got %q, want /dev/nvme0n1p2", dev)
	}
}

func TestDeviceForMountNotFound(t *testing.T) {
	root := setupProcRoot(t)
	writeSysFile(t, filepath.Join(root, "mounts"), "/dev/nvme0n1p2 / ext4 rw 0 0\n")

	if _, err := deviceForMount("/nonexistent"); err == nil {
		t.Fatal("expected error when mount point is missing")
	}
}

func TestDiskSensorName(t *testing.T) {
	sys := setupSysRoot(t)
	setupProcRoot(t)

	writeSysFile(t, filepath.Join(sys, "class", "block", "nvme0n1", "device", "model"), "Samsung SSD 980 1TB\n")
	writeSysFile(t, filepath.Join(procRoot, "mounts"), "/dev/nvme0n1p2 / ext4 rw 0 0\n")

	name, err := NewDiskSensor("/").Name()
	if err != nil {
		t.Fatal(err)
	}
	if name != "Samsung SSD 980 1TB" {
		t.Fatalf("got %q, want %q", name, "Samsung SSD 980 1TB")
	}
}

func TestDiskSensorNameNoModel(t *testing.T) {
	setupSysRoot(t)
	setupProcRoot(t)

	writeSysFile(t, filepath.Join(procRoot, "mounts"), "/dev/mapper/vg-root / ext4 rw 0 0\n")

	if _, err := NewDiskSensor("/").Name(); err == nil {
		t.Fatal("expected error for mapper device without model")
	}
}

func TestDiskSensorSizes(t *testing.T) {
	s := NewDiskSensor(t.TempDir())

	total, err := s.Total()
	if err != nil {
		t.Fatal(err)
	}
	free, err := s.Free()
	if err != nil {
		t.Fatal(err)
	}
	used, err := s.Used()
	if err != nil {
		t.Fatal(err)
	}

	if total == 0 {
		t.Fatal("total must be non-zero")
	}
	if free > total {
		t.Fatalf("free %d > total %d", free, total)
	}
	if used != total-free {
		t.Fatalf("used %d != total %d − free %d", used, total, free)
	}
}

func TestDiskSensorSizesError(t *testing.T) {
	s := NewDiskSensor(filepath.Join(t.TempDir(), "missing"))

	if _, err := s.Total(); err == nil {
		t.Fatal("expected error for missing mount point")
	}
}
