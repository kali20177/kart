#!/usr/bin/env python3
"""Release packaging helpers for KART's unsigned Viva packages.

`viva package` writes the executable, icon, desktop entry and metadata, but it
has no way to put extra files into a macOS bundle or a Linux .deb (--file is
Windows-only). This script adds the two files every package must ship beside
the program -- the MIT LICENSE and a THIRD_PARTY_NOTICES.md generated from the
modules actually compiled into the binary -- and verifies the result.

Subcommands:
  collect-notices  --binary FILE --output FILE [--license FILE]
  inject-app       --app DIR --license FILE --notices FILE
  verify-app       --app DIR [--expect-version V] [--expect-id ID]
                   [--expect-min-system 12.0] [--expect-executable kart]
  extract-deb      --deb FILE --member PATH --output FILE
  inject-deb       --input FILE --output FILE --license FILE --notices FILE
                   [--package NAME] [--maintainer "Name <email>"]
  verify-deb       --deb FILE [--expect-package kart] [--expect-version V]
                   [--expect-arch amd64] [--expect-depends "zenity | kdialog"]
                   [--require-notices MODULE ...] [--license FILE]
  self-test

Only the Python standard library is used: it runs on the macOS build host and
on the Linux/Windows packaging hosts without extra tools.
"""
from __future__ import annotations

import argparse
import gzip
import hashlib
import io
import json
import os
import plistlib
import re
import subprocess
import sys
import tarfile
import tempfile
from pathlib import Path

NATIVE_DIR = Path(__file__).resolve().parent.parent
REPO_ROOT = NATIVE_DIR.parent
DEFAULT_LICENSE = REPO_ROOT / "LICENSE"

DEB_MTIME = 315532800  # 1980-01-01 UTC, the date viva package uses for every entry.
NOTICE_BASENAME = "THIRD_PARTY_NOTICES.md"


class PackagingError(Exception):
    pass


def fail(message: str) -> "NoReturn":  # type: ignore[name-defined]
    raise PackagingError(message)


def read_file(path: Path) -> bytes:
    try:
        return path.read_bytes()
    except OSError as exc:
        fail(f"cannot read {path}: {exc}")


def write_file(path: Path, data: bytes, mode: int | None = None) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_bytes(data)
    if mode is not None:
        os.chmod(path, mode)


def sha256_file(path: Path) -> str:
    digest = hashlib.sha256()
    with path.open("rb") as handle:
        for chunk in iter(lambda: handle.read(1 << 20), b""):
            digest.update(chunk)
    return digest.hexdigest()


# --------------------------------------------------------------------------
# Third-party notices
# --------------------------------------------------------------------------

def run_go(*args: str, cwd: Path | None = None) -> str:
    try:
        result = subprocess.run(
            ["go", *args], cwd=str(cwd or NATIVE_DIR), capture_output=True, text=True, check=False
        )
    except FileNotFoundError:
        fail("go is not on PATH; it is needed to read the binary's build info and the module cache")
    if result.returncode != 0:
        fail(f"go {' '.join(args)} failed: {result.stderr.strip()}")
    return result.stdout


def parse_build_info(binary: Path) -> list[dict]:
    """Return the modules `go version -m` reports as compiled into binary."""
    output = run_go("version", "-m", str(binary.resolve()))
    modules: list[dict] = []
    pending: dict | None = None
    for line in output.splitlines():
        if not line.startswith("\t"):
            continue
        fields = line[1:].split("\t")
        kind = fields[0]
        if kind == "dep" and len(fields) >= 3:
            pending = {"path": fields[1], "version": fields[2], "replace": None}
            modules.append(pending)
        elif kind == "=>" and pending is not None:
            # dep path version then "=> newpath newversion" (or a local directory).
            replacement = {"path": fields[1], "version": fields[2] if len(fields) > 2 else ""}
            pending["replace"] = replacement
            pending = None
        else:
            pending = None
    return modules


