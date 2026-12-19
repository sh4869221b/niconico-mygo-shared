#!/usr/bin/env bash
# Synthetic 320x180 test pattern and a quiet sine track, no network input.
set -eu
cd "$(dirname "$0")"
ffmpeg -hide_banner -loglevel error -f lavfi -i 'testsrc=size=320x180:rate=30' -f lavfi -i 'sine=frequency=440:sample_rate=48000' -t 12 -c:v libx264 -threads 1 -preset veryfast -crf 29 -g 30 -keyint_min 30 -sc_threshold 0 -bf 0 -pix_fmt yuv420p -c:a aac -b:a 48k -filter:a volume=0.02 -f hls -hls_time 1 -hls_list_size 0 -hls_playlist_type vod -hls_segment_filename 'clip%02d.ts' index.m3u8
