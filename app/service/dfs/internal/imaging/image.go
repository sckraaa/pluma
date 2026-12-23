// Copyright 2022 Teamgram Authors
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
//
// Author: teamgramio (teamgram.io@gmail.com)
//

package imaging

import (
	"bytes"
	"image"
	"io"

	"github.com/disintegration/imaging"

	"github.com/teamgram/proto/mtproto"
	"github.com/teamgram/teamgram-server/pkg/strippedjpeg"
)

var (
	JpegHeader = strippedjpeg.Header

	JpegFooter = strippedjpeg.Footer
)

func Open(filename string) (image.Image, error) {
	return imaging.Open(filename)
}

func Save(img image.Image, filename string) (err error) {
	return imaging.Save(img, filename)
}

// MaxDecodePixels is the largest image decoded (task 057): a decoded
// image takes 4 to 8 bytes a pixel whatever the file's size, so a small
// file declaring 20000x20000 would take gigabytes. 64 Mpx is above the
// cameras of current phones; the official clients send photos far smaller.
const MaxDecodePixels = 64_000_000

// ErrImageTooLarge: the image has more than MaxDecodePixels pixels.
var ErrImageTooLarge = mtproto.ErrPhotoInvalidDimensions

// Decode decodes an image after checking its dimensions from its header.
func Decode(r io.Reader, opts ...imaging.DecodeOption) (image.Image, error) {
	var head bytes.Buffer
	cfg, _, err := image.DecodeConfig(io.TeeReader(r, &head))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > MaxDecodePixels {
		return nil, ErrImageTooLarge
	}
	return imaging.Decode(io.MultiReader(&head, r), opts...)
}

func Resize(img image.Image, width, height int) *image.NRGBA {
	return imaging.Resize(img, width, height, imaging.Lanczos)
}

func EncodeJpeg(w io.Writer, img image.Image) error {
	return imaging.Encode(w, img, imaging.JPEG)
}

func EncodePng(w io.Writer, img image.Image) error {
	return imaging.Encode(w, img, imaging.PNG)
}

func Fill(img image.Image, width, height int) *image.NRGBA {
	return imaging.Fill(img, width, height, imaging.Center, imaging.Lanczos)
}
