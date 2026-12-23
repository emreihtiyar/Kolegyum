#!/bin/sh
# nginx imajı açılırken çalıştırır. BASIC_AUTH=kullanici:parola verilirse bütün site parola ister.
set -eu
conf=/etc/nginx/basic-auth.conf
users=/etc/nginx/basic-auth.users
: > "$conf"
[ -n "${BASIC_AUTH:-}" ] || exit 0

case "$BASIC_AUTH" in
  ?*:?*) ;;
  *) echo "BASIC_AUTH kullanici:parola biçiminde olmalı" >&2; exit 1 ;;
esac
hash=$(printf '%s' "${BASIC_AUTH#*:}" | mkpasswd -m sha512 -P 0)
(umask 077; printf '%s:%s\n' "${BASIC_AUTH%%:*}" "$hash" > "$users")
chown nginx "$users"
printf 'auth_basic "Kolegyum";\nauth_basic_user_file %s;\n' "$users" > "$conf"
