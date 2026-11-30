"""由原创 SVG 生成应用实际使用的 PNG、ICO 和 ICNS 图标。"""

import io
from pathlib import Path


ROOT = Path(__file__).resolve().parents[1]


def generate():
    import cairosvg
    from PIL import Image

    assets = ROOT / "assets"
    png = cairosvg.svg2png(url=str(assets / "icon.svg"), output_width=1024, output_height=1024)
    image = Image.open(io.BytesIO(png)).convert("RGBA")
    image.resize((256, 256), Image.Resampling.LANCZOS).save(assets / "icon.png")
    image.save(assets / "icon.ico", sizes=[(n, n) for n in (16, 24, 32, 48, 64, 128, 256)])
    image.save(assets / "icon.icns", sizes=[(n, n) for n in (16, 32, 64, 128, 256, 512, 1024)])


if __name__ == "__main__":
    generate()