def module_dirs() -> dict[tuple[str, str], str]:
    """Map path@version to the module directory from the build list."""
    output = run_go("list", "-m", "-json", "all")
    decoder = json.JSONDecoder()
    mapping: dict[tuple[str, str], str] = {}
    index = 0
    while index < len(output):
        while index < len(output) and output[index].isspace():
            index += 1
        if index >= len(output):
            break
        module, index = decoder.raw_decode(output, index)
        mapping[(module.get("Path", ""), module.get("Version", ""))] = module.get("Dir", "")
        replace = module.get("Replace") or {}
        if replace:
            mapping[(replace.get("Path", ""), replace.get("Version", ""))] = replace.get("Dir", "")
    return mapping


def license_files(directory: Path) -> list[Path]:
    prefixes = ("LICENSE", "LICENCE", "COPYING", "NOTICE", "UNLICENSE")
    found: list[Path] = []
    try:
        entries = sorted(directory.iterdir(), key=lambda entry: entry.name)
    except OSError:
        return found
    for entry in entries:
        if entry.is_file() and entry.name.upper().startswith(prefixes):
            found.append(entry)
    return found


def collect_notices(binary: Path, license_path: Path, output: Path) -> None:
    modules = parse_build_info(binary)
    if not modules:
        fail(f"go version -m {binary} reported no dependency modules; refusing to write empty notices")
    dirs = module_dirs()
    license_text = read_file(license_path).decode("utf-8", "replace").strip()

    lines: list[str] = []
    lines.append("# KART third-party notices")
    lines.append("")
    lines.append("KART is distributed under the MIT License (see LICENSE, included beside this file).")
    lines.append("")
    lines.append(
        "This file lists the Go modules compiled into the release binary "
        "(`go version -m`), with the licence and notice files from each module's source, "
        "followed by Viva's own third-party notices."
    )
    lines.append("")
    lines.append("## KART")
    lines.append("")
    lines.append("License: MIT")
    lines.append("")
    lines.append(license_text)
    lines.append("")

    seen: set[tuple[str, str]] = set()
    viva_dir: Path | None = None
    missing_dir: list[str] = []
    for module in modules:
        path, version = module["path"], module["version"]
        target, target_version = path, version
        if module["replace"]:
            target = module["replace"]["path"]
            target_version = module["replace"]["version"] or version
        key = (target, target_version)
        if key in seen:
            continue
        seen.add(key)
        directory = dirs.get(key, "")
        if not directory:
            local = Path(target)
            # `go version -m` reports a local `replace` (e.g. the vendored cvt
            # patch) as "./third_party/cvt (devel)". Resolve relative paths
            # against native/, not the caller's working directory.
            if not local.is_absolute():
                local = NATIVE_DIR / local
            if local.is_dir():
                directory = str(local)
        if not directory or not Path(directory).is_dir():
            missing_dir.append(f"{target} {target_version}")
            continue
        if path == "github.com/vivaui/viva":
            viva_dir = Path(directory)
        heading_path, heading_version = target, target_version
        if module["replace"] and target_version == "(devel)":
            heading_path, heading_version = path, version
        lines.append(f"## {heading_path} {heading_version}")
        if module["replace"]:
            lines.append("")
            if target_version == "(devel)":
                lines.append(f"Vendored at {target} with local modifications (see PATCHES.md beside the source).")
            else:
                lines.append(f"Replaces {path} {version}.")
        files = license_files(Path(directory))
        if not files:
            lines.append("")
            lines.append("No licence file was found at the module root; see the module source.")
            lines.append("")
            continue
        for file in files:
            lines.append("")
            lines.append(f"### {file.name}")
            lines.append("")
            lines.append(file.read_text(encoding="utf-8", errors="replace").strip())
            lines.append("")

    if missing_dir:
        fail("these compiled modules are not in the module cache, so their notices cannot be collected: " + ", ".join(missing_dir))

    if viva_dir is not None:
        viva_notices = viva_dir / "THIRD_PARTY_NOTICES.md"
        if viva_notices.is_file():
            lines.append("")
            lines.append("## Appendix: Viva third-party notices")
            lines.append("")
            lines.append(
                "Reproduced from github.com/vivaui/viva v"
                + next((m["version"] for m in modules if m["path"] == "github.com/vivaui/viva"), "")
                + "/THIRD_PARTY_NOTICES.md."
            )
            lines.append("")
            lines.append(viva_notices.read_text(encoding="utf-8", errors="replace").strip())
            lines.append("")

    text = "\n".join(lines).rstrip() + "\n"
    write_file(output, text.encode("utf-8"))
    print(f"notices: {output} ({len(text.encode('utf-8'))} bytes, {len(seen)} modules)")


