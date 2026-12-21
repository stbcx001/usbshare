# -*- coding: utf-8 -*-
"""生成 USBShare 应用图标（assets/icon.ico 与 assets/icon-256.png）。

用法：python tools/make_icon.py
"""
import os

from PIL import Image, ImageDraw

HERE = os.path.dirname(os.path.abspath(__file__))
ASSETS = os.path.join(HERE, "..", "assets")
S = 1024  # 超采样画布，最终缩到 256


def main():
    img = Image.new("RGBA", (S, S), (0, 0, 0, 0))

    # 1) 蓝色渐变底
    grad = Image.new("RGBA", (S, S))
    gd = ImageDraw.Draw(grad)
    top = (59, 130, 246)    # #3B82F6
    bottom = (29, 78, 216)  # #1D4ED8
    for y in range(S):
        t = y / (S - 1)
        gd.line(
            [(0, y), (S, y)],
            fill=(
                int(top[0] + (bottom[0] - top[0]) * t),
                int(top[1] + (bottom[1] - top[1]) * t),
                int(top[2] + (bottom[2] - top[2]) * t),
                255,
            ),
        )

    # 2) 圆角矩形蒙版
    mask = Image.new("L", (S, S), 0)
    md = ImageDraw.Draw(mask)
    pad = 56
    md.rounded_rectangle([pad, pad, S - pad, S - pad], radius=210, fill=255)
    img.paste(grad, (0, 0), mask)

    # 3) USB 三叉戟符号（白色）
    m = Image.new("L", (S, S), 0)
    d = ImageDraw.Draw(m)
    cx = S // 2
    lw = 52

    # 主干：竖线 + 顶部圆点 + 底部大圆（内圈挖空）
    d.line([(cx, 835), (cx, 270)], fill=255, width=lw)
    d.ellipse([cx - 72, 270 - 72, cx + 72, 270 + 72], fill=255)
    d.ellipse([cx - 92, 835 - 92, cx + 92, 835 + 92], fill=255)
    d.ellipse([cx - 48, 835 - 48, cx + 48, 835 + 48], fill=0)

    # 左分支：斜线到方块
    d.line([(cx, 700), (360, 580), (360, 480)], fill=255, width=lw, joint="curve")
    d.rounded_rectangle([360 - 62, 360, 360 + 62, 480], radius=18, fill=255)

    # 右分支：斜线到三角形
    d.line([(cx, 600), (672, 478), (672, 440)], fill=255, width=lw, joint="curve")
    d.polygon([(672, 300), (756, 440), (588, 440)], fill=255)

    # 4) 合成：蒙版处涂白
    white = Image.new("RGBA", (S, S), (255, 255, 255, 255))
    img = Image.composite(white, img, m)

    os.makedirs(ASSETS, exist_ok=True)
    icon256 = img.resize((256, 256), Image.LANCZOS)
    icon256.save(os.path.join(ASSETS, "icon-256.png"))
    icon256.save(
        os.path.join(ASSETS, "icon.ico"),
        format="ICO",
        sizes=[(16, 16), (24, 24), (32, 32), (48, 48), (64, 64), (128, 128), (256, 256)],
    )
    print("icons written to", os.path.abspath(ASSETS))


if __name__ == "__main__":
    main()
