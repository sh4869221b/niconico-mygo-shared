"""Reproduce or verify the MyGo source tree from a Desktop git checkout."""

import argparse
import io
import subprocess
import tarfile
import tempfile
from pathlib import Path

COMMIT = "e1c7fcf0a47072d45cbb71ab6aa7cb7101f62dac"
TREE = "af9b08c80cb5e5f33319166aaf3b56739bba7386"
SKIP = {".bun-version", ".gitattributes", ".gitignore", "AGENTS.md", "README.md",
        "bun.lock", "go.mod", "mise.toml", "package.json", "tsconfig.json"}
ROOT = Path(__file__).resolve().parents[1] / "mygo"
PATCHES = ("windows-rate.patch", "windows-buffering.patch",
           "label-scratch.patch", "long-label.patch", "repeated-label.patch",
           "instance-capacity.patch", "atlas-growth.patch", "scrolling-label.patch",
           "label-key.patch", "label-retry.patch", "d3d11-atlas.patch",
           "subpixel-damage.patch", "glyph-damage.patch", "stable-glyphs.patch",
           "label-burst.patch", "label-placement.patch")
PATCH_FILES = ("ui/video/mf_windows.go", "ui/video/mf_rate_windows_test.go",
               "internal/text/label.go", "internal/text/label_test.go",
               "ui/runtime.go", "ui/text_label.go", "ui/text_label_test.go",
               "internal/gpu/gpu.go", "internal/gpu/glyph_test.go",
               "internal/scene/atlas.go", "internal/scene/atlas_test.go",
               "internal/text/raster.go", "internal/gpu/d3d11/d3d11.go",
               "internal/scene/damage.go", "internal/scene/transform.go",
               "internal/text/dwrite_windows.go", "internal/text/stroke_atlas_test.go")
ADDED_FILES = ("ui/video/mf_buffering_windows_test.go", "internal/gpu/d3d11/atlas_windows_test.go",
               "internal/raster/damage_test.go", "internal/scene/damage_test.go",
               "internal/text/burst_windows.go",
               "internal/text/burst_windows_test.go",
               "ui/burst_windows.go")


def apply_patches(files):
    # Apply only to copies from the pinned tree, never to the checkout.
    # Each patch is a git diff -U0 against the preceding step.
    with tempfile.TemporaryDirectory() as tmp:
        root = Path(tmp)
        for name in PATCH_FILES:
            path = root / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(files[name])
        for name in PATCHES:
            patch = Path(__file__).resolve().with_name(name)
            subprocess.run(["git", "-c", "core.autocrlf=false", "apply", "--no-index",
                            "--unidiff-zero", "--whitespace=error", "-p2", str(patch)],
                           cwd=root, check=True)
        expected = {*PATCH_FILES, *ADDED_FILES}
        actual = {p.relative_to(root).as_posix() for p in root.rglob("*") if p.is_file()}
        if actual != expected:
            raise SystemExit(f"unexpected patch outputs: {sorted(actual ^ expected)}")
        for name in expected:
            files[name] = (root / name).read_bytes()


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("desktop", help="Path to niconico-desktop-mygo with the source commit")
    parser.add_argument("--create", action="store_true", help="Create a fresh mygo/ directory instead of comparing")
    args = parser.parse_args()
    git = ["git", "-C", args.desktop]
    source = COMMIT + ":dependencies/mygo"
    tree = subprocess.check_output([*git, "rev-parse", source], text=True).strip()
    if tree != TREE:
        raise SystemExit(f"unexpected engine source {tree}")
    data = subprocess.check_output([*git, "archive", "--format=tar", tree])
    files = {}
    with tarfile.open(fileobj=io.BytesIO(data)) as archive:
        for entry in archive:
            if entry.isdir() or entry.name in SKIP:
                continue
            path = ROOT / entry.name
            if not entry.isfile() or not path.resolve().is_relative_to(ROOT):
                raise SystemExit(f"unexpected source file {entry.name}")
            content = archive.extractfile(entry).read()
            if path.suffix == ".go":
                content = content.replace(b"github.com/egoist/mygo", b"github.com/sh4869221b/niconico-mygo-shared/mygo")
            files[entry.name] = content
    apply_patches(files)
    if args.create:
        ROOT.mkdir()
    expected = set()
    for name, content in files.items():
        path = ROOT / name
        if args.create:
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_bytes(content)
        if not path.is_file() or path.read_bytes() != content:
            raise SystemExit(f"missing or changed: {path}")
        expected.add(path)
    extras = {p for p in ROOT.rglob("*") if p.is_file()} - expected
    if extras:
        raise SystemExit(f"unexpected engine files: {sorted(extras)}")
    print(f"Verified {len(expected)} files from {tree} with {', '.join(PATCHES)}")


if __name__ == "__main__":
    main()
