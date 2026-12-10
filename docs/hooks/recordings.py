# SPDX-License-Identifier: Apache-2.0

import posixpath
import re

# A recording plays in a loop. A WebP of the same name next to the GIF holds
# a still of the last frame. A visitor who asks for reduced motion sees the
# still instead of the loop. Print shows a second image with the still,
# since a browser keeps the source of a picture that it picked for the screen
# when it prints. The still loads lazily: a browser fetches the still for
# print or for reduced motion only. The link around the images keeps opening
# the recording.
_GIF = re.compile(r'<img\b[^>]* src="([^"]+)\.gif"[^>]*>')


def on_page_content(html, page, files, **kwargs):
    base = posixpath.dirname(page.file.dest_uri)

    def still(match):
        src = match.group(1)
        path = posixpath.normpath(posixpath.join(base, src + ".webp"))
        if files.get_file_from_path(path) is None:
            return match.group(0)
        still_img = re.sub(r'\balt="[^"]*"', 'alt=""', match.group(0), count=1)
        still_img = re.sub(r'\s+loading="[^"]*"', "", still_img)
        still_img = still_img.replace(f'{src}.gif"', f'{src}.webp"', 1)
        still_img = still_img.replace("<img", '<img class="urunc-still" loading="lazy"', 1)
        return (
            '<picture><source media="(prefers-reduced-motion: reduce)" '
            f'srcset="{src}.webp" type="image/webp">{match.group(0)}</picture>'
            f"{still_img}"
        )

    return _GIF.sub(still, html)
