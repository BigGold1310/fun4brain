#!/usr/bin/env bash
# Optimize the images in web/static. Run via: task images
#
# Two tools, both pinned in mise.toml:
#   * oxipng  - lossless PNG recompression (logo, favicons)
#   * imgopt  - scripts/imgopt, a small Go program using only the standard
#               library, which re-encodes the JPEGs and drops their EXIF data
#
# cwebp/libwebp, vips and jpegoptim are not reachable through mise (see
# NOTES.md), so the pipeline produces optimized JPEG and PNG rather than WebP.
set -euo pipefail

echo "--- PNG (oxipng) ---"
# -o max = strongest lossless optimisation; --strip safe drops non-visual
# metadata only. oxipng never replaces a file with a larger one.
oxipng --opt max --strip safe --recursive web/static/img web/static/favicon

echo
echo "--- JPEG (scripts/imgopt) ---"
go run ./scripts/imgopt -dir web/static/img -quality 82

echo
echo "Done. Remember that width/height attributes in the templates must still"
echo "match the pixel dimensions of these files."