# --------------------------------------------------------------------------
# macOS .app bundle
# --------------------------------------------------------------------------

def inject_app(app: Path, license_path: Path, notices_path: Path) -> None:
    if not app.is_dir():
        fail(f"{app} is not an .app bundle directory")
    resources = app / "Contents" / "Resources"
    if not resources.is_dir():
        fail(f"{app} has no Contents/Resources directory; is it a Viva-built bundle?")
    write_file(resources / "LICENSE", read_file(license_path))
    write_file(resources / NOTICE_BASENAME, read_file(notices_path))
    print(f"injected LICENSE and {NOTICE_BASENAME} into {resources}")


def verify_app(app: Path, expected: dict) -> dict:
    if not app.is_dir():
        fail(f"{app} is not an .app bundle directory")
    plist_path = app / "Contents" / "Info.plist"
    try:
        with plist_path.open("rb") as handle:
            info = plistlib.load(handle)
    except (OSError, plistlib.InvalidFileException) as exc:
        fail(f"cannot read {plist_path}: {exc}")
    problems: list[str] = []

    def expect(key: str, want: str | None) -> None:
        got = info.get(key)
        if want is not None and got != want:
            problems.append(f"{key} = {got!r}, want {want!r}")
        elif got in (None, ""):
            problems.append(f"{key} is missing from Info.plist")

    expect("CFBundleName", "KART")
    expect("CFBundleIdentifier", expected.get("id", "dev.kart.native"))
    expect("CFBundleShortVersionString", expected.get("version"))
    expect("CFBundleVersion", expected.get("version"))
    expect("LSMinimumSystemVersion", expected.get("min_system", "12.0"))
    expect("CFBundleExecutable", expected.get("executable", "kart"))
    expect("CFBundleIconFile", None)
    icon_name = info.get("CFBundleIconFile") or ""
    resources = app / "Contents" / "Resources"
    program = app / "Contents" / "MacOS" / (info.get("CFBundleExecutable") or "")
    if icon_name and not (resources / icon_name).is_file():
        problems.append(f"CFBundleIconFile {icon_name!r} is not in Contents/Resources")
    if not program.is_file() or not os.access(program, os.X_OK):
        problems.append(f"executable {program} is missing or not executable")
    license_path = resources / "LICENSE"
    notices_path = resources / NOTICE_BASENAME
    for path in (license_path, notices_path):
        if not path.is_file() or path.stat().st_size == 0:
            problems.append(f"notice file {path} is missing or empty")
    if expected.get("license"):
        if read_file(license_path) != read_file(Path(expected["license"])):
            problems.append("Contents/Resources/LICENSE differs from the repository LICENSE")
    if problems:
        fail("; ".join(problems))
    summary = {
        "app": str(app),
        "id": info.get("CFBundleIdentifier"),
        "version": info.get("CFBundleShortVersionString"),
        "minSystem": info.get("LSMinimumSystemVersion"),
        "executable": info.get("CFBundleExecutable"),
        "icon": icon_name,
        "iconBytes": (resources / icon_name).stat().st_size if icon_name else 0,
        "licenseBytes": license_path.stat().st_size,
        "noticesBytes": notices_path.stat().st_size,
    }
    print(json.dumps(summary, ensure_ascii=False, indent=2))
    return summary


# --------------------------------------------------------------------------
# Debian .deb (ar of debian-binary, control.tar.gz, data.tar.gz)
# --------------------------------------------------------------------------

AR_MAGIC = b"!<arch>\n"


