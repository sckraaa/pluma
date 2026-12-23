#!/bin/sh
# The sign-in of a YouTube account with Premium for the engine's YouTube
# helper: with it the source gives AAC of 256 kbit/s, format 141
# (docs/ops/music.md, "Качество 256").
#
#   account.sh <directory> < cookies.txt
#
# reads the cookies in the Netscape format and writes the directory
# MUSIC_YTDLP_ACCOUNT names: the cookies as a profile of Firefox, and the
# configuration that has yt-dlp read them. Not the file itself: yt-dlp
# writes a file of --cookies back at the end of every run, and of several
# runs at once one can leave it empty; a profile it only reads. Prints how
# many cookies there are and nothing of them.
set -eu
[ $# -eq 1 ] || { echo "usage: account.sh <directory> < cookies.txt" >&2; exit 2; }
umask 077
mkdir -p "$1"
rm -f "$1/cookies.new"
python3 -c '
import sqlite3, sys

rows, signed = [], False
for line in sys.stdin:
    line = line.rstrip("\r\n").removeprefix("#HttpOnly_")
    part = line.split("\t")
    if line.startswith("#") or len(part) != 7:
        continue
    host, _, path, secure, expires, name, value = part
    if host != "youtube.com" and not host.endswith(".youtube.com"):
        continue
    signed = signed or name == "LOGIN_INFO"
    rows.append((host, name, value, path, int(float(expires)) or None, secure == "TRUE"))
if not signed:
    sys.exit("account.sh: nobody is signed in to YouTube in these cookies")
db = sqlite3.connect(sys.argv[1])
# What yt-dlp asks of a profile; before version 16 its times are in seconds.
db.execute("PRAGMA user_version = 15")
db.execute("CREATE TABLE moz_cookies (host, name, value, path, expiry, isSecure)")
db.executemany("INSERT INTO moz_cookies VALUES (?, ?, ?, ?, ?, ?)", rows)
db.commit()
db.close()
print(len(rows), "cookies")
' "$1/cookies.new"
mv "$1/cookies.new" "$1/cookies.sqlite"
echo "--cookies-from-browser firefox:/etc/yt-dlp" > "$1/config"
