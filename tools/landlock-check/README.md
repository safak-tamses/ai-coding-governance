# landlock-check

Standalone proof of Linux Landlock runtime enforcement (master plan §8, §15.2).
Linux-only (`//go:build linux`). After `RestrictFilesystem`, writes inside the
allowed dir succeed and writes outside are denied.

```bash
GOOS=linux GOARCH=arm64 go build -o landlock-check ./tools/landlock-check
# on a Linux host/VM (kernel >= 5.13 with landlock LSM enabled):
LLBASE=/var/tmp ./landlock-check
# -> RESULT: LANDLOCK ENFORCED (inside allowed, outside denied) ✓
```

Verified on 2026-11-18 in a lima Linux VM (kernel 7.3.0 aarch64).
