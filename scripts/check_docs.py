"""Check local Markdown destinations and the provider requirements in examples."""
from pathlib import Path
import re
import subprocess
import sys
from urllib.parse import unquote, urlsplit


ROOT = Path.cwd()
REPO = "https://github.com/mahveotm/terraform-provider-mtncloud/"
PROVIDER = Path("examples/provider/provider.tf")


def prose(path):
    # Exclude fenced examples, retaining explicit tfplugindocs schema anchors.
    return re.sub(r"^```.*?^```[ \t]*$", "", path.read_text(), flags=re.M | re.S)


def anchors(path):
    content = prose(path)
    result = set(re.findall(r'<a (?:id|name)="([^"]+)"', content))
    for title in re.findall(r"^#{1,6}\s+(.+)$", content, flags=re.M):
        result.add(re.sub(r"[^\w -]", "", title.lower()).replace(" ", "-"))
    return result


def broken_links(path):
    for href in re.findall(r"\]\(([^)\s]+)\)", prose(path)):
        # Registry pages also link to repository files by their GitHub URL.
        for prefix in ("tree/main/", "blob/main/"):
            if href.startswith(REPO + prefix):
                href = "/" + href[len(REPO + prefix):]
        index = "https://registry.terraform.io/providers/mahveotm/mtncloud/latest/docs#"
        if href.startswith(index):
            href = "/docs/index.md#" + href[len(index):]
        elif path.parts[0] == "docs" and ".md#" in href and not href.startswith(("https://", "/")):
            yield f"{path}: the Registry cannot resolve a relative page with a fragment: {href}"
        url = urlsplit(href)
        if url.scheme or url.netloc:
            continue
        target = unquote(url.path)
        dest = path.parent / target if target else path
        if target.startswith("/"):
            dest = ROOT / target[1:]
        if not dest.exists() or (url.fragment and dest.suffix == ".md"
                                 and unquote(url.fragment) not in anchors(dest)):
            yield f"{path}: broken link {href}"


def requirement(text):
    match = re.search(r'mtncloud\s*=\s*\{([^}]+)\}', text)
    if match:
        return dict(re.findall(r'(source|version)\s*=\s*"([^"]+)"', match[1]))


def main():
    files = subprocess.check_output(
        ["git", "ls-files", "--cached", "--others", "--exclude-standard", "--", "*.md", "*.tf"],
        text=True,
    ).splitlines()
    errors = []
    example = PROVIDER.read_text()
    expected = requirement(example)
    if not expected or expected.get("source") != "mahveotm/mtncloud" or not expected.get("version"):
        errors.append(f"{PROVIDER}: missing provider source or version constraint")
    if example not in Path("README.md").read_text():
        errors.append(f"README.md: copy the first plan from {PROVIDER}")
    for path in map(Path, files):
        if path.suffix == ".md":
            errors.extend(broken_links(path))
        text = path.read_text()
        if re.search(r"required_providers\s*\{", text) and requirement(text) != expected:
            errors.append(f"{path}: provider requirements differ from {PROVIDER}")
    if errors:
        sys.exit("\n".join(errors))


if __name__ == "__main__":
    main()