def read_ar(data: bytes) -> list[tuple[str, bytes]]:
    if not data.startswith(AR_MAGIC):
        fail("not an ar archive (missing !<arch> magic)")
    members: list[tuple[str, bytes]] = []
    pos = len(AR_MAGIC)
    while pos < len(data):
        if pos + 60 > len(data):
            fail("truncated ar header")
        header = data[pos:pos + 60]
        if header[58:60] != b"`\n":
            fail("bad ar header magic")
        name = header[:16].decode("ascii", "replace").strip()
        if name.endswith("/"):
            name = name[:-1]
        try:
            size = int(header[48:58].decode("ascii").strip())
        except ValueError:
            fail(f"bad ar member size for {name!r}")
        start = pos + 60
        end = start + size
        if end > len(data):
            fail(f"truncated ar member {name!r}")
        members.append((name, data[start:end]))
        pos = end + (size % 2)
    return members


def write_ar(members: list[tuple[str, bytes]]) -> bytes:
    output = bytearray(AR_MAGIC)
    for name, payload in members:
        if len(name.encode("ascii")) > 16:
            fail(f"ar member name {name!r} is too long for the short format")
        header = (
            f"{name:<16}"
            f"{DEB_MTIME:<12}"
            f"{'0':<6}{'0':<6}{'100644':<8}{len(payload):<10}"
            "`\n"
        )
        if len(header) != 60:
            fail("internal error: ar header is not 60 bytes")
        output += header.encode("ascii")
        output += payload
        if len(payload) % 2:
            output += b"\n"
    return bytes(output)


def read_tar_gz(data: bytes) -> list[tarfile.TarInfo]:
    try:
        with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as archive:
            members = []
            for member in archive.getmembers():
                if member.isreg():
                    content = archive.extractfile(member).read()
                else:
                    content = b""
                members.append((member, content))
            return members
    except (tarfile.TarError, OSError, EOFError) as exc:
        fail(f"cannot read tar.gz archive: {exc}")


def write_tar_gz(members: list[tuple[tarfile.TarInfo, bytes]]) -> bytes:
    buffer = io.BytesIO()
    with tarfile.open(fileobj=buffer, mode="w", format=tarfile.GNU_FORMAT) as archive:
        for info, data in members:
            info.uid = 0
            info.gid = 0
            info.uname = "root"
            info.gname = "root"
            info.mtime = DEB_MTIME
            if info.isdir():
                info.size = 0
                info.mode = 0o755
                if not info.name.endswith("/"):
                    info.name += "/"
            else:
                info.size = len(data)
            archive.addfile(info, io.BytesIO(data) if info.isreg() else None)
    gz = io.BytesIO()
    # An empty name and mtime 0 match viva's reproducible tarballs (tarball.Gzip).
    with gzip.GzipFile(filename="", mode="wb", fileobj=gz, compresslevel=9, mtime=0) as stream:
        stream.write(buffer.getvalue())
    return gz.getvalue()


def tar_entry(name: str, payload: bytes, mode: int) -> tuple[tarfile.TarInfo, bytes]:
    info = tarfile.TarInfo(name=name)
    info.type = tarfile.REGTYPE
    info.mode = mode
    info.uid = 0
    info.gid = 0
    info.uname = "root"
    info.gname = "root"
    info.mtime = DEB_MTIME
    info.size = len(payload)
    return info, payload


def tar_directory(name: str) -> tuple[tarfile.TarInfo, bytes]:
    info = tarfile.TarInfo(name=name)
    info.type = tarfile.DIRTYPE
    info.mode = 0o755
    info.uid = 0
    info.gid = 0
    info.uname = "root"
    info.gname = "root"
    info.mtime = DEB_MTIME
    info.size = 0
    return info, b""


def installed_kib(members: list[tuple[tarfile.TarInfo, bytes]]) -> int:
    # Debian's Installed-Size is the sum over files of size in KiB rounded up.
    total = 0
    for info, payload in members:
        if info.isreg():
            total += (len(payload) + 1023) // 1024
    return total


def deb_copyright(license_text: str) -> str:
    lines = [
        "Format: https://www.debian.org/doc/packaging-manuals/copyright-format/1.0/",
        "Upstream-Name: KART",
        "Upstream-Contact: kali20177 <2862606190@qq.com>",
        "Source: https://github.com/kali20177/kart",
        "",
        "Files: *",
        "Copyright: 2026 kali20177",
        "License: MIT",
    ]
    for line in license_text.rstrip().splitlines():
        lines.append(" " + line if line.strip() else " .")
    lines.append("")
    lines.append(
        "Third-party components compiled into the program are listed in "
        "/usr/share/doc/kart/THIRD_PARTY_NOTICES.md."
    )
    return "\n".join(lines) + "\n"


