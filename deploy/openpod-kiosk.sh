#!/bin/sh
export DISPLAY=:0
xset -dpms s off s noblank 2>/dev/null || true
exec chromium --kiosk --noerrdialogs --disable-infobars --autoplay-policy=no-user-gesture-required http://127.0.0.1:8080/
