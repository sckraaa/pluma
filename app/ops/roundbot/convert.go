// Copyright 2026 The Pluma Authors
//  All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	// side is the side of the picture of a round video, that of the clients'
	// own recorders at their best (task 052).
	side = 640
	// maxDuration is the longest round video the clients record (task 169).
	maxDuration = 100 * time.Minute
	// convertTimeout is for the longest video on a busy machine.
	convertTimeout = 90 * time.Minute
)

var errNoVideo = errors.New("no video in the file")

// probe reads the duration of the video in a file and whether it has a
// picture that moves.
func probe(ctx context.Context, file string) (time.Duration, error) {
	out, err := exec.CommandContext(ctx, "ffprobe", "-v", "error", "-select_streams", "v:0", //nolint:gosec // our own temporary file
		"-show_entries", "stream=codec_type,duration:stream_disposition=attached_pic:format=duration", "-of", "json", file).Output()
	if err != nil {
		return 0, errNoVideo
	}
	return parseProbe(out)
}

func parseProbe(out []byte) (time.Duration, error) {
	var p struct {
		Streams []struct {
			Duration    string `json:"duration"`
			Disposition struct {
				AttachedPic int `json:"attached_pic"`
			} `json:"disposition"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	// The picture of a cover is a video stream to ffprobe.
	if err := json.Unmarshal(out, &p); err != nil || len(p.Streams) == 0 || p.Streams[0].Disposition.AttachedPic == 1 {
		return 0, errNoVideo
	}
	for _, s := range []string{p.Format.Duration, p.Streams[0].Duration} {
		if v, err := strconv.ParseFloat(s, 64); err == nil && v > 0 {
			return time.Duration(v * float64(time.Second)), nil
		}
	}
	return 0, nil // not in the file (some webm): known once it is converted
}

// convertArgs are the arguments of ffmpeg: the middle square of the picture
// as it is seen (ffmpeg turns it by the file's rotation first), whatever its
// shape, up to maxDuration of it.
func convertArgs(in, out string) []string {
	return []string{
		"-hide_banner", "-nostdin", "-loglevel", "error", "-y", "-i", in,
		"-map", "0:v:0", "-map", "0:a:0?", "-map_metadata", "-1", "-t", strconv.Itoa(int(maxDuration / time.Second)),
		"-vf", fmt.Sprintf("crop='min(iw,ih)':'min(iw,ih)',scale=%d:%d:flags=lanczos,setsar=1", side, side),
		"-c:v", "libx264", "-preset", "veryfast", "-crf", "22", "-maxrate", "2500k", "-bufsize", "5000k", "-fpsmax", "30", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-b:a", "96k", "-ac", "2", "-movflags", "+faststart", out,
	}
}

// convert makes the round video of the file in and returns it with its
// duration.
func convert(ctx context.Context, in string) (string, time.Duration, error) {
	ctx, cancel := context.WithTimeout(ctx, convertTimeout)
	defer cancel()
	if _, err := probe(ctx, in); err != nil {
		return "", 0, err
	}
	out := filepath.Join(filepath.Dir(in), "round.mp4")
	cmd := exec.CommandContext(ctx, "ffmpeg", convertArgs(in, out)...) //nolint:gosec // our own temporary files
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		// What ffmpeg says names our temporary file, nothing of the user's.
		return "", 0, fmt.Errorf("ffmpeg: %w: %s", err, tail(strings.TrimSpace(stderr.String()), 300))
	}
	d, err := probe(ctx, out)
	return out, d, err
}

func tail(s string, n int) string {
	if len(s) > n {
		return s[len(s)-n:]
	}
	return s
}
