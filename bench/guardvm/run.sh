#!/usr/bin/env bash
# Measures M33's stack guard regions (MADV_GUARD_INSTALL, Linux 6.13+) in
# a KVM guest, for hosts whose kernel is older (M33 T2,
# docs/performance.md "Stack guard regions").
#
# Usage: bench/guardvm/run.sh <vmlinuz> [log]   (from the repository root)
#
# <vmlinuz>: an x86-64 kernel >= 6.13 with initramfs, devtmpfs and the
# 8250 serial console built in, e.g. a mainline build from
# kernel.ubuntu.com/mainline (extract the linux-image-unsigned .deb with
# dpkg-deb -x; no modules needed). The guest's root is an initramfs:
# static busybox (/usr/bin/busybox), the M25 benchmarks built statically
# (GBC with -release through a cc wrapper adding -static; Go with
# CGO_ENABLED=0), manyg.go, the stack-guard fixtures and tm.go; guest.sh
# runs in it and its output (the serial console) goes to [log]
# (default tmp/guardvm.log). Needs a static glibc (libc.a) and access to
# /dev/kvm; set DOCKER_KVM=1 to run qemu in an ubuntu:24.04 container
# given the device when the user cannot open /dev/kvm directly but may
# run docker. QEMU (default qemu-system-x86_64), MEM (6G), SMP (8).
# GUEST: the script run in the guest (default bench/guardvm/guest.sh, M33;
# bench/guardvm/m66.sh measures M66's stack reuse).
set -euo pipefail
root=$(cd "$(dirname "$0")/../.." && pwd)
kernel=$(realpath "$1")
log=$(realpath -m "${2:-$root/tmp/guardvm.log}")
here=$root/bench/guardvm
work=$(mktemp -d "$root/tmp/guardvm.XXXXXX")
trap 'rm -rf "$work"' EXIT
qemu=$(command -v "${QEMU:-qemu-system-x86_64}")
[ -x /usr/bin/busybox ] && file -L /usr/bin/busybox | grep -q 'statically linked' ||
	{ echo "need a static /usr/bin/busybox" >&2; exit 1; }

b=$work/root/b
mkdir -p "$b" "$work/root"/{bin,proc,sys,dev,tmp}
printf '#!/bin/sh\nexec "${CC:-cc}" "$@" -static\n' > "$work/ccstatic"
chmod +x "$work/ccstatic"
cd "$root"
go build -o "$work/gbc" ./cmd/gbc
gbc() { "$work/gbc" build -release -cc "$work/ccstatic" "$@"; }
for n in spawn daisy pingpong workerpool mutexcount atomiccount parsum fanin goexit; do
	gbc -lang=gbc -gbc-syntax -o "$b/$n.gbc" "bench/$n.go"
	src=bench/$n.go; [ -f "bench/go/$n.go" ] && src=bench/go/$n.go
	CGO_ENABLED=0 go build -o "$b/$n.go" "$src"
done
gbc -o "$b/manyg.gbc" "$here/manyg.go"
CGO_ENABLED=0 go build -o "$b/manyg.go" "$here/manyg.go"
gbc -o "$b/stackguard.gbc" testdata/sched/stackguard.go
gbc -o "$b/sched_overflow.gbc" testdata/run/sched_overflow.go
gbc -o "$b/sched_overflow_reuse.gbc" testdata/run/sched_overflow_reuse.go
CGO_ENABLED=0 go build -o "$b/tm" "$here/tm.go"

cp /usr/bin/busybox "$work/root/bin/busybox"
for c in sh mount uname cat echo poweroff grep head nproc; do ln -s busybox "$work/root/bin/$c"; done
cp "${GUEST:-$here/guest.sh}" "$work/root/guest.sh"
cat > "$work/root/init" <<'EOF'
#!/bin/sh
export PATH=/bin
mount -t proc proc /proc
mount -t sysfs sys /sys
mount -t devtmpfs dev /dev
mount -t tmpfs tmp /tmp
echo "=== guest: Linux $(uname -r), $(nproc) CPUs, $(grep MemTotal /proc/meminfo)"
cd /b
sh /guest.sh 2>&1
echo "=== done"
poweroff -f
EOF
chmod +x "$work/root/init"
(cd "$work/root" && find . | cpio -o -H newc --quiet | gzip -1) > "$work/initrd.gz"

boot=("$qemu" -enable-kvm -cpu host -smp "${SMP:-8}" -m "${MEM:-6G}"
	-kernel "$kernel" -initrd "$work/initrd.gz" -nographic -no-reboot
	-append "console=ttyS0 quiet panic=-1 rdinit=/init")
if [ "${DOCKER_KVM:-}" = 1 ]; then
	# The container sees the host's paths (qemu's prefix, the kernel, the
	# work directory and the log) at the same places.
	vols=(-v "$(dirname "$(dirname "$(realpath "$qemu")")"):$(dirname "$(dirname "$(realpath "$qemu")")"):ro"
		-v "$(dirname "$kernel"):$(dirname "$kernel"):ro" -v "$work:$work"
		-v "$(dirname "$log"):$(dirname "$log")")
	[ -d /home/linuxbrew ] && vols+=(-v /home/linuxbrew:/home/linuxbrew:ro)
	docker run --rm --device /dev/kvm --user "$(id -u):$(id -g)" \
		--group-add "$(stat -c %g /dev/kvm)" "${vols[@]}" ubuntu:24.04 \
		"${boot[@]}" > "$log" 2>&1 < /dev/null
else
	"${boot[@]}" > "$log" 2>&1 < /dev/null
fi
grep -E "^(===|---|RESULT|goroutines|exit|gbc: stack|fatal|sched_overflow|total)" "$log" | tr -d "\r"