def md5_sums(members: list[tuple[tarfile.TarInfo, bytes]]) -> bytes:
    rows = []
    for info, payload in members:
        if not info.isreg():
            continue
        name = info.name[2:] if info.name.startswith("./") else info.name
        rows.append((name, hashlib.md5(payload).hexdigest()))
    rows.sort()
    return ("".join(f"{digest}  {name}\n" for name, digest in rows)).encode("utf-8")


def inject_deb(source: Path, output: Path, license_path: Path, notices_path: Path, package: str, maintainer: str | None) -> None:
    members = read_ar(read_file(source))
    names = [name for name, _ in members]
    if names != ["debian-binary", "control.tar.gz", "data.tar.gz"]:
        fail(f"unexpected ar members {names}; expected debian-binary, control.tar.gz, data.tar.gz")
    contents = dict(members)
    if contents["debian-binary"] != b"2.0\n":
        fail("not a Debian 2.0 package (debian-binary is not 2.0)")

    control_members = read_tar_gz(contents["control.tar.gz"])
    data_members = read_tar_gz(contents["data.tar.gz"])

    doc_dir = f"./usr/share/doc/{package}"
    license_text = read_file(license_path).decode("utf-8", "replace")
    new_files = [
        (f"{doc_dir}/LICENSE", read_file(license_path)),
        (f"{doc_dir}/{NOTICE_BASENAME}", read_file(notices_path)),
        (f"{doc_dir}/copyright", deb_copyright(license_text).encode("utf-8")),
    ]
    existing = {info.name for info, _ in data_members}
    for directory in ("./usr", "./usr/share", "./usr/share/doc", doc_dir):
        if directory + "/" not in existing:
            data_members.append(tar_directory(directory + "/"))
    for name, payload in new_files:
        data_members.append(tar_entry(name, payload, 0o644))
    data_members.sort(key=lambda item: item[0].name)

    new_data = write_tar_gz(data_members)

    control_text = None
    control_info = None
    for info, payload in control_members:
        if info.name in ("./control", "control"):
            control_text = payload.decode("utf-8")
            control_info = info
    if control_text is None:
        fail("control.tar.gz has no control file")
    size = installed_kib(data_members)
    control_text = re.sub(r"(?m)^Installed-Size: \d+$", f"Installed-Size: {size}", control_text)
    if maintainer and "Maintainer:" not in control_text:
        control_text += f"Maintainer: {maintainer}\n"
    for info, payload in control_members:
        if info.name in ("./md5sums", "md5sums"):
            info.size = 0
    updated_control: list[tuple[tarfile.TarInfo, bytes]] = []
    for info, payload in control_members:
        if info.name in ("./control", "control"):
            payload = control_text.encode("utf-8")
            info.size = len(payload)
            updated_control.append((info, payload))
        elif info.name in ("./md5sums", "md5sums"):
            payload = md5_sums(data_members)
            info.size = len(payload)
            updated_control.append((info, payload))
        else:
            updated_control.append((info, payload))
    new_control = write_tar_gz(updated_control)

    rebuilt = [
        ("debian-binary", contents["debian-binary"]),
        ("control.tar.gz", new_control),
        ("data.tar.gz", new_data),
    ]
    write_file(output, write_ar(rebuilt))
    print(f"wrote {output} ({output.stat().st_size} bytes; Installed-Size {size} KiB, {len(data_members)} entries)")


