"""Create portable downloads, preserving the Linux executable bit."""
import hashlib
import shutil
import tarfile
import zipfile
from pathlib import Path

root = Path(__file__).resolve().parent
dist, downloads = root / "dist", root / "downloads"
downloads.mkdir(exist_ok=True)
name = "MobileInputWiFi"
linux = name + "-linux-x64.tar.gz"

for doc in ["使用说明.md", "LICENSE", "desktop/NOTICE.txt"]:
    shutil.copy2(root / doc, dist / Path(doc).name)
with tarfile.open(dist / linux, "w:gz") as archive:
    for item in [name, "使用说明.md", "NOTICE.txt", "LICENSE"]:
        info = archive.gettarinfo(str(dist / item), arcname=item)
        info.uid = info.gid = 0
        info.uname = info.gname = ""
        info.mode = 0o755 if item == name else 0o644
        with (dist / item).open("rb") as source:
            archive.addfile(info, source)
with tarfile.open(dist / linux) as archive:
    assert archive.getmember(name).mode == 0o755
    assert archive.extractfile(name).read() == (dist / name).read_bytes()

with zipfile.ZipFile(dist / (name + ".apk")) as apk:
    assert apk.testzip() is None
    assert {"classes.dex", "AndroidManifest.xml", "assets/NOTICE.txt"} <= set(apk.namelist())
    for asset in ["phone.html", "ui.css", "shared.js", "phone.js", "mark.svg"]:
        assert apk.read("assets/" + asset) == (root / "desktop/web" / asset).read_bytes()

artifacts = [name + ".exe", linux, name + ".apk"]
lines = []
for file in artifacts:
    src = dist / file
    shutil.copyfile(src, downloads / file)
    lines.append(hashlib.sha256(src.read_bytes()).hexdigest() + "  " + file)
    print(f"{file}: {src.stat().st_size/1048576:.2f} MiB")
(downloads / "SHA256SUMS.txt").write_text("\n".join(lines)+"\n", encoding="ascii", newline="\n")
with zipfile.ZipFile(dist / (name + "-1.0.zip"), "w", zipfile.ZIP_DEFLATED) as bundle:
    for file in artifacts + ["SHA256SUMS.txt"]:
        bundle.write(downloads / file, file)
    for file in ["使用说明.md", "NOTICE.txt", "LICENSE"]:
        bundle.write(dist / file, file)
print("Verified Linux archive and signed APK assets, prepared downloads and local all-in-one ZIP.")
