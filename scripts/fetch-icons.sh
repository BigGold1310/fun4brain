#!/usr/bin/env bash
# Download the Lucide icons the site actually uses into web/icons/.
#
# Lucide is ISC licensed; see THIRD_PARTY_LICENSES.md. Only the icons listed
# below are vendored, from a pinned tag, so the set is reproducible and small.
# Run via: task icons
set -euo pipefail

LUCIDE_TAG="1.76.0"
BASE="https://raw.githubusercontent.com/lucide-icons/lucide/${LUCIDE_TAG}/icons"
DEST="web/icons"

# icon        where it is used
ICONS=(
  menu          # mobile navigation toggle (open)
  x             # mobile navigation toggle (close)
  mail          # Kontakt: e-mail address
  map-pin       # Kontakt / Impressum: postal address
  zap           # Eselspiel feature "Schnell"      (was FontAwesome f0e7 bolt)
  brain         # Eselspiel feature "Fordernd"     (was FontAwesome f1e5 binoculars)
  book-open     # Eselspiel feature "Einfach"      (was FontAwesome f02d book)
  users         # Eselspiel feature "Lustig"       (was FontAwesome f0c0 users)
  arrow-right   # call-to-action buttons
  external-link # outbound links in the legal pages
  circle-exclamation-point # Kontakt form: validation errors
  circle-check  # Kontakt form: message sent
  send          # Kontakt form: submit button
)

mkdir -p "$DEST"
for icon in "${ICONS[@]}"; do
  url="${BASE}/${icon}.svg"
  if curl -fsSL --max-time 60 "$url" -o "${DEST}/${icon}.svg"; then
    printf 'ok    %-16s %6s bytes\n' "$icon" "$(wc -c < "${DEST}/${icon}.svg")"
  else
    printf 'FAIL  %-16s %s\n' "$icon" "$url" >&2
    exit 1
  fi
done

printf '\n%d Lucide icons (tag %s) in %s\n' "${#ICONS[@]}" "$LUCIDE_TAG" "$DEST"