def inspect_deb(deb: Path) -> dict:
    members = read_ar(read_file(deb))
    names = [name for name, _ in members]
    if names != ["debian-binary", "control.tar.gz", "data.tar.gz"]:
        fail(f"unexpected ar members {names}")
    contents = dict(members)
    if contents["debian-binary"] != b"2.0\n":
        fail("debian-binary is not 2.0")
    control_members = read_tar_gz(contents["control.tar.gz"])
    data_members = read_tar_gz(contents["data.tar.gz"])
    control = None
    control_name = None
    sums_name = None
    sums = None
    for info, payload in control_members:
        if info.name in ("./control", "control"):
            control = payload.decode("utf-8")
            control_name = info.name
        elif info.name in ("./md5sums", "md5sums"):
            sums = payload.decode("utf-8")
            sums_name = info.name
    if control is None:
        fail("control.tar.gz has no control file")
    fields: dict[str, str] = {}
    for line in control.splitlines():
        if not line.strip():
            continue
        if line[0] in " \t":
            continue
        key, sep, value = line.partition(":")
        if not sep:
            fail(f"malformed control line: {line!r}")
        fields[key.strip()] = value.strip()
    files = []
    contents_by_name = {}
    for info, payload in data_members:
        name = info.name[2:] if info.name.startswith("./") else info.name
        if info.isreg():
            files.append({"path": name, "mode": f"{info.mode:04o}", "size": len(payload), "md5": hashlib.md5(payload).hexdigest()})
            contents_by_name[name] = payload
    files.sort(key=lambda entry: entry["path"])
    problems: list[str] = []
    expected_size = installed_kib(data_members)
    if fields.get("Installed-Size") != str(expected_size):
        problems.append(f"Installed-Size is {fields.get('Installed-Size')!r}, expected {expected_size}")
    if sums is None:
        problems.append("control.tar.gz has no md5sums file")
    else:
        listed = {}
        for line in sums.splitlines():
            if not line.strip():
                continue
            digest, _, name = line.partition("  ")
            listed[name] = digest
        for entry in files:
            if listed.get(entry["path"]) != entry["md5"]:
                problems.append(f"md5sums mismatch for {entry['path']}")
        if len(listed) != len(files):
            problems.append(f"md5sums lists {len(listed)} files, data.tar.gz has {len(files)}")
    if problems:
        fail("; ".join(problems))
    return {
        "deb": str(deb),
        "arMembers": names,
        "controlName": control_name,
        "md5sumsName": sums_name,
        "fields": fields,
        "files": files,
        "_contents": contents_by_name,
    }


def verify_deb(deb: Path, expected: dict, quiet: bool = False) -> dict:
    facts = inspect_deb(deb)
    fields = facts["fields"]
    problems: list[str] = []
    checks = [
        ("Package", expected.get("package", "kart")),
        ("Version", expected.get("version")),
        ("Architecture", expected.get("arch", "amd64")),
    ]
    for key, want in checks:
        if want is not None and fields.get(key) != want:
            problems.append(f"{key} = {fields.get(key)!r}, want {want!r}")
    for key in ("Maintainer", "Description", "Depends"):
        if not fields.get(key):
            problems.append(f"control is missing {key}")
    depends = [part.strip() for part in fields.get("Depends", "").split(",")]
    if expected.get("depends") and expected["depends"] not in depends:
        problems.append(f"Depends does not contain {expected['depends']!r}: {fields.get('Depends')!r}")
    paths = {entry["path"]: entry for entry in facts["files"]}
    for needed in ("usr/bin/kart", "usr/share/applications/dev.kart.native.desktop"):
        if needed not in paths:
            problems.append(f"data.tar.gz is missing {needed}")
    if paths.get("usr/bin/kart", {}).get("mode") != "0755":
        problems.append("usr/bin/kart is not mode 0755")
    for path, entry in paths.items():
        if path.startswith("usr/share/doc/") and entry["mode"] != "0644":
            problems.append(f"{path} is mode {entry['mode']}, want 0644")
    for needed in ("usr/share/doc/kart/LICENSE", f"usr/share/doc/kart/{NOTICE_BASENAME}", "usr/share/doc/kart/copyright"):
        if needed not in paths or paths[needed]["size"] == 0:
            problems.append(f"data.tar.gz is missing {needed}")
    notices = facts["_contents"].get(f"usr/share/doc/kart/{NOTICE_BASENAME}", b"").decode("utf-8", "replace")
    for module in expected.get("require_notices", []) or []:
        if module not in notices:
            problems.append(f"THIRD_PARTY_NOTICES.md does not mention {module!r}")
    if expected.get("license"):
        if facts["_contents"].get("usr/share/doc/kart/LICENSE") != read_file(Path(expected["license"])):
            problems.append("usr/share/doc/kart/LICENSE differs from the repository LICENSE")
    if problems:
        fail("; ".join(problems))
    facts = {key: value for key, value in facts.items() if not key.startswith("_")}
    if not quiet:
        print(json.dumps(facts, ensure_ascii=False, indent=2))
    return facts


