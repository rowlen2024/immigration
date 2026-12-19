"""离线生成官网字体。安装与源文件说明见 docs/first-screen.md。"""
from hashlib import sha256
from pathlib import Path
import shutil
import sys

from fontTools import subset
from fontTools.ttLib import TTFont


HERE = Path(__file__).resolve().parent
FRONTEND = HERE.parents[1] / "frontend"
HASHES = {
    "NotoSansSC": "a3041811a78c361b1de50f953c805e0244951c21c5bd412f7232ef0d899af0da",
    "NotoSerifSC": "050080d9255a86808f2945bffac582b31ef32bc36411ce29563b4961670c66f9",
}
SYMBOLS = set(map(chr, range(32, 127))) | set(
    " ©«·»×é‑–—‘’“”…→↓≠≤≥▲✓、。《》「」【】・！（）＋，：；？｜￥％～／　"
)


def characters(name):
    return set("".join((HERE / (name + ".txt")).read_text(encoding="utf-8").split()))


def generate(directory, family, core, extra):
    source = directory / (family + ".ttf")
    if sha256(source.read_bytes()).hexdigest() != HASHES[family]:
        raise ValueError(f"{source} 版本或校验和不符")
    assets = FRONTEND / "assets/fonts"
    licenses = FRONTEND / "public/fonts"
    assets.mkdir(parents=True, exist_ok=True)
    licenses.mkdir(parents=True, exist_ok=True)
    shutil.copyfile(directory / (family + "-OFL.txt"), licenses / (family + "-OFL.txt"))

    for suffix, chars in [("", core | SYMBOLS), ("-extra", extra - core)]:
        with TTFont(source, recalcTimestamp=False) as font:
            options = subset.Options()
            options.hinting = False
            options.layout_features = ["kern", "liga", "clig", "calt", "locl", "ccmp", "mark", "mkmk"]
            options.drop_tables += ["BASE", "vmtx", "vhea", "VORG", "VVAR", "DSIG"]
            subsetter = subset.Subsetter(options=options)
            subsetter.populate(text="".join(sorted(chars)))
            subsetter.subset(font)
            missing = (chars - SYMBOLS) - set(map(chr, font.getBestCmap()))
            if missing:
                raise ValueError(f"{family} 缺少汉字 {''.join(sorted(missing))}")
            font.flavor = "woff2"
            output = assets / (family + suffix + ".woff2")
            font.save(output)
            print(output.name, len(font.getBestCmap()), output.stat().st_size, flush=True)


if __name__ == "__main__":
    if len(sys.argv) != 2:
        raise SystemExit("python scripts/fonts/build.py <字体源文件目录>")
    directory = Path(sys.argv[1])
    sans, serif = characters("sans"), characters("serif")
    titles = characters("titles") | serif | sans
    generate(directory, "NotoSansSC", sans, titles | characters("body"))
    generate(directory, "NotoSerifSC", serif, titles)
