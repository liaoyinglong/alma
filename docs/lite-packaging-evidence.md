# P4a: prove what actually leaves the package

These are same-checkout Linux measurements of the **resource stage**, not the size of a distributable app. Both packagers call the same staging code. The test copied real files from this repo, then walked the directories and built deterministic gzip tar archives. No mock binaries were included or substituted. The optional desktop TUI and managed Computer Use bundle had not been built in this scoped run, so their savings are **not** in these numbers.

| Physical resource slice | Full → Lite files | Full → Lite bytes (files) | Full → Lite bytes (tar.gz) |
|---|---:|---:|---:|
| Standalone server | 120 → 35 | 1,863,716 → 1,041,566 | 719,087 → 268,526 |
| Native desktop sidecar incl. AppIcons | 151 → 66 | 5,869,511 → 5,047,361 | 4,475,558 → 4,024,926 |

Both: 52 built-in skill directories → 29. The 23 names live in one manifest used by the Go runtime, Node runtime and physical packager. Every file underneath a dropped directory is gone, including examples and icons. The standalone product never shipped the managed Computer Use MCP module; on desktop the Full packager can include it and the Lite packager omits it even when the compiled JS is already present.

To reproduce the slice (from the repository root, Node and Python 3.11+; use a fresh directory):
```sh
out=$(mktemp -d)
for product in desktop server; do
  for profile in full lite; do
    node scripts/stage-profile-resources.mjs "$PWD" "$out/$product/$profile" "$product" "$profile"
  done
  python3 scripts/audit-package-profile.py "$product" "$out/$product/full" "$out/$product/lite" "$out/$product/report" --resources-only
done
```

**Full-distribution evidence:** the separate `Lite package audit` workflow builds Full and Lite from the **same revision and architecture** for each product, boots both packaged servers or runs native `-self-test` with temporary data, then emits actual full/lite manifests and a comparison. The comparison fails on a missing compiled Go server, JS bundle, screen JPEG worker, presentation preview worker, web UI, shared CLI, or incorrectly included/excluded confirmed resources (including a compiled managed MCP launcher in native Full). It does not start an external agent or pair a phone. The report's `tar_gz_bytes` is a comparable normalized compression size, not an installer download measurement for Windows, Android or macOS.

Source and shared binaries still exist. In particular this PR does **not** remove all browser implementation from the Node bundle; native screen/remote, general web fetching, manual artifact presentation, ACP and user MCP use shared pieces. No database or installed user files are touched. No APK-size or end-to-end real-device claim is made.
