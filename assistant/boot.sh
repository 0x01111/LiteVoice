#!/bin/sh
cd /userdata/xya-ai || exit 1
umask 077
exec 9>/tmp/xya-boot.lock
flock -n 9 || exit 0
delay=5
while [ -x ./assistant ] && [ -s key ] && [ -f autostart ]; do
    pidof assistant >/dev/null && exit 0
    if [ -f /userdata/user.log ] && pidof OrionOSClient >/dev/null &&
        ip -4 addr show wlan0 | grep -q 'inet '; then
        ./assistant listen >status.log 2>&1
        # A deliberate stop after startup should not restart the program.
        grep -q '^READY voice' status.log && exit 0
        grep -Eq 'key check HTTP (401|403)' status.log && exit 1
    fi
    sleep "$delay"
    if [ "$delay" -lt 60 ]; then delay=$((delay*2)); fi
done
