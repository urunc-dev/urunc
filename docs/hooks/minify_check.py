# SPDX-License-Identifier: Apache-2.0

import glob
import logging
import os
import re

# The minify plugin compresses the stylesheets with csscompressor. In the
# first rule of an @media block, csscompressor drops the space before a
# pseudo-class such as ":is(". The descendant selector ".a :is(b)" then
# becomes ".a:is(b)", which matches another element, and nothing reports it.
# So after the build, every selector of a minified stylesheet must also be a
# selector of its source. The hook runs after the minify plugin, since MkDocs
# runs the hooks after the plugins. A warning fails a build with --strict, as
# in CI and on Netlify.

log = logging.getLogger("mkdocs.hooks.minify_check")

_COMMENT = re.compile(r"/\*.*?\*/", re.S)
_PRELUDE = re.compile(r"([^{}]+)\{")


def _normalize(selector):
    selector = re.sub(r"\s+", " ", selector).strip()
    selector = re.sub(r"\s*([>~+,()])\s*", r"\1", selector)
    selector = selector.replace("::before", ":before")
    selector = selector.replace("::after", ":after")
    return selector.replace('"', "'").lower()


def _selectors(css):
    found = set()
    for match in _PRELUDE.finditer(_COMMENT.sub("", css)):
        prelude = match.group(1).strip()
        if prelude and not prelude.startswith("@"):
            found.add(_normalize(prelude))
    return found


def on_post_build(config, **kwargs):
    minify = config.plugins.get("minify")
    if minify is None or not minify.config["minify_css"]:
        return
    for source in minify.config["css_files"]:
        stem = os.path.splitext(source)[0]
        built = glob.glob(os.path.join(config.site_dir, stem + ".*.min.css"))
        if len(built) != 1:
            log.warning("No single minified file for %s: %s", source, built)
            continue
        with open(os.path.join(config.docs_dir, source), encoding="utf-8") as f:
            original = _selectors(f.read())
        with open(built[0], encoding="utf-8") as f:
            minified = _selectors(f.read())
        for selector in sorted(minified - original):
            log.warning("The minifier changed a selector of %s: %s",
                        source, selector)
