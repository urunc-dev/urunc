# SPDX-License-Identifier: Apache-2.0

# Only the build of urunc.io sets an analytics provider. The other builds
# send no analytics, so the other builds ask for no cookie consent either.
def on_config(config, **kwargs):
    analytics = config.extra.get("analytics") or {}
    if not analytics.get("provider"):
        config.extra.pop("consent", None)
    return config