def extract_deb_member(deb: Path, member: str, output: Path) -> None:
    facts = inspect_deb(deb)
    payload = facts["_contents"].get(member)
    if payload is None:
        # control.tar.gz members ("control", "md5sums") are addressable too.
        control = dict(read_ar(read_file(deb)))["control.tar.gz"]
        for info, data in read_tar_gz(control):
            name = info.name[2:] if info.name.startswith("./") else info.name
            if name == member.lstrip("./"):
                payload = data
                break
    if payload is None:
        fail(f"{deb} has no member {member}")
    write_file(output, payload, 0o644)
    print(f"extracted {member} from {deb} to {output} ({len(payload)} bytes)")


# --------------------------------------------------------------------------
# Self-test: build a synthetic .deb shaped like viva's, inject, verify.
# --------------------------------------------------------------------------

def self_test() -> None:
    with tempfile.TemporaryDirectory(prefix="kart-packaging-selftest-") as temp:
        root = Path(temp)
        license_path = root / "LICENSE"
        notices_path = root / NOTICE_BASENAME
        license_path.write_text("MIT License\n\nCopyright (c) test\n", encoding="utf-8")
        notices_path.write_text("# Notices\n\n## example.test/mod v1.0.0\n", encoding="utf-8")

        # The synthetic deb mirrors viva's tarball layout (./ prefix, dir entries, 1980 mtime).
        data_members = [
            tar_directory("./"),
            tar_directory("./usr/"),
            tar_directory("./usr/bin/"),
            tar_entry("./usr/bin/kart", b"#!/bin/sh\necho kart\n", 0o755),
            tar_directory("./usr/share/"),
            tar_directory("./usr/share/applications/"),
            tar_entry("./usr/share/applications/dev.kart.native.desktop", b"[Desktop Entry]\nName=KART\n", 0o644),
        ]
        control_text = (
            "Package: kart\nVersion: 0.1.0\nArchitecture: amd64\nMaintainer: Test <test@example.com>\n"
            f"Installed-Size: {installed_kib(data_members)}\nDepends: libc6\nDescription: test package\n"
        ).encode("utf-8")
        control_members = [
            tar_directory("./"),
            tar_entry("./control", control_text, 0o644),
            tar_entry("./md5sums", md5_sums(data_members), 0o644),
        ]
        source = root / "input.deb"
        source.write_bytes(
            write_ar(
                [
                    ("debian-binary", b"2.0\n"),
                    ("control.tar.gz", write_tar_gz(control_members)),
                    ("data.tar.gz", write_tar_gz(data_members)),
                ]
            )
        )
        # The input is readable by our own reader and has the expected md5sums.
        before = inspect_deb(source)
        assert before["fields"]["Package"] == "kart", before["fields"]
        assert any(entry["path"] == "usr/bin/kart" for entry in before["files"]), before["files"]

        output = root / "output.deb"
        inject_deb(source, output, license_path, notices_path, "kart", None)
        facts = verify_deb(
            output,
            {
                "package": "kart",
                "version": "0.1.0",
                "arch": "amd64",
                "depends": "libc6",
                "license": str(license_path),
                "require_notices": ["example.test/mod"],
            },
            quiet=True,
        )
        paths = {entry["path"]: entry for entry in facts["files"]}
        for needed in ("usr/share/doc/kart/LICENSE", "usr/share/doc/kart/THIRD_PARTY_NOTICES.md", "usr/share/doc/kart/copyright"):
            assert needed in paths, paths.keys()
            assert paths[needed]["mode"] == "0644", paths[needed]
        assert paths["usr/bin/kart"]["mode"] == "0755"
        # Installed-Size now includes the new files.
        assert int(facts["fields"]["Installed-Size"]) == installed_kib(read_tar_gz(dict(read_ar(output.read_bytes()))["data.tar.gz"]))
        assert facts["files"][0]["path"] == "usr/bin/kart"
        # Re-reading the ar members in a different tool is the last structural check.
        result = subprocess.run(["ar", "t", str(output)], capture_output=True, text=True, check=False)
        if result.returncode == 0:
            names = result.stdout.split()
            assert names == ["debian-binary", "control.tar.gz", "data.tar.gz"], names
        # Missing input must fail loudly, not write a half package.
        try:
            inject_deb(root / "missing.deb", root / "never.deb", license_path, notices_path, "kart", None)
        except PackagingError:
            pass
        else:
            raise AssertionError("inject_deb accepted a missing input")
        assert not (root / "never.deb").exists()
    print("self-test ok")


