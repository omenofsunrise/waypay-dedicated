import getpass
import json
import os
import re
import subprocess
import sys
import tempfile
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

root = Path(__file__).resolve().parents[1]


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None


def main():
    if len(sys.argv) != 2:
        sys.exit("Usage: python3 scripts/publish-release.py VERSION")
    version = sys.argv[1]
    if not re.fullmatch(r"(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-[0-9A-Za-z.-]+)?", version):
        sys.exit("Invalid version")
    repo = os.environ.get("RELEASE_REPO", "ghcr.io/omenofsunrise/waypay-dedicated")
    origin = os.environ.get("RELEASE_PLATFORM_URL", "http://127.0.0.1:18081").rstrip("/")
    url = urllib.parse.urlsplit(origin)
    if (url.scheme != "https" and not (url.scheme == "http" and url.hostname == "127.0.0.1")) or not url.hostname or url.username or url.password or url.path or url.query or url.fragment:
        sys.exit("Use an HTTPS Platform origin or a local SSH tunnel")
    image = os.environ.get("RELEASE_IMAGE")
    if image is None:
        with tempfile.TemporaryDirectory() as tmp:
            meta = Path(tmp) / "build.json"
            subprocess.run(["sh", "build-image.sh", "--platform", "linux/amd64", "--build-arg",
                            "VERSION=" + version, "--metadata-file", str(meta), "-t",
                            repo + ":" + version, "--push"], cwd=root, check=True)
            image = repo + "@" + json.loads(meta.read_text())["containerimage.digest"]
    if not re.fullmatch(re.escape(repo) + r"@sha256:[0-9a-f]{64}", image):
        sys.exit("Expected an immutable digest from the configured repository")
    info = json.loads(subprocess.check_output(["docker", "run", "--rm", "--platform", "linux/amd64",
                                               "--entrypoint", "/server", image, "version"]))
    if info["version"] != version or info["platform"] != "linux/amd64":
        sys.exit("Image version or platform mismatch")
    release = dict(image=image, kernel_api=info["kernel_api"], schema_track=(root / "schema-track").read_text().strip(),
                   notes=os.environ.get("RELEASE_NOTES", ""), published=True)
    print("Image:", image, flush=True)
    token = os.environ.get("RELEASE_PLATFORM_TOKEN") or getpass.getpass("WayPay Platform access token: ")
    request = urllib.request.Request(origin + "/api/v1/admin/core-releases/" + version,
                                     data=json.dumps(release).encode(), method="PUT",
                                     headers={"Authorization": "Bearer " + token, "Content-Type": "application/json"})
    try:
        with urllib.request.build_opener(NoRedirect()).open(request, timeout=30) as response:
            if response.status != 204:
                sys.exit("Unexpected response: " + str(response.status))
    except urllib.error.URLError as error:
        sys.exit(f"Registration failed ({error}). Retry with RELEASE_IMAGE={image}")
    print("Published", version)


if __name__ == "__main__":
    main()
