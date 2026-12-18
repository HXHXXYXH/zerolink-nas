package bindmount

import "testing"

func TestParseProcMountsAccuracyAndOctalUnescape(t *testing.T) {
	// Critical Linux gotcha test: "errors=remount-ro" on an RW mount MUST NOT trigger StateMountedRO!
	sample := `/dev/mapper/cachedev1 /share/CACHEDEV1_DATA ext4 rw,relatime,errors=remount-ro 0 0
/dev/mapper/cachedev1 /share/CACHEDEV1_DATA/MediaTV/Movies ext4 ro,relatime,errors=remount-ro 0 0
/dev/mapper/cachedev1 /share/CACHEDEV1_DATA/Shared/My\040Courses ext4 ro,noatime 0 0
/dev/mapper/cachedev1 /share/CACHEDEV1_DATA/Shared/OopsRW ext4 rw,relatime,errors=remount-ro 0 0
/dev/mapper/cachedev1 /share/CACHEDEV1_DATA/Shared/Stacked ext4 rw,relatime 0 0
/dev/mapper/cachedev1 /share/CACHEDEV1_DATA/Shared/Stacked ext4 ro,relatime 0 0
`
	mounts := ParseProcMounts(sample)

	st1, _ := EvaluateMountState("/share/CACHEDEV1_DATA/MediaTV/Movies", mounts)
	if st1 != StateMountedRO {
		t.Fatalf("expected StateMountedRO for Movies, got %s", st1)
	}

	// Octal \040 unescaped to space
	st2, _ := EvaluateMountState("/share/CACHEDEV1_DATA/Shared/My Courses", mounts)
	if st2 != StateMountedRO {
		t.Fatalf("expected StateMountedRO for escaped path with space, got %s", st2)
	}

	// RW mount with errors=remount-ro MUST be StateWarningRW!
	st3, _ := EvaluateMountState("/share/CACHEDEV1_DATA/Shared/OopsRW", mounts)
	if st3 != StateWarningRW {
		t.Fatalf("expected StateWarningRW for rw+errors=remount-ro mount, got %s", st3)
	}

	// Stacked mounts: last entry wins (ro)
	st4, _ := EvaluateMountState("/share/CACHEDEV1_DATA/Shared/Stacked", mounts)
	if st4 != StateMountedRO {
		t.Fatalf("expected last stacked mount entry (StateMountedRO) to win, got %s", st4)
	}

	// Unmounted target
	st5, _ := EvaluateMountState("/share/CACHEDEV1_DATA/Shared/NotMounted", mounts)
	if st5 != StateUnmounted {
		t.Fatalf("expected StateUnmounted, got %s", st5)
	}
}