# --------------------------------------------------------------------------
# CLI
# --------------------------------------------------------------------------

def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = parser.add_subparsers(dest="command", required=True)

    p = sub.add_parser("collect-notices")
    p.add_argument("--binary", required=True, type=Path)
    p.add_argument("--output", required=True, type=Path)
    p.add_argument("--license", type=Path, default=DEFAULT_LICENSE)

    p = sub.add_parser("inject-app")
    p.add_argument("--app", required=True, type=Path)
    p.add_argument("--license", required=True, type=Path)
    p.add_argument("--notices", required=True, type=Path)

    p = sub.add_parser("verify-app")
    p.add_argument("--app", required=True, type=Path)
    p.add_argument("--expect-version")
    p.add_argument("--expect-id", default="dev.kart.native")
    p.add_argument("--expect-min-system", default="12.0")
    p.add_argument("--expect-executable", default="kart")
    p.add_argument("--license", type=Path)

    p = sub.add_parser("extract-deb")
    p.add_argument("--deb", required=True, type=Path)
    p.add_argument("--member", required=True)
    p.add_argument("--output", required=True, type=Path)

    p = sub.add_parser("inject-deb")
    p.add_argument("--input", required=True, type=Path)
    p.add_argument("--output", required=True, type=Path)
    p.add_argument("--license", required=True, type=Path)
    p.add_argument("--notices", required=True, type=Path)
    p.add_argument("--package", default="kart")
    p.add_argument("--maintainer")

    p = sub.add_parser("verify-deb")
    p.add_argument("--deb", required=True, type=Path)
    p.add_argument("--expect-package", default="kart")
    p.add_argument("--expect-version")
    p.add_argument("--expect-arch", default="amd64")
    p.add_argument("--expect-depends", default="zenity | kdialog")
    p.add_argument("--require-notices", nargs="*", default=[])
    p.add_argument("--license", type=Path)

    sub.add_parser("self-test")

    args = parser.parse_args(argv)
    try:
        if args.command == "collect-notices":
            collect_notices(args.binary, args.license, args.output)
        elif args.command == "inject-app":
            inject_app(args.app, args.license, args.notices)
        elif args.command == "verify-app":
            verify_app(
                args.app,
                {
                    "id": args.expect_id,
                    "version": args.expect_version,
                    "min_system": args.expect_min_system,
                    "executable": args.expect_executable,
                    "license": args.license,
                },
            )
        elif args.command == "extract-deb":
            extract_deb_member(args.deb, args.member, args.output)
        elif args.command == "inject-deb":
            inject_deb(args.input, args.output, args.license, args.notices, args.package, args.maintainer)
        elif args.command == "verify-deb":
            verify_deb(
                args.deb,
                {
                    "package": args.expect_package,
                    "version": args.expect_version,
                    "arch": args.expect_arch,
                    "depends": args.expect_depends,
                    "require_notices": args.require_notices,
                    "license": args.license,
                },
            )
        elif args.command == "self-test":
            self_test()
        else:  # pragma: no cover - argparse enforces the choices
            parser.error(f"unknown command {args.command}")
    except PackagingError as exc:
        print(f"packaging: {exc}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main(sys.argv[1:]))
